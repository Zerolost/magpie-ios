import Foundation

enum NativeRequestError: Error, Sendable {
  case offline, key, invalid, limit, unread, network, timeout
  case status(Int)

  var message: String {
    switch self {
    case .offline: return "本机服务尚未启动。"
    case .key: return "无法读取 Web 管理密钥，请解锁设备或重新保存连接。"
    case .invalid: return "实例地址或响应格式不受支持。"
    case .limit: return "响应超过安全上限。"
    case .unread: return "实例未能完整读取用量。"
    case .network: return "网络或证书验证失败，请检查连接。"
    case .timeout: return "读取超时，请稍后重试。"
    case .status(401), .status(403): return "Web 管理认证失败或没有读取权限。"
    case .status(404), .status(405): return "实例不支持此接口，请检查地址或版本。"
    case .status(300...399): return "已阻止重定向，请检查实例地址。"
    case .status(let status): return "服务返回 HTTP \(status)。"
    }
  }

  static func describe(_ error: Error) -> String {
    if let issue = error as? Self { return issue.message }
    if let url = error as? URLError { return url.code == .timedOut ? Self.timeout.message : Self.network.message }
    return Self.invalid.message
  }
}

struct NativeRequestClient {
  struct Report: Sendable {
    var rows: [NativeRequestEntry] = []
    var issue: String?
  }

  let base: URL
  let key: String

  init(base: URL, key: String) throws {
    guard NativeEndpointPolicy.isValidWebKey(key), key.utf8.count <= 4092,
          !key.contains(where: { $0.isWhitespace }) else { throw NativeRequestError.key }
    self.base = try NativeEndpointPolicy.validatedBaseURL(base.absoluteString)
    self.key = key
  }

  private static func client(for target: NativeRequestTarget) throws -> Self {
    switch target {
    case .local(let url):
      guard let url, NativeLocalWeb.matches(base: url, target: url),
            var components = URLComponents(url: url, resolvingAgainstBaseURL: false),
            let key = components.queryItems?.first(where: { $0.name == "k" })?.value else { throw NativeRequestError.offline }
      components.query = nil
      components.fragment = nil
      guard let base = components.url else { throw NativeRequestError.invalid }
      return try Self(base: base, key: key)
    case .remote(let connection):
      guard let key = NativeCredentialVault().read(for: connection.id, kind: .webUI) else { throw NativeRequestError.key }
      return try Self(base: NativeEndpointPolicy.validatedBaseURL(connection.endpoint), key: key)
    }
  }

  func signIn() -> URLRequest {
    var request = URLRequest(url: base.appendingPathComponent("_magpie/sign-in"))
    request.httpMethod = "POST"
    request.httpBody = Data("key=\(key)".utf8)
    request.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
    request.httpShouldHandleCookies = false
    return request
  }

  func cookie(from response: HTTPURLResponse) throws -> String {
    guard response.url == signIn().url else { throw NativeRequestError.invalid }
    guard response.statusCode == 303 else { throw NativeRequestError.status(response.statusCode) }
    guard let header = response.value(forHTTPHeaderField: "Set-Cookie"),
          let cookie = HTTPCookie.cookies(withResponseHeaderFields: ["Set-Cookie": header], for: base).first(where: {
            $0.name.range(of: "^magpie_web_[0-9]{1,5}$", options: .regularExpression) != nil && $0.value == key
          }) else { throw NativeRequestError.status(401) }
    return "\(cookie.name)=\(cookie.value)"
  }

  func request(trace: Bool, cookie: String) -> URLRequest {
    let url = trace ? base.appendingPathComponent("api/gateway/trace") :
      base.appendingPathComponent("api/usage/requests").appending(queryItems: [
        URLQueryItem(name: "period", value: "30d"), URLQueryItem(name: "limit", value: "200"),
        URLQueryItem(name: "computer", value: "this"), URLQueryItem(name: "tz", value: TimeZone.current.identifier)
      ])
    var request = URLRequest(url: url)
    request.httpShouldHandleCookies = false
    request.setValue(cookie, forHTTPHeaderField: "Cookie")
    request.setValue("application/json", forHTTPHeaderField: "Accept")
    return request
  }

  private func read(_ request: URLRequest, session: URLSession) async throws -> Data {
    try Task.checkCancellation()
    let (bytes, response) = try await session.bytes(for: request)
    defer { bytes.task.cancel() }
    guard let http = response as? HTTPURLResponse, http.url == request.url else { throw NativeRequestError.invalid }
    guard http.statusCode == 200 else { throw NativeRequestError.status(http.statusCode) }
    guard http.mimeType?.lowercased() == "application/json" else { throw NativeRequestError.invalid }
    let limit = 3 * 1024 * 1024
    guard http.expectedContentLength <= limit else { throw NativeRequestError.limit }
    var data = Data()
    for try await byte in bytes {
      guard data.count < limit else { throw NativeRequestError.limit }
      if data.count.isMultiple(of: 4096) { try Task.checkCancellation() }
      data.append(byte)
    }
    return data
  }

  static func fetch(_ target: NativeRequestTarget) async -> Report {
    var report = Report()
    do {
      try Task.checkCancellation()
      let client = try Self.client(for: target)
      let config = URLSessionConfiguration.ephemeral
      config.httpCookieStorage = nil
      config.urlCredentialStorage = nil
      config.urlCache = nil
      config.requestCachePolicy = .reloadIgnoringLocalCacheData
      config.timeoutIntervalForRequest = 10
      config.timeoutIntervalForResource = 15
      let session = URLSession(configuration: config, delegate: NativeLocalWeb(), delegateQueue: nil)
      defer { session.invalidateAndCancel() }
      return try await withTaskCancellationHandler {
        try await client.collect(instance: target.id, session: session)
      } onCancel: {
        session.invalidateAndCancel()
      }
    } catch {
      report.issue = NativeRequestError.describe(error)
    }
    return report
  }

  private func collect(instance: String, session: URLSession) async throws -> Report {
    try Task.checkCancellation()
    let (stream, response) = try await session.bytes(for: signIn())
    stream.task.cancel()
    guard let http = response as? HTTPURLResponse else { throw NativeRequestError.invalid }
    let cookie = try self.cookie(from: http)
    let decoder = NativeRequestDecoder(instance: instance, webKey: key)
    var issues: [String] = []
    var report = Report()
    for trace in [true, false] {
      try Task.checkCancellation()
      do {
        let data = try await read(request(trace: trace, cookie: cookie), session: session)
        try Task.checkCancellation()
        let rows = try trace ? decoder.trace(data) : decoder.ledger(data)
        report.rows += rows
      } catch {
        let stage = trace ? "请求阶段" : "用量摘要"
        issues.append("\(stage) · \(NativeRequestError.describe(error))")
      }
    }
    if report.rows.contains(where: { $0.time.timeIntervalSinceNow > 60 }) {
      issues.append("实例时间超前，已忽略未来的记录。")
    }
    if !issues.isEmpty { report.issue = issues.joined(separator: "\n") }
    return report
  }
}
