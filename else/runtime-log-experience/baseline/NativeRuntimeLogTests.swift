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

  func testCoreEventExtraFieldsNeverReachDecodedEventsMessagesOrExport() throws {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 3)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    let fields: [String: String] = [
      "url": "https://FICTIONAL_NATIVE_PRIVACY_URL.invalid/not-a-real-endpoint",
      "path": "/FICTIONAL_NATIVE_PRIVACY_PATH/not-a-user-file",
      "token": "FICTIONAL_NATIVE_PRIVACY_TOKEN_NOT_A_CREDENTIAL",
      "body": "FICTIONAL_NATIVE_PRIVACY_BODY_NOT_USER_CONTENT",
      "message": "FICTIONAL_NATIVE_PRIVACY_MESSAGE_NOT_A_LOG",
      "error": "FICTIONAL_NATIVE_PRIVACY_ERROR_NOT_AN_EXCEPTION"
    ]
    var rows: [[String: Any]] = [
      ["time": 1000, "stage": "model_directory", "outcome": "http_status", "status": 503, "duration_ms": 27],
      ["time": 2000, "stage": "reference_download", "outcome": "completed"]
    ]
    for index in rows.indices {
      for (key, value) in fields { rows[index][key] = value }
    }
    log.ingestCoreEvents(try JSONSerialization.data(withJSONObject: rows))
    XCTAssertEqual(log.events.count, 2)
    XCTAssertEqual(log.events.map { $0.time.timeIntervalSince1970 }, [1, 2])
    XCTAssertEqual(log.events.map { $0.stage }, [.modelDirectory, .referenceDownload])
    XCTAssertEqual(log.events.map { $0.outcome }, [.httpStatus, .completed])
    XCTAssertEqual(log.events.map { $0.level }, [.error, .info])
    XCTAssertEqual(log.events.map { $0.status }, [503, nil])
    XCTAssertEqual(log.events.map { $0.durationMS }, [27, nil])
    XCTAssertEqual(log.events.map { $0.message }, ["模型目录 · HTTP 状态异常 · HTTP 503 · 27 ms", "参考库下载 · 完成"])
    let decoded: String = String(decoding: try JSONEncoder().encode(log.events), as: UTF8.self)
    for text in [decoded, log.events.map { $0.message }.joined(separator: "\n"), log.export()] {
      XCTAssertFalse(text.contains("FICTIONAL_NATIVE_PRIVACY_"))
    }
    let exported: [[String: Any]] = try exportedRows(log)
    XCTAssertEqual(exported.count, 2)
    let keys: Set<String> = ["time", "level", "stage", "outcome", "status", "duration_ms"]
    for row in exported { XCTAssertEqual(Set(row.keys), keys) }
    XCTAssertEqual(exported.first?["status"] as? Int, 503)
    XCTAssertEqual(exported.first?["duration_ms"] as? Int, 27)
    XCTAssertTrue(exported.last?["status"] is NSNull)
    XCTAssertTrue(exported.last?["duration_ms"] is NSNull)
  }

  func testCoreEventUnknownEnumsAndWrongTypesFailClosed() throws {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 4)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    log.record(stage: .navigation, outcome: .completed)
    let before: [NativeRuntimeLog.Event] = log.events
    let exportedBefore: String = log.export()
    let revisionBefore: UInt64 = log.revision
    let valid: [String: Any] = ["time": 1000, "stage": "model_directory", "outcome": "completed", "status": 200, "duration_ms": 1]
    let invalidFields: [(name: String, field: String, value: Any)] = [
      ("unknown stage", "stage", "FICTIONAL_NATIVE_PRIVACY_UNKNOWN_STAGE"),
      ("unknown outcome", "outcome", "FICTIONAL_NATIVE_PRIVACY_UNKNOWN_OUTCOME"),
      ("time string", "time", "FICTIONAL_NATIVE_PRIVACY_TIME"),
      ("stage object", "stage", ["value": "FICTIONAL_NATIVE_PRIVACY_STAGE"]),
      ("outcome array", "outcome", ["FICTIONAL_NATIVE_PRIVACY_OUTCOME"]),
      ("status string", "status", "FICTIONAL_NATIVE_PRIVACY_STATUS"),
      ("duration string", "duration_ms", "FICTIONAL_NATIVE_PRIVACY_DURATION")
    ]
    for fixture in invalidFields {
      var invalid: [String: Any] = valid
      invalid[fixture.field] = fixture.value
      log.ingestCoreEvents(try JSONSerialization.data(withJSONObject: [valid, invalid, valid]))
      XCTAssertEqual(log.events, before, fixture.name)
      XCTAssertEqual(log.revision, revisionBefore, fixture.name)
      XCTAssertEqual(log.export(), exportedBefore, fixture.name)
      XCTAssertFalse(log.events.map { $0.message }.joined().contains("FICTIONAL_NATIVE_PRIVACY_"), fixture.name)
    }
  }

  func testDefaultDisabledAndDisableClearsWithoutRevival() throws {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 3)
    defer { log.setEnabled(false) }
    let data: Data = Data("[{\"time\":1000,\"stage\":\"model_directory\",\"outcome\":\"completed\",\"status\":201}]".utf8)
    log.record(stage: .navigation, outcome: .completed, status: 202)
    log.ingestCoreEvents(data)
    XCTAssertTrue(log.events.isEmpty)
    XCTAssertTrue(try exportedRows(log).isEmpty)
    log.setEnabled(true)
    XCTAssertTrue(log.events.isEmpty)
    log.record(stage: .navigation, outcome: .completed, status: 202)
    log.ingestCoreEvents(data)
    XCTAssertEqual(log.events.map { $0.status }, [202, 201])
    log.setEnabled(false)
    XCTAssertTrue(log.events.isEmpty)
    XCTAssertTrue(try exportedRows(log).isEmpty)
    log.record(stage: .navigation, outcome: .failed, status: 503)
    log.ingestCoreEvents(data)
    XCTAssertTrue(log.events.isEmpty)
    XCTAssertTrue(try exportedRows(log).isEmpty)
    log.setEnabled(true)
    XCTAssertTrue(log.events.isEmpty)
    XCTAssertTrue(try exportedRows(log).isEmpty)
    log.record(stage: .navigation, outcome: .completed, status: 204)
    XCTAssertEqual(log.events.map { $0.status }, [204])
    XCTAssertEqual(try exportedRows(log).map { $0["status"] as? Int }, [204])
  }

  func testClearDiscardsBufferedEventsAndRetainsOnlyNewEvents() throws {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 3)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    log.record(stage: .navigation, outcome: .completed, status: 201)
    log.ingestCoreEvents(Data("[{\"time\":1000,\"stage\":\"reference_storage\",\"outcome\":\"completed\",\"status\":202}]".utf8))
    XCTAssertEqual(log.events.count, 2)
    log.clear()
    XCTAssertTrue(log.events.isEmpty)
    XCTAssertTrue(try exportedRows(log).isEmpty)
    log.record(stage: .navigation, outcome: .completed, status: 203)
    XCTAssertEqual(log.events.map { $0.status }, [203])
    XCTAssertEqual(try exportedRows(log).map { $0["status"] as? Int }, [203])
  }

  func testRingBufferOverwritePreservesChronologicalOrder() {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 3)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    for status in 201..<205 { log.record(stage: .navigation, outcome: .completed, status: status) }
    XCTAssertEqual(log.events.map { $0.status }, [202, 203, 204])
  }

  private func exportedRows(_ log: NativeRuntimeLog) throws -> [[String: Any]] {
    try XCTUnwrap(try JSONSerialization.jsonObject(with: Data(log.export().utf8)) as? [[String: Any]])
  }
}
