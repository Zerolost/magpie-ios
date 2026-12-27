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

    var title: String {
      switch self {
      case .core: return "核心"
      case .navigation: return "网页导航"
      case .modelDirectory: return "模型目录"
      case .referenceDownload: return "参考库下载"
      case .referenceStorage: return "参考库存储"
      case .pluginStorage: return "插件存储"
      }
    }
  }

  enum Outcome: String, Codable {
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

    var title: String {
      switch self {
      case .started: return "开始"
      case .completed: return "完成"
      case .failed: return "失败"
      case .httpStatus: return "HTTP 状态异常"
      case .emptyResponse: return "HTTP 空响应，拒绝写入"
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
      }
    }
  }

  struct Event: Identifiable, Codable, Equatable {
    let id: UUID
    let time: Date
    let level: Level
    let stage: Stage
    let outcome: Outcome
    let status: Int?
    let durationMS: Int64?

    var message: String {
      var parts = [stage.title, outcome.title]
      if let status { parts.append("HTTP \(status)") }
      if let durationMS { parts.append("\(durationMS) ms") }
      return parts.joined(separator: " · ")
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
    let outcome: Outcome
    let status: Int?
    let durationMS: Int64?

    enum CodingKeys: String, CodingKey {
      case time, stage, outcome, status
      case durationMS = "duration_ms"
    }
  }

  static let shared: NativeRuntimeLog = NativeRuntimeLog()
  private let capacity: Int
  private var slots: [Event?]
  private var next = 0
  private var count = 0
  private var enabled = false
  @Published private(set) var revision: UInt64 = 0

  init(capacity: Int = 300) {
    self.capacity = max(1, capacity)
    slots = Array(repeating: nil, count: max(1, capacity))
  }

  var events: [Event] {
    (0..<count).compactMap { slots[(next - count + $0 + capacity) % capacity] }
  }

  func setEnabled(_ value: Bool) {
    guard enabled != value else { return }
    enabled = value
    clear()
    MagpieSetDiagnosticsEnabled(value ? 1 : 0)
  }

  func record(stage: Stage, outcome: Outcome, status: Int? = nil, durationMS: Int64? = nil) {
    guard enabled else { return }
    let level: Level = outcome == .failed || outcome == .httpStatus || outcome == .emptyResponse || outcome == .emptyRejected || outcome == .timeout || outcome == .dnsFailure || outcome == .tlsFailure || outcome == .networkFailure || outcome == .invalidResponse || outcome == .storageFailure || outcome == .responseFailure || outcome == .writeRejected || outcome == .rejected ? .error : .info
    slots[next] = Event(id: UUID(), time: Date(), level: level, stage: stage, outcome: outcome, status: status, durationMS: durationMS)
    next = (next + 1) % capacity
    count = min(capacity, count + 1)
    revision &+= 1
  }

  func drainCoreEvents() {
    guard enabled, let pointer = MagpieDrainDiagnostics() else { return }
    defer { MagpieFree(pointer) }
    ingestCoreEvents(Data(String(cString: pointer).utf8))
  }

  func ingestCoreEvents(_ data: Data) {
    guard enabled, let decoded = try? JSONDecoder().decode([CoreEvent].self, from: data) else { return }
    for event in decoded {
      let level: Level = event.outcome == .completed ? .info : .error
      slots[next] = Event(id: UUID(), time: Date(timeIntervalSince1970: Double(event.time) / 1000), level: level, stage: event.stage, outcome: event.outcome, status: event.status, durationMS: event.durationMS)
      next = (next + 1) % capacity
      count = min(capacity, count + 1)
    }
    if !decoded.isEmpty { revision &+= 1 }
  }

  func clear() {
    slots = Array(repeating: nil, count: capacity)
    next = 0
    count = 0
    revision &+= 1
    if enabled { MagpieClearDiagnostics() }
  }

  func export() -> String {
    let rows = events.map { event in
      ["time": ISO8601DateFormatter().string(from: event.time), "level": event.level.rawValue,
       "stage": event.stage.rawValue, "outcome": event.outcome.rawValue,
       "status": event.status as Any? ?? NSNull(), "duration_ms": event.durationMS as Any? ?? NSNull()] as [String: Any]
    }
    guard let data = try? JSONSerialization.data(withJSONObject: rows, options: [.prettyPrinted, .sortedKeys]),
          let text = String(data: data, encoding: .utf8) else { return "[]" }
    return text
  }
}
