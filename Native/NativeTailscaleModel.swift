import Combine
import Foundation

@MainActor
final class NativeTailscaleModel: ObservableObject {
  static let shared: NativeTailscaleModel = NativeTailscaleModel()
  private static let profileKey: String = "magpie.tailscale.profile"
  private static let automaticKey: String = "magpie.tailscale.automatic"
  private static let resumeKey: String = "magpie.tailscale.resume"

  @Published var draft: NativeTailscaleProfile
  @Published private(set) var status: NativeTailStatus = NativeTailStatus()
  @Published private(set) var automatic: Bool
  @Published private(set) var pending: NativeTailOperation?
  @Published private(set) var latencies: [String: String] = [:]
  @Published private(set) var actionError: String?
  @Published private(set) var refreshError: String?
  @Published private(set) var recoveryState: String?
  private(set) var operation: Task<Void, Never>?
  private(set) var testingPeer: String?
  private let defaults: UserDefaults
  private let isUITest: Bool
  private let call: @MainActor (String) async throws -> String
  private var applied: NativeTailscaleProfile
  private var restored: Bool = false
  private var awaitingUserLogin: Bool = false
  private var reading: Task<Void, Never>?
  private var generation: Int = 0

  init(defaults: UserDefaults = .standard,
       isUITest: Bool = ProcessInfo.processInfo.environment["MAGPIE_UI_TEST"] != nil,
       call: @escaping @MainActor (String) async throws -> String = { try await NativeTailBridge.call($0) }) {
    self.defaults = defaults
    self.isUITest = isUITest
    self.call = call
    let stored: Data? = isUITest ? nil : defaults.data(forKey: Self.profileKey)
    let decoded: NativeTailscaleProfile? = stored.flatMap { try? JSONDecoder().decode(NativeTailscaleProfile.self, from: $0) }
    let profile: NativeTailscaleProfile = decoded ?? NativeTailscaleProfile()
    restored = decoded == nil
    applied = profile
    draft = profile
    automatic = !isUITest && defaults.bool(forKey: Self.automaticKey)
  }

  var message: String? {
    if let actionError, let refreshError { return actionError + "\n" + refreshError }
    return actionError ?? refreshError
  }
  var running: Bool { status.state == "Running" }
  var enabled: Bool { recoveryState != nil || (status.state != "Stopped" && status.state != "Off") }
  var canConfigure: Bool { running || recoveryState == "Running" }
  var refreshInterval: UInt64 { canConfigure ? 25 : 2 }
  var loginURL: URL? { recoveryState == nil ? status.loginURL : nil }
  var stateTitle: String {
    if let recoveryState { return recoveryState == "Running" ? "路由配置未完成" : "等待同步" }
    return status.title
  }
  var peers: [NativeTailscalePeer] { status.peers }
  var apiAddress: String? { status.apiAddress }
  var hasChanges: Bool { draft != applied }

  func restore() {
    guard !restored, !isUITest else { return }
    restored = true
    guard automatic, defaults.bool(forKey: Self.resumeKey), !enabled, pending == nil,
          defaults.data(forKey: Self.profileKey) != nil else { return }
    submit(.connect, profile: applied, automaticLogin: true)
  }

  func setAutomatic(_ enabled: Bool) {
    guard !isUITest else { return }
    automatic = enabled
    defaults.set(enabled, forKey: Self.automaticKey)
  }

  func connect(authKey: String = "") {
    guard !isUITest, pending == nil else { return }
    restored = true
    var profile: NativeTailscaleProfile = draft
    profile.hostname = profile.hostname.trimmingCharacters(in: .whitespacesAndNewlines)
    profile.controlURL = profile.controlURL.trimmingCharacters(in: .whitespacesAndNewlines)
    let key: String = authKey.trimmingCharacters(in: .whitespacesAndNewlines)
    guard key.utf8.count <= 4096, key.rangeOfCharacter(from: .whitespacesAndNewlines) == nil else {
      actionError = "授权密钥格式无效，请检查长度和空格。"
      return
    }
    submit(.connect, profile: profile, key: key)
  }

  func disconnect() { submit(.disconnect) }

  var needsLogoutSession: Bool {
    !enabled && !isUITest && defaults.data(forKey: Self.profileKey) != nil
  }

  func logout() {
    var identity: NativeTailscaleProfile = applied
    identity.acceptRoutes = false
    identity.exitNode = ""
    submit(.logout, profile: identity)
  }

  func configure(gatewayReady: Bool = false) {
    guard canConfigure else { return }
    guard status.sharePort == 0 || gatewayReady else {
      actionError = "网关认证尚未就绪，请先关闭 API 分享后再更新路由。"
      return
    }
    submit(.configure, profile: draft, port: status.sharePort)
  }

  func share(port: Int, gatewayReady: Bool) {
    guard running, pending == nil, !isUITest else { return }
    guard port == 0 || gatewayReady else {
      actionError = "请先启动本机服务，并在「本机代理与局域网」中确认网关 API 密钥已就绪。"
      return
    }
    submit(.configure, profile: applied, port: port)
  }

  func ping(_ id: String) {
    guard running, peers.contains(where: { $0.id == id }) else { return }
    submit(.ping, peer: id)
  }

  func dismissError() {
    actionError = nil
    refreshError = nil
  }

  func refresh() async {
    guard !isUITest, pending == nil, !Task.isCancelled else { return }
    if let reading {
      await reading.value
      return
    }
    let ticket: Int = generation
    let request: Task<Void, Never> = Task { @MainActor in
      guard ticket == generation else { return }
      let result: NativeTailResponse? = await send(NativeTailRequest(.status))
      guard ticket == generation else { return }
      consume(result, op: .status)
      reading = nil
    }
    reading = request
    await request.value
  }

  private func submit(_ op: NativeTailOperation, profile: NativeTailscaleProfile? = nil,
                      port: Int = 0, key: String = "", peer: String? = nil, automaticLogin: Bool = false) {
    guard pending == nil, !isUITest else { return }
    if let reason: String = profile?.validationError(port: port) {
      actionError = reason
      return
    }
    if op == .disconnect || op == .logout || (op == .connect && !automaticLogin) {
      awaitingUserLogin = false
      defaults.removeObject(forKey: Self.resumeKey)
    }
    generation += 1
    reading = nil
    dismissError()
    if let peer { latencies.removeValue(forKey: peer) }
    testingPeer = peer
    pending = op
    let request: NativeTailRequest = NativeTailRequest(op, profile: profile, port: port, key: key, peer: peer)
    let temporarySession: Bool = op == .logout && needsLogoutSession
    operation = Task { @MainActor in
      defer {
        testingPeer = nil
        pending = nil
        operation = nil
      }
      if temporarySession {
        let started: NativeTailResponse? = await send(NativeTailRequest(.connect, profile: profile))
        guard let started, started.error?.isEmpty != false else {
          actionError = started?.error ?? "未能启动注销会话，请检查网络后重试。"
          return
        }
      }
      let reply: NativeTailResponse? = await send(request)
      if temporarySession && (reply == nil || reply?.error?.isEmpty == false) {
        let closed: NativeTailResponse? = await send(NativeTailRequest(.disconnect))
        if closed == nil || closed?.error?.isEmpty == false { recoveryState = "Starting" }
      }
      consume(reply, op: op, profile: profile, port: port, automaticLogin: automaticLogin)
    }
  }

  private func send(_ request: NativeTailRequest) async -> NativeTailResponse? {
    do {
      let command: String = String(decoding: try JSONEncoder().encode(request), as: UTF8.self)
      var raw: String = try await call(command)
      if let key: String = request.authKey {
        raw = raw.replacingOccurrences(of: key, with: "•••")
      }
      if raw.contains("tskey-") {
        raw = raw.replacingOccurrences(of: "tskey-[A-Za-z0-9_-]+", with: "•••", options: .regularExpression)
      }
      return try JSONDecoder().decode(NativeTailResponse.self, from: Data(raw.utf8))
    } catch {
      return nil
    }
  }

  private func consume(_ reply: NativeTailResponse?, op: NativeTailOperation, profile: NativeTailscaleProfile? = nil,
                       port: Int = 0, automaticLogin: Bool = false) {
    guard let reply, reply.error?.isEmpty != false else {
      let reason: String = reply?.error ?? "未收到有效回复，请确认本机服务已启动后重试。"
      if (op == .connect || op == .status) && !running,
         let state: String = reply?.state, state == "Running" || state == "Starting" {
        if recoveryState != state { recoveryState = state }
        if op == .connect { awaitingUserLogin = !automaticLogin }
      }
      if op == .status {
        refreshError = "无法更新网络状态。\(reason)"
      } else {
        actionError = "操作未完成。\(reason)"
      }
      return
    }
    if refreshError != nil { refreshError = nil }
    if recoveryState != nil && (reply.state != nil || op != .status) { recoveryState = nil }
    if op == .disconnect || op == .logout {
      if op == .logout {
        setAutomatic(false)
        defaults.removeObject(forKey: Self.profileKey)
        applied = NativeTailscaleProfile()
        draft = applied
      }
      status = NativeTailStatus(state: "Stopped", version: reply.version ?? status.version)
      latencies = [:]
      return
    }
    if op == .ping, let id: String = testingPeer {
      if let ping: String = reply.ping, !ping.isEmpty {
        latencies[id] = ping
      } else {
        actionError = "设备未返回延迟，请确认设备在线并检查访问规则。"
      }
      return
    }
    if op == .connect { awaitingUserLogin = !automaticLogin }
    var next: NativeTailStatus = op == .connect ? NativeTailStatus(state: "Starting") : status
    if let state: String = reply.state, !state.isEmpty { next.state = state }
    next.version = reply.version ?? next.version
    next.health = reply.health ?? next.health
    if next.state == "Starting" || next.state == "NeedsLogin" {
      if let raw: String = reply.authURL, !raw.isEmpty {
        next.loginURL = NativeTailscaleProfile.httpsURL(raw)
        if next.loginURL == nil { actionError = "登录链接无效。请检查控制服务器，仅可打开安全的 HTTPS 登录页。" }
      }
    } else {
      next.loginURL = nil
    }
    if next.state == "Running" {
      next.updateDevices(reply)
      if let share: Int = reply.sharePort, share == 0 || (1024...65535).contains(share) {
        next.sharePort = share
      } else if op == .configure && port == 0 {
        next.sharePort = 0
      }
      if op == .configure && port != next.sharePort {
        actionError = "网关未确认分享端口，请刷新状态并检查网关设置。"
      }
      if !latencies.isEmpty {
        let ids: Set<String> = Set(next.peers.filter { $0.online != false }.map(\.id))
        latencies = latencies.filter { ids.contains($0.key) }
      }
    } else {
      next.peers = []
      next.ips = []
      next.sharePort = 0
      next.tailnet = ""
      if !latencies.isEmpty { latencies = [:] }
    }
    if let profile {
      var effective: NativeTailscaleProfile = profile
      if next.state == "Running" {
        effective.acceptRoutes = reply.acceptRoutes ?? profile.acceptRoutes
        effective.exitNode = reply.exitNode ?? profile.exitNode
      }
      if op == .connect || draft == applied || draft == profile { draft = effective }
      applied = effective
      defaults.set(try? JSONEncoder().encode(effective), forKey: Self.profileKey)
    } else if next.state == "Running" {
      let unchanged: Bool = draft == applied
      var updated: NativeTailscaleProfile = applied
      if let name: String = reply.hostname, !name.isEmpty { updated.hostname = name }
      updated.controlURL = reply.controlURL ?? applied.controlURL
      updated.acceptRoutes = reply.acceptRoutes ?? applied.acceptRoutes
      updated.exitNode = reply.exitNode ?? applied.exitNode
      if updated != applied && updated.validationError(port: 0) == nil {
        applied = updated
        if unchanged { draft = updated }
      }
    }
    if next.state == "Running" && awaitingUserLogin {
      awaitingUserLogin = false
      defaults.set(true, forKey: Self.resumeKey)
    }
    if ["Stopped", "Off"].contains(next.state) {
      awaitingUserLogin = false
    }
    if next != status { status = next }
  }
}
