import Foundation

struct NativeRequestEntry: Identifiable, Equatable, Codable, Sendable {
  enum State: String, Codable, Sendable {
    case routing = "路由中"
    case masking = "脱敏中"
    case waiting = "等待上游响应"
    case streaming = "接收响应中"
    case canceled = "已取消"
    case failed = "失败"
    case complete = "已完成"

    var finished: Bool { self == .complete || self == .failed || self == .canceled }
  }

  enum Failure: String, Codable, Sendable {
    case authentication = "认证失败"
    case denied = "权限不足"
    case timeout = "请求超时"
    case limit = "触发限流或配额不足"
    case missing = "资源不存在"
    case invalid = "请求参数不符"
    case unavailable = "上游服务异常"
    case rejected = "网关拒绝请求"
    case network = "网络连接失败"
    case unknown = "未提供可安全展示的原因"

    static func classify(_ status: Int?, _ kind: String?) -> Self {
      switch kind {
      case "rate_limit_error", "usage_limit_reached", "insufficient_quota", "quota", "rate": return .limit
      case "timeout", "request_timeout": return .timeout
      case "authentication_error", "invalid_api_key", "auth": return .authentication
      case "network", "connection_error": return .network
      default: break
      }
      switch status ?? 0 {
      case 400, 413, 422: return .invalid
      case 401: return .authentication
      case 403: return .denied
      case 404: return .missing
      case 408, 504: return .timeout
      case 429: return .limit
      case 500...599: return .unavailable
      default: return .unknown
      }
    }
  }

  struct Attempt: Codable, Equatable, Sendable {
    let model: String
    let switched: Bool
    let done: Bool
    let status: Int?
    let failure: Failure?
    let ms: Int?
    let firstText: Int?
  }

  let id: String
  let instance: String
  let time: Date
  let model: String
  let state: State
  let status: Int?
  let failure: Failure?
  let ms: Int?
  let queued: Int?
  let sent: Int?
  let ttft: Int?
  let firstText: Int?
  let retries: Int
  let fallbacks: Int
  let attempts: [Attempt]
  let input: Int
  let output: Int
  let summary: Bool
  let costUSD: Double?

  var failed: Bool { state == .failed }

  var symbol: String {
    switch state {
    case .failed: return "exclamationmark.circle"
    case .complete: return "checkmark.circle"
    case .canceled: return "xmark.circle"
    default: return "clock"
    }
  }

  var title: String {
    var parts = [state.finished ? state.rawValue : "采集时" + state.rawValue]
    if let status { parts.append("HTTP \(status)") }
    if let ms { parts.append("\(ms) ms") }
    if summary { parts.append("仅有摘要") }
    return parts.joined(separator: " · ")
  }

  static func safeModel(_ raw: String?, excluding key: String) -> String {
    guard let raw, !raw.isEmpty, raw.utf8.count <= 96,
          key.isEmpty || !raw.localizedCaseInsensitiveContains(key),
          raw.range(of: "^[a-zA-Z0-9][a-zA-Z0-9_./:+-]{0,95}\\z", options: .regularExpression) != nil,
          raw.range(of: "(?i)(sk[-_]|api[-_]?key|secret|cookie|bearer|password|auth[-_]|token|eyJ|[a-z0-9]{24}|//|\\.\\.)", options: .regularExpression) == nil,
          let label = raw.split(separator: "/").last, label.utf8.count <= 64 else { return "未公开模型" }
    let value = String(label)
    guard value.range(of: "(?i)^(private|credential|session|key|auth|access[-_]?key|gh[pousr]_|github_pat_|akia|aiza)", options: .regularExpression) == nil else { return "未公开模型" }
    return value
  }
}
