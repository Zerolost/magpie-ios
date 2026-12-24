import Combine
import Foundation

@MainActor
final class NativeRuntimeLog: ObservableObject {
  enum Stage: String, Codable, CaseIterable {
    case core
    case navigation
    case modelDirectory = "model_directory"
    case referenceDownload = "reference_download"
    case referenceStorage = "reference_storage"
    case pluginStorage = "plugin_storage"
    case providerFetch = "provider_fetch"
    case providerTransport = "provider_transport"
    case providerParser = "provider_parser"

    var title: String {
      switch self {
      case .core: return "核心"
      case .navigation: return "网页导航"
      case .modelDirectory: return "模型目录"
      case .referenceDownload: return "参考库下载"
      case .referenceStorage: return "参考库存储"
      case .pluginStorage: return "插件存储"
      case .providerFetch: return "模型请求"
      case .providerTransport: return "上游传输"
      case .providerParser: return "网关响应解析"
      }
    }
  }

  enum Source: String, Codable, CaseIterable {
    case upstreamTransport = "upstream_transport"
    case pluginLoader = "plugin_loader"
    case gatewayNotAPIReply = "gateway_not_api_reply"

    var title: String {
      switch self {
      case .upstreamTransport: return "上游传输"
      case .pluginLoader: return "插件 loader"
      case .gatewayNotAPIReply: return "NotAnAPIReply"
      }
    }
  }

  enum Outcome: String, Codable, CaseIterable {
    case started
    case completed
    case failed
    case httpStatus = "http_status"
    case emptyResponse = "empty_response"
    case emptyRejected = "empty_rejected"
    case timeout
    case cancelled
    case dnsFailure = "dns_failure"
    case tlsFailure = "tls_failure"
    case networkFailure = "network_failure"
    case invalidResponse = "invalid_response"
    case storageFailure = "storage_failure"
    case responseFailure = "response_failure"
    case writeRejected = "write_rejected"
    case cacheMiss = "cache_miss"
    case rejected
    case htmlResponse = "html_response"
    case invalidJSON = "invalid_json"
    case compressedStream = "compressed_stream"

    var title: String {
      switch self {
      case .started: return "开始"
      case .completed: return "完成"
      case .failed: return "失败"
      case .httpStatus: return "HTTP 状态异常"
      case .emptyResponse: return "HTTP 空响应"
      case .emptyRejected: return "空响应被拒绝"
      case .timeout: return "超时"
      case .cancelled: return "已取消"
      case .dnsFailure: return "DNS 失败"
      case .tlsFailure: return "TLS 失败"
      case .networkFailure: return "网络失败"
      case .invalidResponse: return "响应无效"
      case .storageFailure: return "本地存储失败"
      case .responseFailure: return "响应传输失败"
      case .writeRejected: return "写入被拒绝"
      case .cacheMiss: return "缓存未命中"
      case .rejected: return "请求被拒绝"
      case .htmlResponse: return "HTML 响应"
      case .invalidJSON: return "JSON 无效"
      case .compressedStream: return "压缩流未解析"
      }
    }

    var level: Level {
      switch self {
      case .started, .completed, .cacheMiss:
        return .info
      case .cancelled, .emptyRejected, .writeRejected, .rejected:
        return .warning
      case .failed, .httpStatus, .emptyResponse, .timeout, .dnsFailure, .tlsFailure, .networkFailure,
           .invalidResponse, .storageFailure, .responseFailure, .htmlResponse, .invalidJSON:
        return .error
      case .compressedStream:
        return .info
      }
    }
  }

  struct Event: Identifiable, Codable, Equatable {
    let id: UUID
    let time: Date
    let level: Level
    let stage: Stage
    let source: Source?
    let outcome: Outcome
    let status: Int?
    let durationMS: Int64?
    let attempt: Int?
    let requestBytes: Int64?
    let responseBytes: Int64?

    var message: String {
      var parts = [stage.title]
      if let source { parts.append(source.title) }
      parts.append(outcome.title)
      if let status { parts.append("HTTP \(status)") }
      if let durationMS { parts.append("\(durationMS) ms") }
      if let attempt { parts.append("第\(attempt)次") }
      if let requestBytes { parts.append("请求 \(requestBytes) B") }
      if let responseBytes { parts.append("响应 \(responseBytes) B") }
      return parts.joined(separator: " · ")
    }

    var searchableText: String {
      var parts = [level.title, level.rawValue, stage.title, stage.rawValue, outcome.title, outcome.rawValue]
      if let source { parts.append(source.title); parts.append(source.rawValue) }
      if let status { parts.append("HTTP \(status)"); parts.append(String(status)) }
      if let durationMS { parts.append("\(durationMS) ms"); parts.append(String(durationMS)) }
      if let attempt { parts.append("第\(attempt)次"); parts.append(String(attempt)) }
      if let requestBytes { parts.append("请求 \(requestBytes) B"); parts.append(String(requestBytes)) }
      if let responseBytes { parts.append("响应 \(responseBytes) B"); parts.append(String(responseBytes)) }
      return parts.joined(separator: " ")
    }

    var copyText: String {
      "\(time.formatted(.dateTime.year().month().day().hour().minute().second())) · \(message)"
    }
  }

  enum Level: String, Codable, CaseIterable {
    case info
    case warning
    case error

    var title: String {
      switch self {
      case .info: return "信息"
      case .warning: return "警告"
      case .error: return "错误"
      }
    }
  }

  private struct CoreEvent: Decodable {
    let time: Int64
    let stage: Stage
    let source: Source?
    let outcome: Outcome
    let status: Int?
    let durationMS: Int64?
    let attempt: Int?
    let requestBytes: Int64?
    let responseBytes: Int64?

    enum CodingKeys: String, CodingKey {
      case time, stage, source, outcome, status
      case durationMS = "duration_ms"
      case attempt, requestBytes = "request_bytes", responseBytes = "response_bytes"
    }
  }

  static let shared: NativeRuntimeLog = NativeRuntimeLog()
  private let capacity: Int
  private var slots: [Event?]
  private var next = 0
  private var count = 0
  private var overwrittenCount = 0
  private(set) var isEnabled = false
  @Published private(set) var revision: UInt64 = 0

  init(capacity: Int = 300) {
    self.capacity = max(1, capacity)
    slots = Array(repeating: nil, count: max(1, capacity))
  }

  var events: [Event] {
    (0..<count).compactMap { slots[(next - count + $0 + capacity) % capacity] }
  }

  var retainedCount: Int { count }
  var overwrittenEventCount: Int { overwrittenCount }
  var maximumCount: Int { capacity }

  func setEnabled(_ value: Bool) {
    guard isEnabled != value else { return }
    isEnabled = value
    clear()
    MagpieSetDiagnosticsEnabled(value ? 1 : 0)
  }

  func record(stage: Stage, outcome: Outcome, status: Int? = nil, durationMS: Int64? = nil, attempt: Int? = nil, requestBytes: Int64? = nil, responseBytes: Int64? = nil) {
    guard isEnabled else { return }
    append(Event(id: UUID(), time: Date(), level: outcome.level, stage: stage, source: nil, outcome: outcome, status: status, durationMS: durationMS, attempt: attempt, requestBytes: requestBytes, responseBytes: responseBytes))
    revision &+= 1
  }

  func drainCoreEvents() {
    guard isEnabled, let pointer = MagpieDrainDiagnostics() else { return }
    defer { MagpieFree(pointer) }
    ingestCoreEvents(Data(String(cString: pointer).utf8))
  }

  func ingestCoreEvents(_ data: Data) {
    guard isEnabled, let decoded = try? JSONDecoder().decode([CoreEvent].self, from: data) else { return }
    for event in decoded {
      append(Event(id: UUID(), time: Date(timeIntervalSince1970: Double(event.time) / 1000), level: event.outcome.level, stage: event.stage, source: event.source, outcome: event.outcome, status: event.status, durationMS: event.durationMS, attempt: event.attempt, requestBytes: event.requestBytes, responseBytes: event.responseBytes))
    }
    if !decoded.isEmpty { revision &+= 1 }
  }

  func filteredEvents(_ source: [Event], query: String, level: Level? = nil, stage: Stage? = nil) -> [Event] {
    let terms = query.split(whereSeparator: \.isWhitespace).map(String.init)
    return source.filter { event in
      (level == nil || event.level == level) &&
        (stage == nil || event.stage == stage) &&
        terms.allSatisfy { event.searchableText.localizedCaseInsensitiveContains($0) }
    }
  }

  func clear() {
    slots = Array(repeating: nil, count: capacity)
    next = 0
    count = 0
    overwrittenCount = 0
    revision &+= 1
    if isEnabled { MagpieClearDiagnostics() }
  }

  func export() -> String {
    export(events: events)
  }

  func export(events selectedEvents: [Event]) -> String {
    let formatter: ISO8601DateFormatter = ISO8601DateFormatter()
    let rows = selectedEvents.map { event in
      var row: [String: Any] = [
        "time": formatter.string(from: event.time), "level": event.level.rawValue,
        "stage": event.stage.rawValue, "outcome": event.outcome.rawValue,
        "status": event.status as Any? ?? NSNull(), "duration_ms": event.durationMS as Any? ?? NSNull()
      ]
      if let source = event.source { row["source"] = source.rawValue }
      if let attempt = event.attempt { row["attempt"] = attempt }
      if let requestBytes = event.requestBytes { row["request_bytes"] = requestBytes }
      if let responseBytes = event.responseBytes { row["response_bytes"] = responseBytes }
      return row
    }
    guard let data = try? JSONSerialization.data(withJSONObject: rows, options: [.prettyPrinted, .sortedKeys]),
          let text = String(data: data, encoding: .utf8) else { return "[]" }
    return text
  }

  private func append(_ event: Event) {
    if count == capacity { overwrittenCount += 1 }
    slots[next] = event
    next = (next + 1) % capacity
    count = min(capacity, count + 1)
  }
}

@MainActor
final class NativeRuntimeLogPoller {
  private let log: NativeRuntimeLog
  private var timer: Timer?
  private var generation: UInt64 = 0
  private var shouldPoll = false

  init(log: NativeRuntimeLog) {
    self.log = log
  }

  var isPolling: Bool { timer != nil }

  func update(diagnosticsEnabled: Bool, appIsActive: Bool) {
    guard diagnosticsEnabled && appIsActive else {
      stop()
      return
    }
    guard timer == nil else { return }
    generation &+= 1
    let token: UInt64 = generation
    log.drainCoreEvents()
    shouldPoll = true
    let timer: Timer = Timer(timeInterval: 1, repeats: true) { [weak self] _ in
      Task { @MainActor [weak self] in
        guard let self, self.shouldPoll, self.generation == token, self.timer != nil else { return }
        self.log.drainCoreEvents()
      }
    }
    self.timer = timer
    RunLoop.main.add(timer, forMode: .common)
  }

  func stop() {
    generation &+= 1
    shouldPoll = false
    timer?.invalidate()
    timer = nil
  }
}
