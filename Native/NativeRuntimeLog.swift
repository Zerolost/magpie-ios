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
      case .pluginLoader: return "插件加载器"
      case .gatewayNotAPIReply: return "网关判定"
      }
    }
  }

  enum Method: String, Codable {
    case vPost = "POST"
    case vGet = "GET"
    case vPut = "PUT"
    case vPatch = "PATCH"
    case vDelete = "DELETE"
    case vHead = "HEAD"
    case vOptions = "OPTIONS"
    case vOther = "OTHER"

    var title: String {
      switch self {
      case .vPost: return "POST"
      case .vGet: return "GET"
      case .vPut: return "PUT"
      case .vPatch: return "PATCH"
      case .vDelete: return "DELETE"
      case .vHead: return "HEAD"
      case .vOptions: return "OPTIONS"
      case .vOther: return "OTHER"
      }
    }
  }

  enum Endpoint: String, Codable {
    case vChatCompletions = "chat_completions"
    case vResponses = "responses"
    case vMessages = "messages"
    case vModels = "models"
    case vOther = "other"

    var title: String {
      switch self {
      case .vChatCompletions: return "Chat Completions"
      case .vResponses: return "Responses"
      case .vMessages: return "Messages"
      case .vModels: return "模型列表"
      case .vOther: return "其他接口"
      }
    }
  }

  enum FailurePoint: String, Codable {
    case vLoaderInit = "loader_init"
    case vLoaderCall = "loader_call"
    case vLoaderResponse = "loader_response"
    case vRequestBuild = "request_build"
    case vTransport = "transport"
    case vResponseRead = "response_read"
    case vDecode = "decode"
    case vTimeout = "timeout"
    case vCancelled = "cancelled"
    case vLimit = "limit"
    case vAuth = "auth"
    case vUrl = "url"
    case vProxy = "proxy"
    case vProvider = "provider"
    case vDns = "dns"
    case vTls = "tls"
    case vConnect = "connect"
    case vRequestWrite = "request_write"
    case vResponseHeaders = "response_headers"
    case vResponseDecode = "response_decode"
    case vBridge = "bridge"
    case vLoaderMissing = "loader_missing"
    case vLoaderException = "loader_exception"
    case vInvalidResponse = "invalid_response"
    case vEmptyResponse = "empty_response"
    case vOther = "other"

    var title: String {
      switch self {
      case .vLoaderInit: return "初始化插件"
      case .vLoaderCall: return "执行插件请求"
      case .vLoaderResponse: return "读取插件返回值"
      case .vRequestBuild: return "构造请求"
      case .vTransport: return "上游传输"
      case .vResponseRead: return "读取响应正文"
      case .vDecode: return "解析响应"
      case .vTimeout: return "等待超时"
      case .vCancelled: return "请求取消"
      case .vLimit: return "超过大小限制"
      case .vAuth: return "账户校验"
      case .vUrl: return "请求地址校验"
      case .vProxy: return "代理选择"
      case .vProvider: return "查找服务商"
      case .vDns: return "域名解析"
      case .vTls: return "TLS 握手"
      case .vConnect: return "建立连接"
      case .vRequestWrite: return "写入请求正文"
      case .vResponseHeaders: return "接收响应头"
      case .vResponseDecode: return "解码响应"
      case .vBridge: return "插件桥接"
      case .vLoaderMissing: return "插件缺少请求实现"
      case .vLoaderException: return "插件执行异常"
      case .vInvalidResponse: return "响应结构无效"
      case .vEmptyResponse: return "响应正文为空"
      case .vOther: return "未分类"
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
    case loaderFailure = "loader_failure"
    case requestFailure = "request_failure"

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
      case .loaderFailure: return "插件请求失败"
      case .requestFailure: return "请求准备失败"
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
      case .loaderFailure, .requestFailure, .failed, .httpStatus, .emptyResponse, .timeout, .dnsFailure, .tlsFailure, .networkFailure,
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
    let traceID: UInt64?
    let method: Method?
    let endpoint: Endpoint?
    let failurePoint: FailurePoint?
    let durationUS: Int64?
    let sentBytes: Int64?

    var durationText: String? {
      if let durationUS, durationUS < 1000 { return "\(durationUS) µs" }
      if let durationUS { return String(format: "%.3f ms", Double(durationUS) / 1000) }
      if let durationMS { return "\(durationMS) ms" }
      return nil
    }

    var requestLabel: String {
      guard traceID != nil || method != nil || endpoint != nil else { return "" }
      return [traceID.map { "#\($0)" }, method?.title, endpoint?.title].compactMap { $0 }.joined(separator: " · ")
    }

    var message: String {
      var parts = [stage.title]
      if let source { parts.append(source.title) }
      let label: String = requestLabel
      if !label.isEmpty { parts.append(label) }
      parts.append(outcome.title)
      if let failurePoint { parts.append(failurePoint.title) }
      if let sentBytes { parts.append("传输读取 \(sentBytes) B") }
      if let status { parts.append("HTTP \(status)") }
      if let durationText { parts.append(durationText) }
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
      parts.append(requestLabel)
      if let endpoint { parts.append(endpoint.rawValue) }
      if let failurePoint { parts.append(failurePoint.title); parts.append(failurePoint.rawValue) }
      if let sentBytes { parts.append(String(sentBytes)) }
      if let durationText { parts.append(durationText) }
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
    let traceID: UInt64?
    let method: Method?
    let endpoint: Endpoint?
    let failurePoint: FailurePoint?
    let durationUS: Int64?
    let sentBytes: Int64?

    enum CodingKeys: String, CodingKey {
      case time, stage, source, outcome, status
      case traceID = "trace_id"
      case method
      case endpoint
      case failurePoint = "failure_point"
      case durationUS = "duration_us"
      case sentBytes = "sent_bytes"
      case durationMS = "duration_ms"
      case attempt, requestBytes = "request_bytes", responseBytes = "response_bytes"
    }
  }

  static let shared: NativeRuntimeLog = NativeRuntimeLog()
  private let capacity: Int
  private var cachedEvents: [Event]?
  private var slots: [Event?]
  private var next = 0
  private var count = 0
  private var overwrittenCount = 0
  private(set) var isEnabled = false
  @Published private(set) var revision: UInt64 = 0

  init(capacity: Int = 3000) {
    self.capacity = max(1, capacity)
    slots = Array(repeating: nil, count: max(1, capacity))
  }

  var events: [Event] {
    if let cachedEvents { return cachedEvents }
    var snapshot: [Event] = []
    snapshot.reserveCapacity(count)
    if count == capacity {
      for case let event? in slots[next...] { snapshot.append(event) }
    }
    for case let event? in slots[..<next] { snapshot.append(event) }
    cachedEvents = snapshot
    return snapshot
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
    append(Event(id: UUID(), time: Date(), level: outcome.level, stage: stage, source: nil, outcome: outcome, status: status, durationMS: durationMS, attempt: attempt, requestBytes: requestBytes, responseBytes: responseBytes, traceID: nil, method: nil, endpoint: nil, failurePoint: nil, durationUS: nil, sentBytes: nil))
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
      append(Event(id: UUID(), time: Date(timeIntervalSince1970: Double(event.time) / 1000), level: event.outcome.level, stage: event.stage, source: event.source, outcome: event.outcome, status: event.status, durationMS: event.durationMS, attempt: event.attempt, requestBytes: event.requestBytes, responseBytes: event.responseBytes, traceID: event.traceID, method: event.method, endpoint: event.endpoint, failurePoint: event.failurePoint, durationUS: event.durationUS, sentBytes: event.sentBytes))
    }
    if !decoded.isEmpty { revision &+= 1 }
  }

  func filteredEvents(_ source: [Event], query: String, level: Level? = nil, stage: Stage? = nil) -> [Event] {
    var traceID: UInt64?
    var terms: [String] = []
    for term in query.split(whereSeparator: \.isWhitespace) {
      if term.hasPrefix("#") {
        guard let id = UInt64(term.dropFirst()), term == "#\(id)",
              traceID == nil || traceID == id else { return [] }
        traceID = id
      } else {
        terms.append(String(term))
      }
    }
    if terms.isEmpty && traceID == nil && level == nil && stage == nil { return source }
    return source.filter { event in
      if let level, event.level != level { return false }
      if let stage, event.stage != stage { return false }
      if let traceID, event.traceID != traceID { return false }
      if terms.isEmpty { return true }
      let text: String = event.searchableText
      return terms.allSatisfy { text.localizedCaseInsensitiveContains($0) }
    }
  }

  func clear() {
    cachedEvents = nil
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
    formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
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
      if let value = event.traceID { row["trace_id"] = value }
      if let value = event.method { row["method"] = value.rawValue }
      if let value = event.endpoint { row["endpoint"] = value.rawValue }
      if let value = event.failurePoint { row["failure_point"] = value.rawValue }
      if let value = event.durationUS { row["duration_us"] = value }
      if let value = event.sentBytes { row["sent_bytes"] = value }
      return row
    }
    guard let data = try? JSONSerialization.data(withJSONObject: rows, options: [.prettyPrinted, .sortedKeys]),
          let text = String(data: data, encoding: .utf8) else { return "[]" }
    return text
  }

  private func append(_ event: Event) {
    cachedEvents = nil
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
