import SwiftUI
import UIKit
import UniformTypeIdentifiers

struct NativeSettingsServiceView: View {
  @ObservedObject var model: NativeHostModel
  @State private var showingStop: Bool = false

  private var backgroundEnabled: Bool {
    model.backgroundGraceEnabled && model.localState == .running && !model.isUITest
  }

  var body: some View {
    Form {
      Group {
        Section("本地 Magpie 核心") {
          LabeledContent("状态", value: model.localState.title)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("状态")
            .accessibilityValue(model.localState.title)
            .accessibilityIdentifier("magpie.status")
          Toggle("允许后台完成操作", isOn: $model.backgroundGraceEnabled)
            .accessibilityIdentifier("magpie.settings.backgroundGrace")
          Toggle("本机服务运行时保持亮屏", isOn: $model.keepScreenAwakeForLocalService)
            .accessibilityIdentifier("magpie.settings.keepAwake")
          Text("本机服务在空闲时保持监听。iOS 挂起应用后，新的连接无法唤醒服务。")
            .font(.footnote).foregroundStyle(.secondary)
          DisclosureGroup("音频与定位选项") {
            NativeBackgroundOptions(service: model.backgroundSupport, enabled: backgroundEnabled)
            Text("默认关闭。手动开启后，服务运行期间持续使用相应资源，会增加耗电。iOS 仍可能暂停应用。")
              .font(.footnote).foregroundStyle(.secondary)
          }
          if #available(iOS 26.0, *) {
            NativeGatewayContinuationRow(continuation: model.gatewayContinuation, enabled: backgroundEnabled)
          } else {
            Text("后台时间由系统决定。导入文件或保存设置时，请尽量保持应用在前台。")
              .font(.footnote).foregroundStyle(.secondary)
          }
        }
        Section("服务管理") {
          if model.localState == .running || model.localState == .starting {
            Button("停止本地服务", role: .destructive) { showingStop = true }
              .disabled(model.isConfiguringLocalGateway)
          } else {
            Text("完全退出并重新打开 Magpie，可再次启动本地服务。")
              .font(.footnote).foregroundStyle(.secondary)
          }
        }
      }
      .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .magpieMotion(value: model.localState)
    .magpieMotion(value: backgroundEnabled)
    .confirmationDialog("停止本机服务？", isPresented: $showingStop, titleVisibility: .visible) {
      Button("停止", role: .destructive) { model.stopLocal() }
      Button("取消", role: .cancel) { }
    } message: {
      Text("正在处理的请求可能中断。需要完全退出并重新打开 App 才能恢复。")
    }
  }
}

struct NativeSettingsFilesView: View {
  @ObservedObject var model: NativeHostModel
  let onShareFile: (URL) -> Void
  @State private var showingFileImporter: Bool = false

  var body: some View {
    Form {
      Section("文件") {
        Button {
          showingFileImporter = true
        } label: {
          Label("选择文件", systemImage: "doc.badge.plus")
        }
        .disabled(model.isUITest)
        .accessibilityIdentifier("magpie.settings.files.choose")
        if let selected: URL = model.selectedDocumentURL {
          HStack {
            Text(selected.lastPathComponent)
              .lineLimit(1)
            Spacer()
            Button("分享") { onShareFile(selected) }
              .accessibilityIdentifier("magpie.settings.files.share")
          }
        }
        Text("选取文件后可以分享给其他 App，不会自动导入或修改本机配置。")
          .font(.footnote)
          .foregroundStyle(.secondary)
      }
      .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .magpieMotion(value: model.selectedDocumentURL)
    .magpieSheet(isPresented: $showingFileImporter) {
      NativeDocumentPicker(contentTypes: [.item], allowsMultipleSelection: true) { result in
        showingFileImporter = false
        Task { @MainActor in
          model.selectDocument(result)
        }
      }
    }
  }
}

struct NativeSettingsSharingView: View {
  @ObservedObject var model: NativeHostModel
  let onShareFile: (URL) -> Void
  @FocusState private var isWebPortFocused: Bool

  var body: some View {
    Form {
      NativeWebShareSection(model: model, share: model.webShare, onShareFile: onShareFile, portFocused: $isWebPortFocused)
        .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .toolbar {
      ToolbarItemGroup(placement: .keyboard) {
        Spacer()
        Button("完成") { isWebPortFocused = false }
      }
    }
  }
}

struct NativeSettingsGatewayView: View {
  @ObservedObject var model: NativeHostModel
  let onShareFile: (URL) -> Void
  @State private var selectedLANHost: String = ""
  @State private var localGatewayPort: String = "3425"
  @State private var showingGatewayKeyRotation: Bool = false
  @FocusState private var isGatewayPortFocused: Bool

  var body: some View {
    Form {
      Group {
        localProxy
        lanProxy
      }
      .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .magpieMotion(value: info.enabled)
    .magpieMotion(value: model.isConfiguringLocalGateway)
    .toolbar {
      ToolbarItemGroup(placement: .keyboard) {
        Spacer()
        Button("完成") { isGatewayPortFocused = false }
      }
    }
    .onAppear {
      selectedLANHost = info.addresses.contains(info.host) ? info.host : info.addresses.first ?? ""
      localGatewayPort = String(info.port)
    }
    .magpieOnChange(of: info.host) { _, host in
      if info.addresses.contains(host) { selectedLANHost = host }
    }
    .magpieOnChange(of: info.port) { _, port in
      localGatewayPort = String(port)
    }
    .magpieOnChange(of: info.addresses) { _, addresses in
      if !addresses.contains(selectedLANHost) {
        selectedLANHost = addresses.first ?? ""
      }
    }
    .magpieOnChange(of: model.appActivity) { _, activity in
      if activity == .background { model.hideLocalGatewayAPIKey() }
    }
    .onDisappear { model.hideLocalGatewayAPIKey() }
    .confirmationDialog("生成新的网关 API 密钥？", isPresented: $showingGatewayKeyRotation, titleVisibility: .visible) {
      Button("重新生成", role: .destructive) {
        model.configureLocalGateway(host: selectedLANHost, port: String(info.port), enabled: info.enabled, rotateKey: true)
      }
      Button("取消", role: .cancel) { }
    } message: {
      Text("旧网关 API 密钥会立刻失效；需要更新所有使用它的客户端。")
    }
  }

  private var info: NativeLocalGatewayInfo { model.localGatewayInfo }
  private var busy: Bool { model.localState != .running || model.isConfiguringLocalGateway || model.isUITest }

  private var localProxy: some View {
    Section {
      if !info.localURL.isEmpty {
        addressButton(info.localURL, id: "magpie.settings.localGateway.address")
      }
      HStack {
        Text("监听端口")
        TextField("3425", text: $localGatewayPort)
          .multilineTextAlignment(.trailing)
          .keyboardType(.numberPad)
          .focused($isGatewayPortFocused)
          .disabled(busy)
          .accessibilityIdentifier("magpie.settings.localGateway.port")
      }
      if localGatewayPort != String(info.port) || (info.enabled && selectedLANHost != info.host) {
        Button("应用地址和端口") {
          isGatewayPortFocused = false
          model.configureLocalGateway(host: selectedLANHost, port: localGatewayPort, enabled: info.enabled)
        }
        .disabled(busy)
        .accessibilityIdentifier("magpie.settings.localGateway.apply")
      }
      if let key: String = model.revealedLocalGatewayAPIKey {
        Text(key).font(.footnote.monospaced()).privacySensitive()
          .accessibilityIdentifier("magpie.settings.localGateway.apiKey")
        Button("复制 API 密钥") {
          UIPasteboard.general.setItems([[UTType.utf8PlainText.identifier: key]], options: [.localOnly: true, .expirationDate: Date().addingTimeInterval(120)])
          model.hideLocalGatewayAPIKey()
          model.setNotice("已复制到本机剪贴板，2 分钟后过期。")
        }
        Button("隐藏 API 密钥") { model.hideLocalGatewayAPIKey() }
      } else {
        Button { model.refreshLocalGatewayInfo(revealAPIKey: true) } label: {
          Label("显示 API 密钥", systemImage: "key")
        }
        .disabled(busy || !info.keyReady)
        .accessibilityIdentifier("magpie.settings.localGateway.reveal")
      }
      Button("重新生成 API 密钥") { showingGatewayKeyRotation = true }
        .disabled(busy)
        .accessibilityIdentifier("magpie.settings.localGateway.rotateKey")
      if model.isConfiguringLocalGateway { ProgressView("正在应用设置") }
      if !info.error.isEmpty { Text(info.error).font(.footnote).foregroundStyle(.orange) }
    } header: {
      Text("本机代理")
    } footer: {
      Text("在同一台设备的客户端填写上方地址和 Magpie API 密钥。服务商密钥保留在 Magpie 中。")
    }
  }

  private func addressButton(_ address: String, id: String) -> some View {
    Button {
      UIPasteboard.general.string = address
      model.setNotice("已复制网关地址。")
    } label: {
      HStack {
        Text(address).font(.footnote.monospaced()).multilineTextAlignment(.leading)
        Spacer(minLength: 8)
        Image(systemName: "doc.on.doc")
      }
    }
    .accessibilityHint("复制地址")
    .accessibilityIdentifier(id)
  }

  private var lanProxy: some View {
    Section {
      Toggle("允许局域网访问", isOn: Binding(
        get: { info.enabled },
        set: { enabled in
          isGatewayPortFocused = false
          model.configureLocalGateway(host: selectedLANHost, port: enabled ? localGatewayPort : String(info.port), enabled: enabled)
        }
      ))
      .disabled(busy || (!info.enabled && (!info.keyReady || selectedLANHost.isEmpty)))
      .accessibilityIdentifier("magpie.settings.localGateway.enabled")
      if !info.addresses.isEmpty {
        Picker("共享地址", selection: $selectedLANHost) {
          if !info.addresses.contains(selectedLANHost) { Text("请选择").tag(selectedLANHost) }
          ForEach(info.addresses, id: \.self) { address in Text(address).tag(address) }
        }
        .disabled(busy)
        .accessibilityIdentifier("magpie.settings.localGateway.host")
      } else {
        Text("请连接 Wi-Fi 后刷新地址。")
          .font(.footnote).foregroundStyle(.secondary)
      }
      if info.enabled && !info.lanURL.isEmpty {
        addressButton(info.lanURL, id: "magpie.settings.localGateway.lanAddress")
        DisclosureGroup("HTTPS 证书") {
          Text("请先核对 SHA-256 指纹，并仅在需要的客户端中信任此 CA。")
            .font(.footnote).foregroundStyle(.secondary)
          Text(info.caFingerprint).font(.caption.monospaced()).textSelection(.enabled)
          Button {
            if let certificate: URL = model.localGatewayCACertificateFile() { onShareFile(certificate) }
          } label: { Label("导出 CA 证书", systemImage: "square.and.arrow.up") }
        }
      }
      Button("刷新地址") { model.refreshLocalGatewayInfo() }.disabled(busy)
    } header: {
      Text("局域网 API 共享")
    } footer: {
      Text("通过 HTTPS 在所选地址共享网关。其他设备需使用有效的 Magpie 密钥。每次重新启动 App 后共享自动关闭。")
    }
  }
}
