import Foundation
import XCTest
@testable import Magpie

@MainActor
final class NativeRuntimeLogTests: XCTestCase {
  func testDecodesCoreDiagnosticStagesAndOutcomes() {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 32)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    let stages: [String] = ["model_directory", "reference_download", "reference_storage", "plugin_storage", "provider_parser"]
    let outcomes: [String] = ["completed", "http_status", "empty_response", "empty_rejected", "timeout", "cancelled", "dns_failure", "tls_failure", "network_failure", "invalid_response", "storage_failure", "response_failure", "write_rejected", "cache_miss", "rejected", "html_response", "invalid_json", "compressed_stream"]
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

  func testOutcomeLevelsDistinguishInformationalWarningsAndErrors() {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: NativeRuntimeLog.Outcome.allCases.count)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    let expected: [NativeRuntimeLog.Level] = [.info, .info, .error, .error, .error, .warning, .error, .warning, .error, .error, .error, .error, .error, .error, .warning, .info, .warning, .error, .error, .info, .error, .error]
    for outcome in NativeRuntimeLog.Outcome.allCases {
      log.record(stage: .core, outcome: outcome)
    }
    XCTAssertEqual(log.events.map(\.outcome), NativeRuntimeLog.Outcome.allCases)
    XCTAssertEqual(log.events.map(\.level), expected)
  }

  func testFiltersCombineLevelStageAndSafeSearchTerms() {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 8)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    log.ingestCoreEvents(Data("[\n      {\"time\":1000,\"stage\":\"model_directory\",\"outcome\":\"http_status\",\"status\":503},\n      {\"time\":2000,\"stage\":\"reference_download\",\"outcome\":\"timeout\"},\n      {\"time\":3000,\"stage\":\"model_directory\",\"outcome\":\"completed\",\"status\":200}\n    ]".utf8))
    XCTAssertEqual(log.filteredEvents(log.events, query: "http 503", level: .error, stage: .modelDirectory).map(\.status), [503])
    XCTAssertEqual(log.filteredEvents(log.events, query: "timeout", level: .error).map(\.stage), [.referenceDownload])
    XCTAssertTrue(log.filteredEvents(log.events, query: "token").isEmpty)
    XCTAssertEqual(log.filteredEvents(log.events, query: "", stage: .modelDirectory).count, 2)
  }

  func testFrozenSnapshotSurvivesOverwriteAndMixedTraceSearch() throws {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 2)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    log.ingestCoreEvents(Data("""
      [
        {"time":1000,"stage":"provider_fetch","outcome":"http_status","status":503,"trace_id":42},
        {"time":2000,"stage":"provider_fetch","outcome":"http_status","status":504,"trace_id":42}
      ]
      """.utf8))
    let frozen: [NativeRuntimeLog.Event] = log.events
    log.record(stage: .navigation, outcome: .completed, status: 200)
    XCTAssertEqual(log.events.map(\.status), [504, 200])
    let matches: [NativeRuntimeLog.Event] = log.filteredEvents(frozen, query: "http #42 模型请求 #42")
    XCTAssertEqual(matches.reversed().map(\.status), [504, 503])
    XCTAssertTrue(log.filteredEvents(frozen, query: "#042").isEmpty)
    XCTAssertTrue(log.filteredEvents(frozen, query: "#42 #43").isEmpty)
    let data: Data = Data(log.export(events: matches).utf8)
    let rows: [[String: Any]] = try XCTUnwrap(try JSONSerialization.jsonObject(with: data) as? [[String: Any]])
    XCTAssertEqual(rows.map { $0["status"] as? Int }, [503, 504])
  }

  func testFilteredExportContainsOnlySelectedSanitizedRows() throws {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 8)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    log.ingestCoreEvents(Data("[\n      {\"time\":1000,\"stage\":\"model_directory\",\"outcome\":\"timeout\",\"duration_ms\":52},\n      {\"time\":2000,\"stage\":\"reference_download\",\"outcome\":\"completed\",\"status\":204}\n    ]".utf8))
    let selected: [NativeRuntimeLog.Event] = log.filteredEvents(log.events, query: "timeout")
    let text: String = log.export(events: selected)
    let rows: [[String: Any]] = try XCTUnwrap(try JSONSerialization.jsonObject(with: Data(text.utf8)) as? [[String: Any]])
    XCTAssertEqual(rows.count, 1)
    XCTAssertEqual(rows.first?["outcome"] as? String, "timeout")
    XCTAssertEqual(Set(rows.first?.keys.map { $0 } ?? []), Set(["time", "level", "stage", "outcome", "status", "duration_ms"]))
    XCTAssertFalse(text.contains("reference_download"))
  }

  func testRuntimeLogPollerRequiresEnabledDiagnosticsAndActiveApp() {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 2)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    let poller: NativeRuntimeLogPoller = NativeRuntimeLogPoller(log: log)
    defer { poller.stop() }
    poller.update(diagnosticsEnabled: false, appIsActive: true)
    XCTAssertFalse(poller.isPolling)
    poller.update(diagnosticsEnabled: true, appIsActive: false)
    XCTAssertFalse(poller.isPolling)
    poller.update(diagnosticsEnabled: true, appIsActive: true)
    XCTAssertTrue(poller.isPolling)
    poller.update(diagnosticsEnabled: true, appIsActive: true)
    XCTAssertTrue(poller.isPolling)
    poller.update(diagnosticsEnabled: true, appIsActive: false)
    XCTAssertFalse(poller.isPolling)
    poller.update(diagnosticsEnabled: true, appIsActive: true)
    XCTAssertTrue(poller.isPolling)
    poller.stop()
    XCTAssertFalse(poller.isPolling)
  }

  func testRingBufferOverwritePreservesChronologicalOrder() {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 3)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    for status in 201..<205 { log.record(stage: .navigation, outcome: .completed, status: status) }
    XCTAssertEqual(log.events.map { $0.status }, [202, 203, 204])
    XCTAssertEqual(log.retainedCount, 3)
    XCTAssertEqual(log.overwrittenEventCount, 1)
    log.clear()
    XCTAssertEqual(log.retainedCount, 0)
    XCTAssertEqual(log.overwrittenEventCount, 0)
  }

  func testRequestTraceRetainsCountsAndRejectsUnknownFields() throws {
    let log: NativeRuntimeLog = NativeRuntimeLog()
    XCTAssertEqual(log.maximumCount, 3000)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    let row: [String: Any] = ["stage": "provider_fetch", "source": "plugin_loader", "outcome": "loader_failure", "time": 1001, "attempt": 1, "request_bytes": 98, "response_bytes": 0, "trace_id": 42, "method": "POST", "endpoint": "chat_completions", "failure_point": "loader_call", "duration_us": 185, "duration_ms": 0, "body": "NEVER_EXPORT"]
    let transport: [String: Any] = ["stage": "provider_transport", "source": "upstream_transport", "outcome": "completed", "time": 1000, "request_bytes": 110, "sent_bytes": 110, "response_bytes": 130, "trace_id": 42, "method": "POST", "endpoint": "chat_completions", "status": 200]
    log.ingestCoreEvents(try JSONSerialization.data(withJSONObject: [transport, row]))
    let event: NativeRuntimeLog.Event = try XCTUnwrap(log.events.last)
    XCTAssertTrue(event.copyText.contains("185 µs"))
    XCTAssertEqual(log.filteredEvents(log.events, query: "#42 POST").count, 2)
    XCTAssertEqual(log.filteredEvents(log.events, query: "#4").count, 0)
    let rows: [[String: Any]] = try exportedRows(log)
    XCTAssertEqual(rows.count, 2)
    XCTAssertEqual(rows.first?["sent_bytes"] as? Int, 110)
    XCTAssertNil(rows.last?["sent_bytes"])
    XCTAssertEqual(rows.last?["trace_id"] as? Int, 42)
    XCTAssertEqual(rows.last?["duration_us"] as? Int, 185)
    XCTAssertEqual(rows.last?["failure_point"] as? String, "loader_call")
    for name in ["method", "endpoint", "failure_point"] {
      var unsafe: [String: Any] = row
      unsafe[name] = "NEVER_EXPORT"
      log.ingestCoreEvents(try JSONSerialization.data(withJSONObject: [unsafe]))
    }
    XCTAssertEqual(log.events.count, 2)
    XCTAssertFalse(log.export().contains("NEVER_EXPORT"))
  }

  func testProviderFetchDiagnosticsDecodeAndExportByteCounts() throws {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 4)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    let data: Data = Data("[{\"time\":1000,\"stage\":\"provider_fetch\",\"source\":\"plugin_loader\",\"outcome\":\"empty_response\",\"status\":200,\"duration_ms\":7,\"attempt\":1,\"request_bytes\":42,\"response_bytes\":0}]".utf8)
    log.ingestCoreEvents(data)
    let event: NativeRuntimeLog.Event = try XCTUnwrap(log.events.first)
    XCTAssertEqual(event.stage, .providerFetch)
    XCTAssertEqual(event.source, .pluginLoader)
    XCTAssertEqual(event.attempt, 1)
    XCTAssertEqual(event.requestBytes, 42)
    XCTAssertEqual(event.responseBytes, 0)
    let rows: [[String: Any]] = try exportedRows(log)
    XCTAssertEqual(rows.first?["source"] as? String, "plugin_loader")
    XCTAssertEqual(rows.first?["request_bytes"] as? Int, 42)
    XCTAssertEqual(rows.first?["response_bytes"] as? Int, 0)
  }

  func testGatewayParserDiagnosticsDecodeWithoutTransportFields() throws {
    let log: NativeRuntimeLog = NativeRuntimeLog(capacity: 4)
    log.setEnabled(true)
    defer { log.setEnabled(false) }
    let data: Data = Data("[{\"time\":1000,\"stage\":\"provider_parser\",\"source\":\"gateway_not_api_reply\",\"outcome\":\"invalid_json\",\"status\":200}]".utf8)
    log.ingestCoreEvents(data)
    let event: NativeRuntimeLog.Event = try XCTUnwrap(log.events.first)
    XCTAssertEqual(event.stage, .providerParser)
    XCTAssertEqual(event.source, .gatewayNotAPIReply)
    XCTAssertEqual(event.outcome, .invalidJSON)
    XCTAssertEqual(event.status, 200)
    XCTAssertNil(event.attempt)
    XCTAssertNil(event.requestBytes)
    XCTAssertNil(event.responseBytes)
    let rows: [[String: Any]] = try exportedRows(log)
    XCTAssertEqual(rows.first?["stage"] as? String, "provider_parser")
    XCTAssertEqual(rows.first?["source"] as? String, "gateway_not_api_reply")
    XCTAssertEqual(rows.first?["outcome"] as? String, "invalid_json")
    XCTAssertFalse(log.events.first?.message.contains("请求") == true)
  }

  private func exportedRows(_ log: NativeRuntimeLog) throws -> [[String: Any]] {
    try XCTUnwrap(try JSONSerialization.jsonObject(with: Data(log.export().utf8)) as? [[String: Any]])
  }
}
