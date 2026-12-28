import Foundation
import XCTest
@testable import Magpie

final class NativeRequestTests: XCTestCase {
  private let decoder = NativeRequestDecoder(instance: "local", webKey: "fixture-login")
  private let now = Date(timeIntervalSince1970: 1_800_000_000)

  private func route(_ id: Int, at time: Date, done: Bool = true) -> String {
    let date = ISO8601DateFormatter().string(from: time)
    return """
    {"id":\(id),"time":"\(date)","model":"group/test","done":\(done),"status":200,"ms":901,"tokens":51,"out":12,"queued":28,"sent":145,"ttft":310,"firstText":540,"cost":0.24,"priced":true,"unpriced":0,
     "sessionTitle":"PRIVATE_FIXTURE","callerKeyName":"PRIVATE_FIXTURE","prompt":{"text":"PRIVATE_FIXTURE"},
     "tries":[{"id":"PRIVATE_FIXTURE","model":"alpha","done":true,"status":429,"error":"PRIVATE_FIXTURE"},
              {"id":"PRIVATE_FIXTURE","model":"alpha","done":true,"status":500},
              {"id":"other","model":"beta","done":\(done),"status":200,"firstText":69}]}
    """
  }

  private func trace(_ routes: [String], decoder custom: NativeRequestDecoder? = nil) throws -> [NativeRequestEntry] {
    try (custom ?? decoder).trace(Data("{\"routes\":[\(routes.joined(separator: ","))]}".utf8))
  }

  private func ledger(_ rows: String) throws -> [NativeRequestEntry] {
    try decoder.ledger(Data("{\"period\":\"30d\",\"rows\":[\(rows)]}".utf8))
  }

  func testTraceDoesNotRetainSensitiveFieldsOrMistakeRetryForFailure() throws {
    let row = try XCTUnwrap(trace([route(1, at: now)]).first)
    XCTAssertEqual(row.model, "beta")
    XCTAssertEqual(row.state, .complete)
    XCTAssertEqual(row.retries, 2)
    XCTAssertEqual(row.fallbacks, 1)
    XCTAssertEqual(row.attempts.map(\.switched), [false, false, true])
    XCTAssertEqual(row.attempts.first?.failure, .limit)
    XCTAssertEqual(row.ttft, 310)
    XCTAssertEqual(row.firstText, 540)
    XCTAssertEqual(row.input, 39)
    XCTAssertEqual(row.output, 12)
    XCTAssertFalse(row.summary)
    XCTAssertFalse(String(decoding: try JSONEncoder().encode(row), as: UTF8.self).contains("PRIVATE_FIXTURE"))
    let incomplete = try XCTUnwrap(trace([route(2, at: now, done: false)]).first)
    XCTAssertEqual(incomplete.state, .waiting)
    XCTAssertNil(incomplete.costUSD)
  }

  func testLedgerFiltersForwardedAttemptsAndOtherComputers() throws {
    let rows = try ledger("""
    {"t":"2026-12-26T03:00:00.123456789Z","route_id":7,"handed_on":true,"status":503,"model":"alpha"},
    {"t":"2026-12-26T03:00:00Z","route_id":7,"tries":2,"model":"beta","first_text_ms":74,"ttft_ms":13,"in":5,"out":10,"status":200,"priced":true,"cost":2},
    {"t":"2026-12-26T03:00:01Z","route_id":8,"status":499,"err_type":"agent_canceled","model":"fixture-login"},
    {"t":"2026-12-26T03:00:02.123456789Z","computer":"remote","model":"alpha"},
    {"t":"2026-12-26T03:00:03.123456789Z","model":"https://example.invalid/?k=PRIVATE_FIXTURE","status":504,"err":"PRIVATE_FIXTURE"}
    """)
    XCTAssertEqual(rows.count, 3)
    XCTAssertTrue(rows.allSatisfy(\.summary))
    XCTAssertTrue(rows[0].title.contains("仅有摘要"))
    XCTAssertEqual(rows[0].id, "local:7")
    XCTAssertEqual(rows[0].retries, 1)
    XCTAssertEqual(rows[0].firstText, 74)
    XCTAssertEqual(rows[0].ttft, 13)
    XCTAssertNil(rows[0].costUSD)
    XCTAssertEqual(rows[1].state, .canceled)
    XCTAssertEqual(rows[1].model, "未公开模型")
    XCTAssertEqual(rows[2].failure, .timeout)
    XCTAssertFalse(String(decoding: try JSONEncoder().encode(rows), as: UTF8.self).contains("PRIVATE_FIXTURE"))
    XCTAssertThrowsError(try decoder.ledger(Data("{}".utf8)))
    XCTAssertThrowsError(try decoder.trace(Data("{\"routes\":null}".utf8)))
    XCTAssertThrowsError(try ledger("{\"t\":\"bad\",\"model\":\"alpha\"}"))
  }

  func testOnlyModelLabelsSurviveCollection() throws {
    for sample in ["PRIVATE_FIXTURE", "Bearer example", "alpha/fixture-login", "a@example.invalid", "model?key=fixture", "alpha/../beta", String(repeating: "x", count: 128)] {
      XCTAssertEqual(NativeRequestEntry.safeModel(sample, excluding: "fixture-login"), "未公开模型")
    }
    XCTAssertEqual(NativeRequestEntry.safeModel("provider/alpha-3.2", excluding: "fixture-login"), "alpha-3.2")
    let partial = route(3, at: now).replacingOccurrences(of: "\"unpriced\":0", with: "\"unpriced\":1")
    let sample = try XCTUnwrap(trace([partial]).first)
    XCTAssertNil(sample.costUSD)
  }

  func testWebAccessKeepsBasePathAndRejectsUnrelatedResponses() throws {
    let base = try XCTUnwrap(URL(string: "https://example.invalid/prefix"))
    let client = try NativeRequestClient(base: base, key: "fixture-login")
    let login = client.signIn()
    XCTAssertEqual(login.url?.path, "/prefix/_magpie/sign-in")
    XCTAssertEqual(login.httpMethod, "POST")
    XCTAssertNil(login.url?.query)
    let field = ["magpie_web_8080", client.key].joined(separator: "=")
    let header = ["Set-Cookie": field + "; Path=/; HttpOnly; Secure; SameSite=Lax"]
    let url = try XCTUnwrap(login.url)
    let accepted = try XCTUnwrap(HTTPURLResponse(url: url, statusCode: 303, httpVersion: nil, headerFields: header))
    let cookie = try client.cookie(from: accepted)
    XCTAssertFalse(cookie.isEmpty)
    let request = client.request(trace: false, cookie: cookie)
    XCTAssertEqual(request.url?.path, "/prefix/api/usage/requests")
    XCTAssertFalse(request.httpShouldHandleCookies)
    XCTAssertFalse(request.url?.absoluteString.contains("fixture-login") == true)
    XCTAssertNil(request.value(forHTTPHeaderField: "Authorization"))
    XCTAssertEqual(client.request(trace: true, cookie: cookie).url?.path, "/prefix/api/gateway/trace")
    let wrong = try XCTUnwrap(HTTPURLResponse(url: base, statusCode: 303, httpVersion: nil, headerFields: header))
    XCTAssertThrowsError(try client.cookie(from: wrong))
    let denied = try XCTUnwrap(HTTPURLResponse(url: url, statusCode: 403, httpVersion: nil, headerFields: nil))
    XCTAssertThrowsError(try client.cookie(from: denied))
    XCTAssertThrowsError(try NativeRequestClient(base: base, key: "fixture&invalid"))
  }

  private func directory() throws -> URL {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
    try FileManager.default.createDirectory(at: url, withIntermediateDirectories: true)
    addTeardownBlock { try FileManager.default.removeItem(at: url) }
    return url
  }

  func testRestartMergeClearAndDailySummary() async throws {
    let folder = try directory()
    let stats = folder.appendingPathComponent("snapshot.plist")
    let store = NativeRequestHistory(directory: folder, statisticsURL: stats)
    let remote = UUID().uuidString
    let ids: Set<String> = ["local", remote]
    let value = route(1, at: now)
    let local = try trace([value])
    let other = try trace([value], decoder: NativeRequestDecoder(instance: remote, webKey: ""))
    let timestamp = ISO8601DateFormatter().string(from: now)
    let summary = try ledger("{\"t\":\"\(timestamp)\",\"model\":\"beta\",\"status\":200,\"route_id\":1}")
    let failed = try ledger("{\"t\":\"\(timestamp)\",\"model\":\"alpha\",\"status\":401,\"route_id\":2}")
    let pending = try trace([route(3, at: now, done: false)])
    let batch = local + local + other + failed + pending
    let first = try await store.update(instances: ids, adding: batch, now: now)
    XCTAssertEqual(first.entries.count, 4)
    XCTAssertTrue(first.shared)
    let snapshot = try XCTUnwrap(NativeRequestStatistics.read(from: stats, now: now))
    XCTAssertEqual(snapshot.total.calls, 3)
    XCTAssertEqual(snapshot.total.errors, 1)
    XCTAssertEqual(snapshot.total.lastErrorAt, now)
    XCTAssertEqual(snapshot.total.buckets.count, 6)
    XCTAssertEqual(snapshot.total.buckets[Calendar.current.component(.hour, from: now) / 4], 3)
    XCTAssertEqual(snapshot.instances[remote]?.costUSD, 0.24)
    XCTAssertNil(snapshot.total.costUSD)
    XCTAssertNil(NativeRequestStatistics.read(from: stats, now: now.addingTimeInterval(172800)))
    let restarted = NativeRequestHistory(directory: folder, statisticsURL: stats)
    let restored = try await restarted.update(instances: ids, adding: summary, now: now)
    XCTAssertEqual(restored.entries, first.entries)
    let cleared = try await restarted.update(instances: ids, clearing: "local", now: now)
    XCTAssertEqual(cleared.entries, other)
    let reloaded = NativeRequestHistory(directory: folder, statisticsURL: stats)
    let replay = try await reloaded.update(instances: ids, adding: batch, now: now)
    XCTAssertEqual(replay.entries, other)
    let afterClear = try trace([route(4, at: now.addingTimeInterval(5))])
    let fresh = try await reloaded.update(instances: ["local"], adding: afterClear, now: now.addingTimeInterval(10))
    XCTAssertEqual(fresh.entries, afterClear)
    XCTAssertEqual(fresh.statistics.total.calls, 1)
    let expired = try await reloaded.update(instances: ["local"], now: now.addingTimeInterval(31 * 86400))
    XCTAssertTrue(expired.entries.isEmpty)
  }

  func testPerInstanceAndGlobalLimits() async throws {
    let folder = try directory()
    let store = NativeRequestHistory(directory: folder, statisticsURL: nil)
    let ids = (0..<4).map { _ in UUID().uuidString }
    var rows: [NativeRequestEntry] = []
    let stamp = ISO8601DateFormatter().string(from: now)
    for instance in ids {
      let parser = NativeRequestDecoder(instance: instance, webKey: "")
      for start in stride(from: 1, through: NativeRequestHistory.perInstance + 1, by: 200) {
        let page = (start..<(start + 200)).map { id in
          "{\"t\":\"\(stamp)\",\"model\":\"beta\",\"route_id\":\(id)}"
        }.joined(separator: ",")
        rows += try parser.ledger(Data("{\"period\":\"30d\",\"rows\":[\(page)]}".utf8))
      }
    }
    let snapshot = try await store.update(instances: Set(ids), adding: rows, now: now)
    XCTAssertEqual(snapshot.entries.count, NativeRequestHistory.capacity)
    for instance in ids {
      XCTAssertLessThanOrEqual(snapshot.entries.filter { $0.instance == instance }.count, NativeRequestHistory.perInstance)
    }
    XCTAssertFalse(snapshot.shared)
  }

  func testWidgetReloadDelayAndNoSharedWriteOnFailure() async throws {
    XCTAssertEqual(NativeRequestHistory.reloadDelay(after: .distantPast, now: now), 0)
    XCTAssertEqual(NativeRequestHistory.reloadDelay(after: now, now: now.addingTimeInterval(60)), 240)
    XCTAssertEqual(NativeRequestHistory.reloadDelay(after: now, now: now.addingTimeInterval(300)), 0)
    let folder = try directory()
    let store = NativeRequestHistory(directory: folder, statisticsURL: folder)
    let sample = try trace([route(1, at: now)])
    let result = try await store.update(instances: ["local"], adding: sample, now: now)
    XCTAssertFalse(result.shared)
    XCTAssertEqual(result.entries, sample)
    let reloaded = NativeRequestHistory(directory: folder, statisticsURL: nil)
    let recovered = try await reloaded.update(instances: ["local"], now: now)
    XCTAssertEqual(recovered.entries, sample)
  }

  func testCanceledCollectionCannotWriteHistory() async throws {
    let folder = try directory()
    let store = NativeRequestHistory(directory: folder, statisticsURL: nil)
    let sample = try trace([route(3, at: now)])
    let task = Task {
      withUnsafeCurrentTask { $0?.cancel() }
      return try await store.update(instances: ["local"], adding: sample)
    }
    do {
      _ = try await task.value
      XCTFail("已取消的任务不能写入历史")
    } catch is CancellationError {
      let recovered = try await store.update(instances: ["local"], now: now)
      XCTAssertTrue(recovered.entries.isEmpty)
    }
  }

  func testCorruptHistoryNotOverwritten() async throws {
    let folder = try directory()
    let parent = folder.appendingPathComponent("RequestHistory", isDirectory: true)
    try FileManager.default.createDirectory(at: parent, withIntermediateDirectories: true)
    let file = parent.appendingPathComponent("v1.plist")
    let broken = Data("bad archive".utf8)
    try broken.write(to: file)
    let history = NativeRequestHistory(directory: folder, statisticsURL: nil)
    do {
      _ = try await history.update(instances: ["local"], now: now)
      XCTFail("应提示历史不可读")
    } catch {
      XCTAssertEqual(try Data(contentsOf: file), broken)
    }
  }
}
