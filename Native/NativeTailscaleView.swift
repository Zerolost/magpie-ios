import SwiftUI
import UIKit

extension NativeLocalWeb {
  static func isFriendKeysPage(_ url: URL) -> Bool {
    guard let items: [URLQueryItem] = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems else { return false }
    return items.contains(URLQueryItem(name: "friends", value: "1")) && items.contains(URLQueryItem(name: "view", value: "gateway"))
  }

  static func friendKeysURL(base: URL, ready: Bool) -> URL? {
    guard var parts: URLComponents = URLComponents(url: base, resolvingAgainstBaseURL: false) else { return nil }
    parts.fragment = nil
    parts.queryItems = [
      URLQueryItem(name: "view", value: "gateway"),
      URLQueryItem(name: "friends", value: "1"),
      URLQueryItem(name: "locale", value: "zh")
    ]
    guard let page: URL = parts.url, matches(base: base, target: page) else { return nil }
    return ready ? page : authenticatedURL(base: base, target: page)
  }
}

@MainActor
struct NativeTailLifecycle: ViewModifier {
  @ObservedObject private var model: NativeTailscaleModel = .shared
  @Environment(\.scenePhase) private var phase

  func body(content: Content) -> some View {
    let active: Bool = model.enabled && phase == .active
    return content.task(id: active) {
      guard active else { return }
      while !Task.isCancelled && model.enabled {
        if let operation: Task<Void, Never> = model.operation { await operation.value }
        guard !Task.isCancelled, model.enabled else { return }
        await model.refresh()
        guard !Task.isCancelled, model.enabled else { return }
        do { try await Task.sleep(nanoseconds: model.refreshInterval * 1_000_000_000) } catch { return }
      }
    }
  }
}

struct NativeTailscaleView: View {
  @ObservedObject var model: NativeTailscaleModel
  @ObservedObject var host: NativeHostModel
  let onShowHome: () -> Void
  let onShareFile: (URL) -> Void
  @Environment(\.openURL) private var openURL
  @Environment(\.scenePhase) private var phase
  @State private var authKey: String = ""
  @State private var port: String = "3425"
  @State private var shareConfirmation: Bool = false
  @State private var logoutConfirmation: Bool = false
  @State private var loginFailed: Bool = false
  private enum Field: Hashable { case hostname, server, key, port }
  @FocusState private var editing: Field?

  private var busy: Bool { host.isUITest || model.pending != nil }
  private var gatewayReady: Bool {
    host.localState == .running && host.localGatewayInfo.keyReady && !host.isConfiguringLocalGateway && !host.isUITest
  }
  private var sharing: Bool { model.status.sharePort > 0 }
  private var validPort: Int? {
    guard let number: Int = Int(port), (1024...65535).contains(number) else { return nil }
    return number
  }

  var body: some View {
    Form {
      Group {
        connection
        friendKeys
        if let message: String = model.message {
          Section {
            Label(message, systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
            if !model.enabled {
              Button("断开并重置连接状态") { model.disconnect() }.disabled(busy)
            }
            Button("知道了") { model.dismissError() }
          }
        }
        if !model.enabled { credentials }
        network
        routing
        api
        devices
        account
      }
      .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .magpieMotion(value: model.status.state)
    .magpieMotion(value: model.loginURL != nil)
    .magpieMotion(value: sharing)
    .magpieMotion(value: model.hasChanges)
    .scrollDismissesKeyboard(.interactively)
    .toolbar {
      ToolbarItemGroup(placement: .keyboard) {
        Spacer()
        Button("完成") { editing = nil }
      }
    }
    .task {
      if phase == .active && !host.isUITest { await model.refresh() }
    }
    .onAppear {
      if sharing { port = String(model.status.sharePort) }
    }
    .magpieOnChange(of: model.status.sharePort) { _, value in
      if value > 0 {
        port = String(value)
        if !host.isUITest { host.refreshLocalGatewayInfo() }
      }
    }
    .magpieOnChange(of: phase) { _, value in
      if value == .background { authKey = "" }
    }
    .magpieOnChange(of: model.loginURL) { _, _ in loginFailed = false }
    .onDisappear { authKey = "" }
  }

  private var connection: some View {
    Section {
      Toggle("连接 Tailscale", isOn: Binding(get: { model.enabled }, set: { enabled in
        editing = nil
        let key: String = authKey
        authKey = ""
        if enabled { model.connect(authKey: key) } else { model.disconnect() }
      }))
      .disabled(busy)
      .accessibilityIdentifier("magpie.tailscale.enabled")
      Toggle("启动时自动连接", isOn: Binding(get: { model.automatic }, set: { model.setAutomatic($0) }))
        .disabled(busy)
        .accessibilityIdentifier("magpie.tailscale.automatic")
      if let pending: NativeTailOperation = model.pending, pending != .ping {
        ProgressView("正在处理请求")
      } else {
        LabeledContent(model.refreshError == nil ? "网络状态" : "上次网络状态", value: model.stateTitle)
          .accessibilityIdentifier("magpie.tailscale.status")
      }
      if let url: URL = model.loginURL {
        Button {
          guard phase == .active, !busy, model.loginURL == url, url.scheme?.lowercased() == "https" else { return }
          loginFailed = false
          openURL(url) { accepted in
            if model.loginURL == url { loginFailed = !accepted }
          }
        } label: {
          Label("前往网页登录", systemImage: "arrow.up.right.square")
        }
        .accessibilityIdentifier("magpie.tailscale.login")
        .disabled(busy)
        Text("请核对登录域名 \(url.host ?? "")，在浏览器完成授权后返回 Magpie。")
          .font(.footnote).foregroundStyle(.secondary)
        if loginFailed { Text("无法打开登录页，请检查默认浏览器或重新连接。").foregroundStyle(.orange) }
      } else if model.status.state == "NeedsLogin" {
        Text("正在等待登录链接。长时间未出现时，请断开后重新连接。")
          .font(.footnote).foregroundStyle(.secondary)
      } else if model.status.state == "NeedsMachineAuth" {
        Text("请联系 tailnet 管理员在管理后台批准这台设备。")
          .font(.footnote).foregroundStyle(.secondary)
      }
      Button {
        Task { await model.refresh() }
      } label: {
        Label("刷新状态", systemImage: "arrow.clockwise")
      }
      .disabled(busy)
    } header: {
      Text("仅 Magpie 应用内")
    } footer: {
      Text("不接管系统 VPN 或其他 App 的流量。Go 核心支持 iOS 16 及以上，远程 Web 实例的应用内路由需要 iOS 17 及以上。手动登录成功后才能自动连接，手动断开会暂停自动连接。")
    }
  }

  private var friendKeys: some View {
    let available: Bool = !host.isUITest && host.localState == .running && host.localURL != nil
    return Section {
      Button {
        editing = nil
        authKey = ""
        guard available, let base: URL = host.localURL,
              let page: URL = NativeLocalWeb.friendKeysURL(base: base, ready: host.localWebSessionReady) else {
          host.setNotice("本机密钥管理页暂不可用，请确认本机服务已启动后重试。")
          return
        }
        host.hideLocalGatewayAPIKey()
        host.home.begin(page, message: "正在打开本机好友密钥管理页。")
        onShowHome()
      } label: {
        Label("创建与管理好友密钥", systemImage: "person.badge.key.fill")
      }
      .disabled(!available)
      .accessibilityHint("打开本机网关，选择模型、供应商和限额，复制、停用或撤销密钥")
      .accessibilityIdentifier("magpie.tailscale.friendKeys")
    } header: {
      Text("好友网关密钥")
    } footer: {
      if !available {
        Text("请先启动本机服务，再管理好友密钥。")
      } else {
        Text("为每位朋友单独命名，选择模型或供应商并按需设置限额。启用后只复制对方的密钥，请勿发送自己的主密钥。关闭分享不会撤销密钥。")
      }
    }
  }

  private var credentials: some View {
    Section {
      LabeledContent("主机名") {
        TextField("magpie-ios", text: $model.draft.hostname)
          .multilineTextAlignment(.trailing)
          .focused($editing, equals: .hostname)
          .accessibilityLabel("主机名")
          .accessibilityIdentifier("magpie.tailscale.hostname")
      }
      TextField("HTTPS 控制服务器（可选）", text: $model.draft.controlURL)
        .focused($editing, equals: .server)
        .keyboardType(.URL)
        .accessibilityIdentifier("magpie.tailscale.server")
      SecureField("临时授权密钥（可选）", text: $authKey)
        .focused($editing, equals: .key)
        .textContentType(.oneTimeCode)
        .privacySensitive()
        .accessibilityIdentifier("magpie.tailscale.authKey")
    } header: {
      Text("连接设置")
    } footer: {
      Text("控制服务器留空使用 Tailscale 官方服务。仅填写可信服务器地址。打开上方连接开关后，使用网页登录或本次填写的授权密钥。密钥用后清除。")
    }
    .textInputAutocapitalization(.never)
    .autocorrectionDisabled()
    .disabled(busy)
  }

  private var network: some View {
    Section("本机与网络") {
      if model.running {
        LabeledContent("主机名", value: model.status.hostname.isEmpty ? model.draft.hostname : model.status.hostname)
        if !model.status.tailnet.isEmpty { LabeledContent("Tailnet", value: model.status.tailnet) }
        addresses(model.status.ips)
      }
      if !model.status.version.isEmpty { LabeledContent("Tailscale 版本", value: model.status.version) }
      ForEach(model.status.health, id: \.self) { warning in
        Label(warning, systemImage: "exclamationmark.triangle").font(.footnote).foregroundStyle(.orange)
      }
      Text("设备可见性和访问权限由 tailnet 策略决定。iOS 挂起或终止 Magpie 后，私网连接与 API 分享可能中断，收到请求无法唤醒 App。")
        .font(.footnote).foregroundStyle(.secondary)
    }
  }

  private var routing: some View {
    let exits: [NativeTailscalePeer] = model.peers.filter { $0.exit == true }
    let selected: String = model.draft.exitNode
    return Section {
      Toggle("接受子网路由", isOn: $model.draft.acceptRoutes)
        .accessibilityIdentifier("magpie.tailscale.routes")
      Picker("退出节点", selection: $model.draft.exitNode) {
        Text("不使用").tag("")
        if !selected.isEmpty && !exits.contains(where: { $0.id == selected }) {
          Text("上次选择（暂不可用）").tag(selected)
        }
        ForEach(exits) { peer in
          Text(peer.title + (peer.online == false ? "（离线）" : "")).tag(peer.id)
            .disabled(peer.online == false)
        }
      }
      .pickerStyle(.menu)
      .disabled(exits.isEmpty && selected.isEmpty)
      .accessibilityIdentifier("magpie.tailscale.exitNode")
      if model.recoveryState == "Running" {
        Text("若退出节点已不可用，请改选「不使用」后应用设置，恢复连接后再选择其他节点。也可关闭顶部开关断开。")
          .font(.footnote).foregroundStyle(.secondary)
      }
      if model.canConfigure && (model.hasChanges || model.recoveryState == "Running") {
        Button("应用路由设置") { model.configure(gatewayReady: gatewayReady) }
          .accessibilityIdentifier("magpie.tailscale.apply")
      }
    } header: {
      Text("应用内路由")
    } footer: {
      Text("接受子网路由后，Magpie 可按网络策略访问已发布的子网。连接后可选择退出节点，未显式使用其他代理的 Magpie 公网流量将通过该节点。请只选择可信设备。")
    }
    .disabled(busy || (model.enabled && !model.canConfigure))
  }

  private var api: some View {
    Section {
      Toggle("分享本机 API", isOn: Binding(get: { sharing }, set: { enabled in
        editing = nil
        if enabled { shareConfirmation = true } else { model.share(port: 0, gatewayReady: gatewayReady) }
      }))
      .disabled(busy || !model.running || (!sharing && (!gatewayReady || validPort == nil)))
      .accessibilityIdentifier("magpie.tailscale.share")
      HStack {
        Text("分享端口")
        TextField("1024–65535", text: $port)
          .multilineTextAlignment(.trailing)
          .keyboardType(.numberPad)
          .focused($editing, equals: .port)
          .disabled(busy)
          .accessibilityLabel("分享端口")
          .accessibilityIdentifier("magpie.tailscale.port")
      }
      if validPort == nil {
        Text("请填写 1024 至 65535 的整数端口。").font(.footnote).foregroundStyle(.orange)
      } else if sharing && validPort != model.status.sharePort {
        Button("更改分享端口") {
          editing = nil
          shareConfirmation = true
        }
        .disabled(busy || !gatewayReady)
      }
      if !gatewayReady {
        Text("请先启动本机服务，确认网关已设置 API 密钥。无需开启局域网共享。")
          .font(.footnote).foregroundStyle(.secondary)
      } else if let address: String = model.apiAddress {
        copyButton(address)
        if !host.localGatewayInfo.caCertificate.isEmpty {
          DisclosureGroup("网关 CA 证书") {
            Text("在客户端安装前，请先核对 SHA-256 指纹。")
              .font(.footnote).foregroundStyle(.secondary)
            Text(verbatim: host.localGatewayInfo.caFingerprint)
              .font(.caption.monospaced()).textSelection(.enabled)
            Button("导出网关 CA") {
              if let file: URL = host.localGatewayCACertificateFile() { onShareFile(file) }
            }
          }
        }
      } else if sharing {
        Text("尚未获取 Tailscale IPv4 地址，请刷新网络状态。")
          .font(.footnote).foregroundStyle(.secondary)
      }
    } header: {
      Text("通过私网分享")
    } footer: {
      Text("仅分享 Magpie API，不分享管理网页。朋友的设备需有 tailnet 访问权限、信任网关 CA，并使用上方创建的好友密钥。每次重新连接后需重新开启分享。")
    }
    .confirmationDialog("向 tailnet 分享本机 API？", isPresented: $shareConfirmation, titleVisibility: .visible) {
      Button("确认分享") {
        guard let number: Int = validPort else { return }
        model.share(port: number, gatewayReady: gatewayReady)
      }
      .disabled(!gatewayReady || !model.running || busy)
      Button("取消", role: .cancel) { }
    } message: {
      Text("将在 Tailscale 私网的 \(port) 端口分享 HTTPS API。tailnet ACL 和原网关认证同时生效。客户端需信任网关 CA 并提供 Magpie API 密钥。不会分享管理网页。")
    }
  }

  private var devices: some View {
    Section("网络设备") {
      if model.peers.isEmpty {
        Text(model.running ? "当前没有可见设备。" : "连接后可查看设备、MagicDNS 和在线状态。")
          .font(.footnote).foregroundStyle(.secondary)
      }
      ForEach(model.peers) { peer in
        DisclosureGroup {
          if let os: String = peer.os, !os.isEmpty { LabeledContent("系统", value: os) }
          if let dns: String = peer.dns, !dns.isEmpty {
            Text("MagicDNS").font(.caption).foregroundStyle(.secondary)
            copyButton(dns)
          }
          addresses(peer.ips ?? [])
          if let latency: String = model.latencies[peer.id] {
            LabeledContent("上次延迟", value: latency)
          }
          if model.testingPeer == peer.id {
            ProgressView("正在测试延迟")
          } else {
            Button("测试延迟") { model.ping(peer.id) }
              .disabled(busy || peer.online == false)
              .accessibilityIdentifier("magpie.tailscale.ping." + peer.id)
          }
        } label: {
          VStack(alignment: .leading, spacing: 4) {
            Text(verbatim: peer.title)
            Text(peer.online.map { $0 ? "在线" : "离线" } ?? "在线状态未知")
              .font(.footnote).foregroundStyle(.secondary)
          }
        }
      }
    }
  }

  private func addresses(_ values: [String]) -> some View {
    ForEach(values, id: \.self) { address in
      copyButton(address)
    }
  }

  private func copyButton(_ value: String) -> some View {
    Button {
      UIPasteboard.general.string = value
      host.setNotice("已复制地址。")
    } label: {
      HStack {
        Text(verbatim: value).font(.footnote.monospaced()).multilineTextAlignment(.leading)
        Spacer(minLength: 8)
        Image(systemName: "doc.on.doc").accessibilityHidden(true)
      }
    }
    .buttonStyle(.borderless)
    .accessibilityHint("复制地址")
    .privacySensitive()
  }

  private var account: some View {
    Section {
      Button("注销此设备", role: .destructive) { logoutConfirmation = true }
        .disabled(busy)
        .accessibilityIdentifier("magpie.tailscale.logout")
        .confirmationDialog("注销此设备？", isPresented: $logoutConfirmation, titleVisibility: .visible) {
          Button("确认注销", role: .destructive) {
            authKey = ""
            model.logout()
          }
          Button("取消", role: .cancel) { }
        } message: {
          if model.needsLogoutSession {
            Text("将用上次保存的身份短暂连接控制服务器，仅用于注销。不会启用子网、退出节点或 API 分享。成功后清除本机登录和自动连接设置。")
          } else {
            Text("将断开 Magpie 的 Tailscale 连接，停止分享并清除本机登录和自动连接设置。再次连接需要重新登录。")
          }
        }
    } footer: {
      Text("断开仅暂停连接。即使当前未连接，也可以注销本机保存的登录身份。")
    }
  }
}
