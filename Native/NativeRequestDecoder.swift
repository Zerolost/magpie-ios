import Foundation

struct NativeRequestDecoder {
  private struct Trace: Decodable {
    let routes: [Route]
  }

  private struct Route: Decodable {
    let id: Int64
    let time: String
    let model: String
    let served: String?
    let done: Bool
    let canceled: Bool?
    let status, ms, queued, sent, ttft, firstText, tokens, out, bytes: Int?
    let fail, error, phase: String?
    let tries: [Try]?
    let usage: [Charge]?
    let cost: Double?
    let priced: Bool?
    let unpriced: Int?
  }

  private struct Charge: Decodable {
    let `in`, out: Int?
  }

  private struct Try: Decodable {
    let id, model: String?
    let done: Bool
    let status, ms, firstText: Int?
    let fail, error: String?
  }

  private struct Ledger: Decodable {
    let period: String
    let rows: [Row]
    let unread: String?
  }

  private struct Row: Decodable {
    let t, model: String
    let routeId: Int64?
    let served, err, errType, computer: String?
    let status, ms, queuedMs, sentMs, ttftMs, firstTextMs, tries, `in`, out: Int?
    let handedOn, canceled, rejected: Bool?
    let cost: Double?
    let priced: Bool?
  }

  private func cost(_ value: Double?, priced: Bool) -> Double? {
    guard priced, let value, value.isFinite, (0...1_000_000_000).contains(value) else { return nil }
    return value
  }

  typealias Entry = NativeRequestEntry
  let instance: String
  let webKey: String
  private let fractional: ISO8601DateFormatter = {
    let formatter = ISO8601DateFormatter()
    formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
    return formatter
  }()
  private let plain = ISO8601DateFormatter()

  private func date(_ text: String) throws -> Date {
    guard text.utf8.count <= 40, let date = fractional.date(from: text) ?? plain.date(from: text) else {
      throw NativeRequestError.invalid
    }
    return date
  }

  private func duration(_ value: Int?) -> Int? {
    guard let value, (1...2_592_000_000).contains(value) else { return nil }
    return value
  }

  private func tokens(_ value: Int?) -> Int {
    guard let value, (0...1_000_000_000).contains(value) else { return 0 }
    return value
  }

  private func code(_ status: Int?) -> Int? {
    guard let status, (100...599).contains(status) else { return nil }
    return status
  }

  private func model(_ value: String?) -> String {
    Entry.safeModel(value, excluding: webKey)
  }

  private func failure(_ status: Int?, _ kind: String?, _ message: String?) -> Entry.Failure? {
    guard (status ?? 0) >= 400 || message?.isEmpty == false || kind?.isEmpty == false else { return nil }
    return .classify(status, kind)
  }

  func trace(_ data: Data) throws -> [Entry] {
    let trace = try JSONDecoder().decode(Trace.self, from: data)
    guard trace.routes.count <= 256 else { throw NativeRequestError.limit }
    return try trace.routes.map { row in
      guard row.id > 0 else { throw NativeRequestError.invalid }
      let tries = row.tries ?? []
      var attempts: [Entry.Attempt] = []
      var switches = 0
      for (i, item) in tries.enumerated() {
        let switched = i > 0 && (item.id != tries[i - 1].id || item.model != tries[i - 1].model)
        if switched { switches += 1 }
        if i < 8 {
          attempts.append(Entry.Attempt(model: model(item.model ?? row.model), switched: switched, done: item.done,
            status: code(item.status), failure: failure(item.status, item.fail, item.error),
            ms: duration(item.ms), firstText: duration(item.firstText)))
        }
      }
      let issue = row.canceled == true ? nil : failure(row.status, row.fail, row.error)
      let state: Entry.State
      if row.done {
        state = row.canceled == true ? .canceled : (issue == nil ? .complete : .failed)
      } else if row.phase == "redact" {
        state = .masking
      } else if (row.bytes ?? 0) > 0 {
        state = .streaming
      } else {
        state = tries.isEmpty ? .routing : .waiting
      }
      let charges = row.usage ?? []
      let input = charges.isEmpty ? max(0, tokens(row.tokens) - tokens(row.out)) : charges.reduce(0) { $0 + tokens($1.in) }
      let output = charges.isEmpty ? tokens(row.out) : charges.reduce(0) { $0 + tokens($1.out) }
      let answered = row.served?.isEmpty == false ? row.served : (tries.last?.model ?? row.model)
      return Entry(id: "\(instance):\(row.id)", instance: instance, time: try date(row.time), model: model(answered),
        state: state, status: code(row.status), failure: issue, ms: duration(row.ms), queued: duration(row.queued),
        sent: duration(row.sent), ttft: duration(row.ttft), firstText: duration(row.firstText),
        retries: max(0, tries.count - 1), fallbacks: switches, attempts: attempts,
        input: tokens(input), output: tokens(output), summary: row.done && tries.isEmpty,
        costUSD: cost(row.cost, priced: row.done && row.priced == true && row.unpriced == 0))
    }
  }

  init(instance: String, webKey: String) {
    self.instance = instance
    self.webKey = webKey
  }

  func ledger(_ data: Data) throws -> [Entry] {
    let decoder = JSONDecoder()
    decoder.keyDecodingStrategy = .convertFromSnakeCase
    let ledger = try decoder.decode(Ledger.self, from: data)
    guard ledger.period == "30d", ledger.rows.count <= 200 else { throw NativeRequestError.invalid }
    guard ledger.unread?.isEmpty != false else { throw NativeRequestError.unread }
    var seen: [String: Int] = [:]
    return try ledger.rows.compactMap { row -> Entry? in
      guard row.handedOn != true, row.computer?.isEmpty != false else { return nil }
      let canceled = row.canceled == true || (row.status == 499 && row.errType == "agent_canceled")
      let issue: Entry.Failure? = canceled ? nil : (row.rejected == true ? .rejected : failure(row.status, row.errType, row.err))
      let time = try date(row.t)
      let label = model(row.served?.isEmpty == false ? row.served : row.model)
      let id: String
      if let route = row.routeId, route > 0 {
        id = "\(instance):\(route)"
      } else {
        let key = "\(instance):t\(time.timeIntervalSince1970.bitPattern):\(label):\(tokens(row.in)):\(tokens(row.out))"
        seen[key, default: 0] += 1
        id = "\(key):\(seen[key, default: 0])"
      }
      return Entry(id: id, instance: instance, time: time, model: label,
        state: canceled ? .canceled : (issue == nil ? .complete : .failed), status: code(row.status),
        failure: issue, ms: duration(row.ms), queued: duration(row.queuedMs), sent: duration(row.sentMs),
        ttft: duration(row.ttftMs), firstText: duration(row.firstTextMs), retries: max(1, min(row.tries ?? 1, 10000)) - 1,
        fallbacks: 0, attempts: [], input: tokens(row.in), output: tokens(row.out), summary: true,
        costUSD: cost(row.cost, priced: row.priced == true && (row.tries ?? 1) <= 1))
    }
  }
}
