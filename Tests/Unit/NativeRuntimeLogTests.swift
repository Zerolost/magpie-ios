import Foundation
import XCTest
@testable import Magpie

@MainActor
final class NativeRuntimeLogTests: XCTestCase {
  func testDecodesCoreDiagnosticStagesAndOutcomes() {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 32)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    let stages: [String] = ["model_directory", "reference_download", "reference_storage", "plugin_storage"]
    let outcomes: [String] = ["completed", "http_status", "empty_response", "empty_rejected", "timeout", "cancelled", "dns_failure", "tls_failure", "network_failure", "invalid_response", "storage_failure", "response_failure", "write_rejected", "cache_miss", "rejected"]
    let rows: [String] = outcomes.enumerated().map { item in
      "{\"time\":\(1000 + item.offset),\"stage\":\"\(stages[item.offset % stages.count])\",\"outcome\":\"\(item.element)\"}"
    }
    log.ingestCoreEvents(Data("[\(rows.joined(separator: ","))]".utf8))
    XCTAssertEqual(log.events.count, outcomes.count)
    XCTAssertEqual(log.events.map { $0.outcome.rawValue }, outcomes)
    XCTAssertEqual(log.events.map { $0.stage.rawValue }, outcomes.indices.map { stages[$0 % stages.count] })
  }
}
