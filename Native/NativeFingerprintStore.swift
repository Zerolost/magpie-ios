import SwiftUI

struct FingerprintRecord: Codable, Identifiable, Sendable {
  let id: UUID
  let time: Date
  let target: String
  let format: FingerprintFormat
  var version: String
  var result: FingerprintResult

  static func safeTarget(_ id: String) -> String {
    let label: String = NativeRequestEntry.safeModel(id, excluding: "")
    if label == "未公开模型" { return label }
    return id.split(separator: "/").allSatisfy { NativeRequestEntry.safeModel(String($0), excluding: "") == String($0) } ? id : label
  }
}

struct FingerprintBatch: Codable, Identifiable, Sendable {
  let id: UUID
  let time: Date
  var rows: [FingerprintRecord]
  let settings: FingerprintSettings?
  var challenges: [FingerprintChallenge]
  var replies: [UUID: [String]] = [:]

  enum CodingKeys: String, CodingKey { case id, time, rows, settings, challenges }

  static func decode(_ data: Data) throws -> [FingerprintBatch] {
    let decoder: JSONDecoder = JSONDecoder()
    if let batches: [FingerprintBatch] = try? decoder.decode([Self].self, from: data) { return batches }
    return try decoder.decode([FingerprintRecord].self, from: data).map { row in
      Self(id: row.id, time: row.time, rows: [row], settings: nil, challenges: [])
    }
  }

  func export() throws -> Data {
    let encoder: JSONEncoder = JSONEncoder()
    encoder.dateEncodingStrategy = .iso8601
    encoder.outputFormatting = [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]
    return try encoder.encode(self)
  }

  mutating func end(_ reason: String) {
    for i: Int in rows.indices where rows[i].result.decision == "running" {
      let samples: [FingerprintResult.Sample] = rows[i].result.samples.map { sample in
        var item: FingerprintResult.Sample = sample
        if !item.settled { item.state = reason }
        return item
      }
      rows[i].result = FingerprintResult(decision: reason, used: 0, candidates: [], samples: samples)
    }
  }
}

enum FingerprintComparison: Equatable, Sendable {
  case same, different, undecided

  static func identity(_ raw: String) -> String {
    let name: String = raw.components(separatedBy: "/").last ?? ""
    return name.lowercased().filter { !$0.isWhitespace && $0 != "-" && $0 != "_" }
  }
}

extension FingerprintRecord {
  var comparison: FingerprintComparison {
    guard result.decision == "scored", result.used == 3, result.samples.count == 3,
          result.sequence?.model_like != false, target != "未公开模型",
          let best: FingerprintResult.Candidate = result.candidates.first else { return .undecided }
    let key: String = FingerprintComparison.identity(target)
    let id: String = FingerprintComparison.identity(best.model)
    guard !key.isEmpty, !id.isEmpty else { return .undecided }
    if result.candidates.count > 1, let score: Double = best.score, score == result.candidates[1].score { return .undecided }
    return key == id || key == FingerprintComparison.identity(best.display_name) ? .same : .different
  }
}

struct FingerprintFeedback: Identifiable, Equatable, Sendable {
  let id: UUID
  let matched: Bool
  let title: String
  let detail: String

  init?(_ batch: FingerprintBatch) {
    let rows: [FingerprintRecord] = batch.rows
    guard let first: FingerprintRecord = rows.first, rows.allSatisfy({ $0.comparison != .undecided }) else { return nil }
    let same: Int = rows.filter { $0.comparison == .same }.count
    id = batch.id
    matched = same == rows.count
    if rows.count == 1 {
      title = matched ? "首位候选与所选模型相符" : "首位候选与所选模型不同"
      detail = matched ? first.result.summary : "更接近 \(first.result.summary)"
    } else {
      title = matched ? "全部模型的首位候选相符" : "有 \(rows.count - same) 个模型的首位候选不同"
      detail = "\(rows.count) 个模型中有 \(same) 个相符"
    }
  }
}

@MainActor
final class NativeFingerprintStore: ObservableObject {
  @Published var feedback: FingerprintFeedback?
  @Published var models: [FingerprintModel] = []
  @Published var bank: FingerprintBank?
  @Published var selected: [FingerprintModel] = []
  @Published var format: FingerprintFormat = .chat
  @Published var automatic: Bool = true
  @Published var count: Int = 3
  @Published var options: FingerprintCommand = FingerprintCommand(action: "detect")
  @Published var headerText: String = ""
  @Published var states: [String] = []
  @Published var history: [FingerprintBatch] = []
  @Published var current: FingerprintBatch?
  @Published var issue: String?
  @Published var operation: String = ""
  @Published var notice: String?
  private var task: Task<Void, Never>?
  private var generation: UUID = UUID()
  private let cache: URL?
  private var started: Bool = false

  var busy: Bool { !operation.isEmpty }
  var validation: String? {
    if !options.account.isEmpty {
      let providers: Set<String> = Set(selected.map { String($0.id.prefix { $0 != "/" }) })
      if providers.count > 1 || selected.contains(where: { !$0.id.contains("/") }) { return "固定账号时请只选择同一供应商的模型。" }
      if options.account.utf8.count > 256 || options.account.rangeOfCharacter(from: .controlCharacters) != nil { return "请检查账号标识。" }
    }
    if !(10...900).contains(options.deadlineSeconds) { return "总超时范围为 10 至 900 秒。" }
    if headers == nil { return "请检查标头名称、重复项或敏感内容。每行填写一项，仅支持下列四个客户端标头。" }
    return nil
  }

  var headers: [String: String]? {
    var values: [String: String] = [:]
    for line: Substring in headerText.split(whereSeparator: { $0.isNewline }) {
      let parts: [Substring] = line.split(separator: ":", maxSplits: 1)
      guard parts.count == 2 else { return nil }
      let key: String = parts[0].trimmingCharacters(in: .whitespaces).lowercased()
      let value: String = parts[1].trimmingCharacters(in: .whitespaces)
      guard ["user-agent", "originator", "http-referer", "x-title"].contains(key), values[key] == nil,
            (1...512).contains(value.utf8.count), value.utf8.allSatisfy({ (32...126).contains($0) }),
            value.range(of: "(?i)(sk[-_]|api[-_]?key|secret|cookie|bearer|password|auth[-_]|token|eyJ|[a-z0-9]{24}|gh[pousr]_|github_pat_|akia|aiza)", options: .regularExpression) == nil else { return nil }
      values[key] = value
    }
    return values
  }

  var ready: Bool {
    !busy && bank != nil && (1...24).contains(selected.count) && (1...3).contains(count) && (!options.strict || count == 3) && validation == nil && selected.allSatisfy { models.contains($0) }
  }

  init(isolated: Bool = false) {
    cache = isolated ? nil : FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first?.appendingPathComponent("MagpieFingerprint/history.json")
    if let cache, let size: Int = try? cache.resourceValues(forKeys: [.fileSizeKey]).fileSize, size <= 1024 * 1024,
       let data: Data = try? Data(contentsOf: cache), let saved: [FingerprintBatch] = try? FingerprintBatch.decode(data) {
      history = Array(saved.filter { !$0.rows.isEmpty }.prefix(20))
      for index: Int in history.indices { history[index].end("interrupted") }
    }
  }

  private func save(_ rows: [FingerprintBatch]) {
    var kept: [FingerprintBatch] = Array(rows.prefix(20))
    guard let cache else { history = kept; return }
    do {
      if kept.isEmpty {
        if FileManager.default.fileExists(atPath: cache.path) { try FileManager.default.removeItem(at: cache) }
      } else {
        try FileManager.default.createDirectory(at: cache.deletingLastPathComponent(), withIntermediateDirectories: true)
        let encoder: JSONEncoder = JSONEncoder()
        var data: Data = try encoder.encode(kept)
        while data.count > 1024 * 1024 && kept.count > 1 {
          kept.removeLast()
          data = try encoder.encode(kept)
        }
        guard data.count <= 1024 * 1024 else { throw NativeRequestError.limit }
        try data.write(to: cache, options: [.atomic, .completeFileProtection])
        var url: URL = cache
        var values: URLResourceValues = URLResourceValues()
        values.isExcludedFromBackup = true
        try url.setResourceValues(values)
      }
      history = kept
    } catch {
      issue = "本机历史记录写入失败。"
    }
  }

  func clear(_ id: UUID? = nil) {
    guard !busy else { return }
    save(history.filter { id != nil && $0.id != id })
    if let current, !history.contains(where: { $0.id == current.id }) {
      feedback = nil
      self.current = nil
    }
  }

  func choose(_ item: FingerprintModel) { select([item]) }

  func select(_ items: [FingerprintModel]) {
    guard !busy else { return }
    var ids: Set<String> = []
    selected = Array(items.filter { ids.insert($0.id).inserted }.prefix(24))
    format = selected.first?.format ?? .chat
    automatic = true
  }

  func command() -> FingerprintCommand {
    var value: FingerprintCommand = options
    value.targets = selected.map { FingerprintCommand.Target(model: $0.id, format: automatic ? $0.format : format) }
    value.count = count
    value.account = options.account.trimmingCharacters(in: .whitespacesAndNewlines)
    value.headers = headers ?? [:]
    value.sampleParallel = min(count, value.sampleParallel)
    value.targetParallel = min(selected.count, value.targetParallel)
    return value
  }

  private func checkpoint() {
    guard started, var batch: FingerprintBatch = current else { return }
    batch.replies = [:]
    save([batch] + history.filter { $0.id != batch.id })
  }

  private func finish(_ status: String) {
    guard operation == "detect" else { return }
    if started {
      current?.end(status)
      checkpoint()
    } else { current = nil }
    started = false
  }

  func cancel(_ status: String = "cancelled") {
    feedback = nil
    generation = UUID()
    task?.cancel()
    task = nil
    finish(status)
    operation = ""
    states = []
  }

  func receive(_ event: FingerprintEvent) {
    guard operation == "detect" else { return }
    if let challenges: [FingerprintChallenge] = event.challenges, let info: FingerprintBank = event.bank, challenges.count == count {
      started = true
      bank = info
      current?.challenges = challenges
      let samples: [FingerprintResult.Sample] = challenges.map { FingerprintResult.Sample(state: "queued", numbers: 0, expected: $0.expected_count) }
      for i: Int in selected.indices {
        current?.rows[i].version = info.builtAt
        current?.rows[i].result.samples = samples
      }
      checkpoint()
      return
    }
    guard started, let i: Int = event.target, selected.indices.contains(i) else { return }
    if let j: Int = event.sample, (0..<count).contains(j), let detail: FingerprintResult.Sample = event.detail {
      current?.rows[i].result.samples[j] = detail
      if states[i * count + j] != detail.state { states[i * count + j] = detail.state }
    } else if let result: FingerprintResult = event.result, result.samples.count == count, let id: UUID = current?.rows[i].id {
      current?.rows[i].result = result
      current?.replies[id] = event.replies
      let finished: Int = current?.rows.filter { $0.result.decision != "running" }.count ?? 0
      if finished < selected.count && (finished == 1 || finished.isMultiple(of: 4)) { checkpoint() }
    }
  }

  func start(_ action: String, url: URL?) {
    guard !busy, action != "detect" || ready else { return }
    guard let url else { issue = FingerprintIssue(code: "offline").errorDescription; return }
    issue = nil
    notice = nil
    feedback = nil
    operation = action
    let mark: UUID = UUID()
    generation = mark
    let plan: FingerprintCommand = action == "detect" ? command() : FingerprintCommand(action: action)
    if action == "detect" {
      let time: Date = Date()
      let rows: [FingerprintRecord] = plan.targets.map { target in
        let pending: FingerprintResult = FingerprintResult(decision: "running", used: 0, candidates: [], samples: [])
        return FingerprintRecord(id: UUID(), time: time, target: FingerprintRecord.safeTarget(target.model), format: target.format, version: bank?.builtAt ?? "", result: pending)
      }
      current = FingerprintBatch(id: mark, time: time, rows: rows, settings: FingerprintSettings(plan), challenges: [])
      states = Array(repeating: "queued", count: count * rows.count)
      headerText = ""
      options.account = ""
    }
    task = Task {
      defer {
        if generation == mark {
          finish("interrupted")
          states = []
          operation = ""
          task = nil
        }
      }
      let steps: [String] = action == "refresh" ? ["status", "models"] : [action]
      for step: String in steps {
        do {
          let request: FingerprintCommand = step == "detect" ? plan : FingerprintCommand(action: step)
          let event: FingerprintEvent = try await NativeFingerprintClient.perform(request, local: url) { [weak self] progress in
            if let self, self.generation == mark { self.receive(progress) }
          }
          guard mark == generation, !Task.isCancelled else { return }
          if let info: FingerprintBank = event.bank {
            if step == "update" { notice = bank?.builtAt == info.builtAt ? "已是最新版本" : "参考库已更新" }
            bank = info
          } else if event.missing == true { bank = nil }
          if let list: [FingerprintModel] = event.models {
            models = list
            selected = selected.compactMap { previous in list.first { $0.id == previous.id } }
          }
          if step == "detect" {
            guard started, let batch: FingerprintBatch = current, batch.id == mark,
                  !batch.rows.contains(where: { $0.result.decision == "running" }) else { throw FingerprintIssue(code: "incomplete") }
            feedback = FingerprintFeedback(batch)
          }
        } catch {
          guard generation == mark, !Task.isCancelled else { return }
          if step == "status" { bank = nil }
          if step == "models" { models = [] }
          issue = (error as? FingerprintIssue)?.errorDescription ?? NativeRequestError.describe(error)
        }
      }
    }
  }
}
