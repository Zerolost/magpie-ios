import XCTest
@testable import Magpie

final class NativeFingerprintTests: XCTestCase {
  func testFingerprintSearch() {
    for term: String in ["lm.ikale.io", "模型指纹检测", "检测历史", "开始检测"] {
      let rows: [NativeSettingsEntry] = NativeSettingsGroup.matching(term).flatMap(\.entries)
      XCTAssertEqual(rows.map(\.action), [.push(.fingerprint)])
    }
  }

  func testResultDecoding() throws {
    let body: String = #"{"bank":{"models":90,"builtAt":"2026-12-30T05:56:00.421Z","source":"cache","bytes":100},"result":{"decision":"partial","used":1,"candidates":[{"model":"model-a","display_name":"Model A","family_name":"A","probability":null}],"samples":[{"state":"complete","numbers":100,"expected":100,"latency":201}]}}"#
    let event: FingerprintEvent = try JSONDecoder().decode(FingerprintEvent.self, from: Data(body.utf8))
    XCTAssertEqual(event.bank?.models, 90)
    XCTAssertEqual(event.result?.summary, "Model A")
    XCTAssertEqual(event.result?.samples.first?.latency, 201)
    XCTAssertNil(event.result?.candidates.first?.probability)
  }

  @MainActor
  func testReadinessAndCancellation() {
    let store: NativeFingerprintStore = NativeFingerprintStore(isolated: true)
    let item: FingerprintModel = FingerprintModel(id: "model-a", native_endpoints: ["/v1/responses", "/v1/chat/completions"])
    store.models = [item]
    store.choose(item)
    XCTAssertEqual(store.format, .responses)
    XCTAssertFalse(store.ready)
    store.bank = FingerprintBank(builtAt: "2026-12-30", models: 90, bytes: 1024, source: "cache")
    XCTAssertTrue(store.ready)
    store.operation = "detect"
    store.states = ["waiting"]
    XCTAssertFalse(store.ready)
    store.cancel()
    XCTAssertTrue(store.ready)
    XCTAssertTrue(store.states.isEmpty)
    store.start("detect", url: nil)
    XCTAssertFalse(store.busy)
    XCTAssertTrue(store.history.isEmpty)
    XCTAssertNotNil(store.issue)
  }
}

extension NativeFingerprintTests {
  @MainActor
  func testBatchOptionsAndHeaderGuard() {
    let store: NativeFingerprintStore = NativeFingerprintStore(isolated: true)
    let items: [FingerprintModel] = (0..<25).map { FingerprintModel(id: "first/model-\($0)", native_endpoints: [$0 == 0 ? "/v1/messages" : "/v1/responses"]) }
    store.models = items
    store.bank = FingerprintBank(builtAt: "v", models: 90, bytes: 1, source: "cache")
    store.select([items[0]] + items)
    XCTAssertTrue(store.ready)
    XCTAssertEqual(store.command().targets.count, 24)
    XCTAssertEqual(store.command().targets.first?.format, .messages)
    XCTAssertEqual(store.command().targets.last?.format, .responses)
    store.options.strict = true
    store.count = 1
    XCTAssertFalse(store.ready)
    store.count = 3
    store.headerText = "User-Agent: LocalTest\nuser-agent: Duplicate"
    XCTAssertFalse(store.ready)
    store.headerText = "Host: example.invalid"
    XCTAssertFalse(store.ready)
    store.headerText = "X-Title: LocalTest"
    XCTAssertTrue(store.ready)
    XCTAssertEqual(store.command().headers["x-title"], "LocalTest")
  }

  func testHistoryMigrationAndPrivateFields() throws {
    let sample: FingerprintResult.Sample = FingerprintResult.Sample(state: "streaming", numbers: 2, expected: 200)
    let pending: FingerprintResult = FingerprintResult(decision: "running", used: 0, candidates: [], samples: [sample])
    let row: FingerprintRecord = FingerprintRecord(id: UUID(), time: Date(), target: "provider/a", format: .responses, version: "1", result: pending)
    let legacy: Data = try JSONEncoder().encode([row])
    var batch: FingerprintBatch = try XCTUnwrap(FingerprintBatch.decode(legacy).first)
    batch.end("interrupted")
    XCTAssertEqual(batch.rows.first?.result.samples.first?.state, "interrupted")
    var plan: FingerprintCommand = FingerprintCommand(action: "detect")
    plan.account = "fixture@example.invalid"
    plan.headers = ["x-title": "local-only"]
    let report: FingerprintBatch = FingerprintBatch(id: batch.id, time: batch.time, rows: batch.rows, settings: FingerprintSettings(plan), challenges: [], replies: [row.id: ["489,317,421"]])
    for file: Data in [try report.export(), try JSONEncoder().encode([report])] {
      let text: String = String(decoding: file, as: UTF8.self)
      XCTAssertTrue(text.contains("x-title"))
      XCTAssertFalse(text.contains("local-only"))
      XCTAssertFalse(text.contains("@example.invalid"))
      XCTAssertFalse(text.contains("489,317,421"))
    }
  }
}
