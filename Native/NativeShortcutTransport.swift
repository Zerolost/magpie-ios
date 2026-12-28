import Foundation

struct NativeShortcutTransport {
  let client: NativeRequestClient
  let session: URLSession

  init(client: NativeRequestClient) {
    self.client = client
    let config = URLSessionConfiguration.ephemeral
    config.httpCookieStorage = nil
    config.urlCredentialStorage = nil
    config.urlCache = nil
    config.requestCachePolicy = .reloadIgnoringLocalCacheData
    config.timeoutIntervalForRequest = 6
    config.timeoutIntervalForResource = 10
    config.waitsForConnectivity = false
    session = URLSession(configuration: config, delegate: NativeLocalWeb(), delegateQueue: nil)
  }

  func signIn() async throws -> String {
    try Task.checkCancellation()
    let (stream, response) = try await session.bytes(for: client.signIn())
    stream.task.cancel()
    guard let http = response as? HTTPURLResponse else { throw NativeRequestError.invalid }
    return try client.cookie(from: http)
  }

  func request(cookie: String, preset: NativeShortcutPreset?) throws -> URLRequest {
    let url = client.base.appendingPathComponent("api/groups")
    var request = URLRequest(url: url)
    request.httpShouldHandleCookies = false
    request.setValue(cookie, forHTTPHeaderField: "Cookie")
    request.setValue("application/json", forHTTPHeaderField: "Accept")
    if let preset {
      request.httpMethod = "POST"
      request.setValue("application/json", forHTTPHeaderField: "Content-Type")
      switch preset.action {
      case .pick(let member):
        request.url = url.appendingPathComponent("pick")
        request.httpBody = try JSONSerialization.data(withJSONObject: ["id": preset.group, "pick": member])
      case .power(let on):
        request.url = url.appendingPathComponent("switch")
        request.httpBody = try JSONSerialization.data(withJSONObject: ["id": preset.group, "on": on] as [String: Any])
      }
    }
    return request
  }

  static func check(_ response: HTTPURLResponse, request: URLRequest) throws {
    guard response.url == request.url else { throw NativeRequestError.invalid }
    guard response.statusCode == 200 else { throw NativeRequestError.status(response.statusCode) }
    guard response.mimeType?.lowercased() == "application/json" else { throw NativeRequestError.invalid }
  }

  func groups(cookie: String, applying preset: NativeShortcutPreset? = nil) async throws -> [NativeShortcutGroup] {
    let request = try request(cookie: cookie, preset: preset)
    try Task.checkCancellation()
    do {
      let (bytes, response) = try await session.bytes(for: request)
      defer { bytes.task.cancel() }
      guard let http = response as? HTTPURLResponse else { throw NativeRequestError.invalid }
      try Self.check(http, request: request)
      let limit = 3 * 1024 * 1024
      guard http.expectedContentLength <= limit else { throw NativeRequestError.limit }
      var data = Data()
      for try await byte in bytes {
        guard data.count < limit else { throw NativeRequestError.limit }
        data.append(byte)
      }
      let rows = try NativeShortcutGroup.decode(data, excluding: client.key)
      try preset?.validate(rows, excluding: client.key, applied: true)
      return rows
    } catch {
      guard preset != nil else { throw error }
      if case NativeRequestError.status(let status) = error, (300...499).contains(status) {
        if status == 400 { throw NativeShortcutFailure("实例拒绝更改，请检查组依赖、路由方式和成员。") }
        if status == 401 || status == 403 { throw NativeShortcutFailure("Web 管理认证失败或没有写入权限。") }
        throw NativeShortcutFailure(NativeRequestError.describe(error))
      }
      throw NativeShortcutFailure.unknown
    }
  }
}
