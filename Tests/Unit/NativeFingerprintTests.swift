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
