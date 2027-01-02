import XCTest
import SwiftUI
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

extension NativeFingerprintTests {
  private func probe(_ target: String, status: String = "scored") -> FingerprintRecord {
    let first: FingerprintResult.Candidate = .init(model: "vendor/orbit-5.2", display_name: "Orbit 5.2", family_name: "Orbit", probability: 0.87, score: 2.5)
    let sample: FingerprintResult.Sample = .init(state: "complete", numbers: 100, expected: 100)
    let result: FingerprintResult = .init(decision: status, used: 3, candidates: [first], samples: Array(repeating: sample, count: 3))
    return FingerprintRecord(id: UUID(), time: Date(), target: target, format: .chat, version: "test", result: result)
  }

  private func group(_ rows: [FingerprintRecord]) -> FingerprintBatch {
    FingerprintBatch(id: UUID(), time: Date(), rows: rows, settings: nil, challenges: [])
  }

  func testFingerprintIdentityAndVersion() {
    XCTAssertEqual(probe("provider/ORBIT_5.2").comparison, .same)
    XCTAssertEqual(probe("orbit-5.2-mini").comparison, .different)
    XCTAssertEqual(probe("orbit-5.1").comparison, .different)
    XCTAssertEqual(probe("orbit-52").comparison, .different)
    XCTAssertEqual(probe("未公开模型").comparison, .undecided)
    var row: FingerprintRecord = probe("orbit-5.2")
    row.result.samples.removeLast()
    XCTAssertEqual(row.comparison, .undecided)
    let candidate: FingerprintResult.Candidate = .init(model: "x", display_name: "X", family_name: "X", probability: 0.5, score: 1)
    row.result = FingerprintResult(decision: "scored", used: 3, candidates: [candidate, candidate], samples: probe("x").result.samples)
    XCTAssertEqual(row.comparison, .undecided)
  }

  func testFeedbackRequiresScoredBatch() throws {
    let a: FingerprintRecord = probe("orbit-5.2")
    let b: FingerprintRecord = probe("orbit-5.3")
    XCTAssertNil(FingerprintFeedback(group([])))
    for status: String in ["cancelled", "running", "partial", "not_model", "interrupted", "timeout", "route_changed", "unscorable", "analysis_error"] {
      XCTAssertNil(FingerprintFeedback(group([a, probe("orbit-5.2", status: status)])))
    }
    let batch: FingerprintBatch = group([a,b])
    let message: FingerprintFeedback = try XCTUnwrap(FingerprintFeedback(batch))
    XCTAssertEqual(message.id, batch.id)
    XCTAssertFalse(message.matched)
    XCTAssertEqual(message.detail, "2 个模型中有 1 个相符")
    XCTAssertTrue(try XCTUnwrap(FingerprintFeedback(group([a, a]))).matched)
    XCTAssertEqual(FingerprintFeedback(group([b]))?.detail, "更接近 Orbit 5.2")
  }

  @MainActor
  func testFeedbackClearsOnCancelAndIsNotRestored() throws {
    let store: NativeFingerprintStore = NativeFingerprintStore(isolated: true)
    let batch: FingerprintBatch = group([probe("orbit-5.2")])
    store.history = try FingerprintBatch.decode(JSONEncoder().encode([batch]))
    XCTAssertNil(store.feedback)
    store.feedback = FingerprintFeedback(batch)
    XCTAssertNotNil(store.feedback)
    store.cancel()
    XCTAssertNil(store.feedback)
  }

  @MainActor
  func testFingerprintFeedbackFrames() throws {
    for target: String in ["orbit-5.2", "orbit-5.3"] {
      let item: FingerprintFeedback = try XCTUnwrap(FingerprintFeedback(group([probe(target)])))
      let prefix: String = item.matched ? "MagpieCheck-Matched" : "MagpieCheck-Different"
      for index: Int in 0...32 {
        try autoreleasepool {
          let elapsed: TimeInterval = index == 0 ? 0.78 : Double(index - 1) / 16
          let view = ZStack(alignment: .top) {
            Color(uiColor: .systemGroupedBackground)
            FingerprintTrails(matched: item.matched, elapsed: elapsed)
            FingerprintBanner(item: item).padding(.top, 12)
          }.frame(width: 390, height: 350).environment(\.colorScheme, .light)
          let renderer = ImageRenderer(content: view)
          renderer.scale = index == 0 ? 2 : 1
          let data: Data = try XCTUnwrap(renderer.uiImage?.pngData())
          XCTAssertGreaterThan(data.count, 1500)
          let shot: XCTAttachment = XCTAttachment(data: data, uniformTypeIdentifier: "public.png")
          shot.name = index == 0 ? prefix : "\(prefix)-\(index)"
          shot.lifetime = .keepAlways
          add(shot)
        }
      }
    }
  }
}
