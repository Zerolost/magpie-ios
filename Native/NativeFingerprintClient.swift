import Foundation

enum FingerprintFormat: String, Codable, CaseIterable, Sendable {
  case chat = "chat_completions"
  case responses
  case messages

  var title: String {
    switch self {
    case .chat: return "Chat Completions"
    case .messages: return "Messages"
    case .responses: return "Responses"
    }
  }
}

struct FingerprintModel: Identifiable, Decodable, Hashable, Sendable {
  let id: String
  let native_endpoints: [String]?

  var format: FingerprintFormat {
    for path: String in native_endpoints ?? [] {
      switch path {
      case "/v1/responses": return .responses
      case "/v1/messages": return .messages
      case "/v1/chat/completions": return .chat
      default: continue
      }
    }
    return .chat
  }
}

struct FingerprintBank: Codable, Sendable {
  let builtAt: String
  let models: Int
  let bytes: Int64
  let source: String
}

struct FingerprintResult: Codable, Sendable {
  struct Candidate: Codable, Identifiable, Sendable {
    let model: String
    let display_name: String
    let family_name: String
    let probability: Double?
    var score: Double?
    var id: String { model }
  }

  struct Sequence: Codable, Sendable {
    let autocorrelation: Double
    let small_step_share: Double
    let model_like: Bool
  }

  struct Sample: Codable, Sendable {
    var state: String
    var numbers: Int
    let expected: Int
    var latency: Int?
    var minimum: Int?
    var elapsed: Int?
    var provider: String?
    var route: String?
    var reported: String?
    var failure: String?
    var httpStatus: Int?
    var outliers: Int?

    var settled: Bool { !["queued", "waiting", "streaming"].contains(state) }
    var status: String {
      switch failure ?? state {
      case "queued": return "排队中"
      case "waiting": return "等待响应"
      case "streaming": return "接收中"
      case "complete": return "完成"
      case "truncated": return "已截断"
      case "cancelled": return "已取消"
      case "interrupted": return "已中断"
      case "route": return "实际路由已变化"
      case "short": return "数字不足"
      case "refused": return "拒绝回答"
      case "timeout": return "超时"
      case "limit": return "响应过长"
      case "invalid", "incomplete": return "响应不完整"
      case "network": return "连接失败"
      case "http": return "HTTP \(httpStatus ?? 0)"
      default: return "请求失败"
      }
    }
  }

  let decision: String
  let used: Int
  let candidates: [Candidate]
  var samples: [Sample]
  var sequence: Sequence?
  var method: String?
  var probabilityStatus: String?

  var label: String {
    switch decision {
    case "scored": return "已评分"
    case "partial": return "部分样本"
    case "not_model": return "序列不符合检测假设"
    case "route_changed": return "实际路由已变化"
    case "cancelled": return "已取消"
    case "interrupted": return "已中断"
    case "timeout": return "批次超时"
    case "analysis_error": return "评分失败"
    default: return "不可评分"
    }
  }

  var summary: String {
    switch decision {
    case "scored", "partial": return candidates.first?.display_name ?? "无匹配结果"
    case "not_model": return "回复缺少可识别的模型特征"
    case "unscorable": return "有效样本不足"
    default: return label
    }
  }
}

struct FingerprintChallenge: Codable, Sendable {
  let expected_count: Int
  let prompt: String
}

struct FingerprintEvent: Decodable, Sendable {
  let challenges: [FingerprintChallenge]?
  let target: Int?
  let detail: FingerprintResult.Sample?
  let replies: [String]?
  let done: Bool?
  let models: [FingerprintModel]?
  let bank: FingerprintBank?
  let missing: Bool?
  let result: FingerprintResult?
  let sample: Int?
  let state: String?
  let error: String?
}

struct FingerprintCommand: Encodable, Sendable {
  let action: String
  struct Target: Encodable, Sendable {
    let model: String
    let format: FingerprintFormat
  }
  var targets: [Target] = []
  var count: Int = 3
  var stream: Bool = true
  var strict: Bool = false
  var effort: String = "default"
  var serviceTier: String = "default"
  var targetParallel: Int = 2
  var sampleParallel: Int = 3
  var deadlineSeconds: Int = 300
  var account: String = ""
  var headers: [String: String] = [:]
}

struct FingerprintSettings: Codable, Sendable {
  let stream: Bool
  let strict: Bool
  let effort: String
  let serviceTier: String
  let targetParallel: Int
  let sampleParallel: Int
  let deadlineSeconds: Int
  let pinned: Bool
  let headerNames: [String]

  init(_ command: FingerprintCommand) {
    stream = command.stream
    strict = command.strict
    effort = command.effort
    serviceTier = command.serviceTier
    targetParallel = command.targetParallel
    sampleParallel = command.sampleParallel
    deadlineSeconds = command.deadlineSeconds
    pinned = !command.account.isEmpty
    headerNames = command.headers.keys.sorted()
  }
}

struct FingerprintIssue: LocalizedError {
  let code: String
  var errorDescription: String? {
    switch code {
    case "busy": return "另一项检测或下载正在进行，请稍后再试。"
    case "data": return "指纹库缺失或校验失败，请重新下载。"
    case "download": return "未能获取通过校验的参考库。请检查网络，已有数据会保留。"
    case "gateway": return "无法读取本机网关，请检查服务状态。"
    case "model": return "所选模型已不可用，请刷新模型列表。"
    case "login": return "本机认证已失效，请重新打开检测页。"
    case "offline": return "请先在「服务与后台」启动本地服务。"
    default: return "没有收到完整检测结果，请检查连接后重试。"
    }
  }
}

enum NativeFingerprintClient {
  static func perform(_ command: FingerprintCommand, local: URL?, progress: @escaping @MainActor @Sendable (FingerprintEvent) -> Void) async throws -> FingerprintEvent {
    let client: NativeRequestClient = try NativeRequestClient.client(for: .local(local))
    let config: URLSessionConfiguration = .ephemeral
    config.httpCookieStorage = nil
    config.urlCredentialStorage = nil
    config.urlCache = nil
    config.requestCachePolicy = .reloadIgnoringLocalCacheData
    let duration: TimeInterval = TimeInterval(command.deadlineSeconds)
    config.timeoutIntervalForRequest = max(370, duration + 65)
    config.timeoutIntervalForResource = max(390, duration + 90)
    let session: URLSession = URLSession(configuration: config, delegate: NativeLocalWeb(), delegateQueue: nil)
    defer { session.invalidateAndCancel() }
    return try await withTaskCancellationHandler {
      try Task.checkCancellation()
      let (_, response) = try await session.data(for: client.signIn())
      guard let login: HTTPURLResponse = response as? HTTPURLResponse else { throw FingerprintIssue(code: "login") }
      let cookie: String = try client.cookie(from: login)
      let endpoint: URL = client.base.appendingPathComponent("api/device/fingerprint")
      var request: URLRequest = URLRequest(url: endpoint)
      request.httpMethod = "POST"
      request.httpShouldHandleCookies = false
      request.setValue(cookie, forHTTPHeaderField: "Cookie")
      request.setValue("fingerprint", forHTTPHeaderField: "X-Magpie-Device")
      request.setValue("application/json", forHTTPHeaderField: "Content-Type")
      request.httpBody = try JSONEncoder().encode(command)
      let (stream, reply) = try await session.bytes(for: request)
      defer { stream.task.cancel() }
      guard let http: HTTPURLResponse = reply as? HTTPURLResponse, http.url == endpoint else { throw NativeRequestError.invalid }
      guard http.statusCode == 200 else { throw NativeRequestError.status(http.statusCode) }
      guard http.mimeType == "application/x-ndjson" else { throw NativeRequestError.invalid }
      var buffer: Data = Data()
      var total: Int = 0
      for try await byte: UInt8 in stream {
        total += 1
        if total > 8 * 1024 * 1024 { throw NativeRequestError.limit }
        if total.isMultiple(of: 4096) { try Task.checkCancellation() }
        guard byte == 10 else { buffer.append(byte); continue }
        try Task.checkCancellation()
        let event: FingerprintEvent = try JSONDecoder().decode(FingerprintEvent.self, from: buffer)
        buffer.removeAll(keepingCapacity: true)
        if let error: String = event.error { throw FingerprintIssue(code: error) }
        if command.action != "detect" || event.done == true { return event }
        await progress(event)
      }
      throw FingerprintIssue(code: "incomplete")
    } onCancel: {
      session.invalidateAndCancel()
    }
  }
}
