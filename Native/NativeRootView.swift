import SwiftUI

struct NativeRootView: View {
  @StateObject private var model = NativeHostModel()
  @Environment(\.scenePhase) private var scenePhase
  @State private var selectedTab = 0
  @State private var showingImport = false
  @State private var showingRemoteLink = false
  @State private var showingNotice = false
  @State private var shareItem: NativeShareItem?

  var body: some View {
    rootTabs
    .tint(.indigo)
    .toolbarBackground(.visible, for: .tabBar)
    .onAppear {
      model.startLocalIfNeeded()
      model.openWebView("providers")
    }
    .onChange(of: selectedTab) { _, tab in
      if tab == 0 {
        model.openWebView("providers")
      } else if tab == 1 {
        model.openWebView("plugins")
      }
    }
    .onOpenURL { url in
      model.handleIncomingURL(url)
    }
    .onChange(of: scenePhase) { _, phase in
      model.updateActivity(phase)
    }
    .onChange(of: model.pendingImport?.id) { _, value in
      showingImport = value != nil
    }
    .onChange(of: model.pendingRemoteLink?.id) { _, value in
      showingRemoteLink = value != nil
    }
    .onChange(of: model.notice) { _, value in
      showingNotice = value != nil
    }
    .onChange(of: model.selectedDocumentURL) { _, value in
      if let value {
        shareItem = NativeShareItem(url: value)
      }
    }
    .sheet(isPresented: $showingImport, onDismiss: model.cancelImport) {
      if let preview = model.pendingImport {
        NativeImportConfirmation(preview: preview, onConfirm: {
          model.confirmImport(preview)
        }, onCancel: {
          model.cancelImport()
        })
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
      }
    }
    .sheet(isPresented: $showingRemoteLink, onDismiss: model.cancelRemoteSignInLink) {
      if let preview = model.pendingRemoteLink {
        NativeRemoteSignInConfirmation(preview: preview) {
          model.confirmRemoteSignInLink(preview)
          selectedTab = 0
        } onCancel: {
          model.cancelRemoteSignInLink()
        }
        .presentationDetents([.medium])
        .presentationDragIndicator(.visible)
      }
    }
    .sheet(item: $shareItem) { item in
      NativeActivitySheet(items: [item.url])
        .presentationDetents([.medium, .large])
    }
    .confirmationDialog(externalTitle, isPresented: externalDialogBinding, titleVisibility: .visible) {
      Button("在其他 App 中打开") {
        model.confirmExternalURL()
      }
      Button("取消", role: .cancel) {
        model.cancelExternalURL()
      }
    } message: {
      Text("此链接会离开 Magpie。请确认你信任该目标位置；链接中的查询参数不会显示在此处。")
    }
    .alert("Magpie", isPresented: $showingNotice) {
      Button("知道了") { model.clearNotice() }
    } message: {
      Text(model.notice ?? "")
    }
  }

  private var rootTabs: some View {
    TabView(selection: $selectedTab) {
      magpieTab
      pluginsTab
      connectionsTab
      settingsTab
    }
  }

  private var magpieTab: some View {
    NativeWebScreen(model: model, requestedView: "providers")
      .tabItem { Label("Magpie", systemImage: "bird") }
      .tag(0)
      .accessibilityIdentifier("magpie.web")
  }

  private var pluginsTab: some View {
    NativePluginsScreen(model: model)
      .tabItem { Label("插件", systemImage: "puzzlepiece.extension") }
      .tag(1)
      .accessibilityIdentifier("magpie.plugins")
  }

  private var connectionsTab: some View {
    NativeConnectionsScreen(model: model) { connection in
      model.openRemote(connection)
      selectedTab = 0
    }
    .tabItem { Label("连接", systemImage: "network") }
    .tag(2)
    .accessibilityIdentifier("magpie.connections")
  }

  private var settingsTab: some View {
    NativeSettingsScreen(model: model) { url in
      shareItem = NativeShareItem(url: url)
    }
    .tabItem { Label("设置", systemImage: "gearshape") }
    .tag(3)
    .accessibilityIdentifier("magpie.settings")
  }

  private var externalTitle: String {
    guard let host = model.pendingExternalURL?.host, !host.isEmpty else {
      return "打开外部链接？"
    }
    return "打开 \(host)？"
  }

  private var externalDialogBinding: Binding<Bool> {
    Binding(get: { model.pendingExternalURL != nil }, set: { isPresented in
      if !isPresented { model.cancelExternalURL() }
    })
  }
}

private struct NativeRemoteSignInConfirmation: View {
  var preview: NativeRemoteSignInPreview
  var onConfirm: () -> Void
  var onCancel: () -> Void

  var body: some View {
    NavigationStack {
      List {
        Section("远程 Web 管理界面") {
          LabeledContent("主机", value: preview.host)
          Label("已检测到 Web 管理密钥。密钥内容会隐藏并安全存入钥匙串。", systemImage: "key.fill")
          Text("确认后，密钥只会随首次 ?k= 请求发送到此来源。Magpie 页面可将其换成 HttpOnly 会话 Cookie。远程页面不会获得原生 JavaScript 权限桥接。")
            .font(.footnote)
            .foregroundStyle(.secondary)
        }
        Section {
          Text("登录链接中的密钥不会留在链接里。保存的服务地址不包含查询参数。")
            .foregroundStyle(.secondary)
        }
      }
      .navigationTitle("连接到 Magpie？")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("取消", action: onCancel)
        }
        ToolbarItem(placement: .confirmationAction) {
          Button("连接", action: onConfirm)
        }
      }
    }
  }
}

private struct NativeImportConfirmation: View {
  var preview: NativeImportPreview
  var onConfirm: () -> Void
  var onCancel: () -> Void

  var body: some View {
    NavigationStack {
      List {
        Section("服务商") {
          LabeledContent("名称", value: preview.name)
          if let preset = preview.preset, !preset.isEmpty {
            LabeledContent("预设", value: preset)
          }
          if !preview.modelNames.isEmpty {
            LabeledContent("模型", value: preview.modelNames.joined(separator: ", "))
          }
          if preview.containsCredential {
            Label("链接中包含 API 密钥，密钥内容已隐藏。", systemImage: "key.fill")
          }
        }
        Section("服务地址") {
          if preview.endpoints.isEmpty {
            Text("链接没有提供服务地址。")
              .foregroundStyle(.secondary)
          }
          ForEach(Array(preview.endpoints.enumerated()), id: \.offset) { _, endpoint in
            Text(Self.safeEndpointLabel(endpoint))
              .font(.footnote.monospaced())
              .textSelection(.enabled)
          }
        }
        if let rejection = preview.rejection {
          Section("无法导入") {
            Text(rejection)
              .foregroundStyle(.red)
          }
        } else {
          Section {
            Text("继续打开 Magpie 原版导入预览。保存前，请在原版页面检查服务商、路由组、插件或资源库条目。")
              .foregroundStyle(.secondary)
          }
        }
      }
      .navigationTitle("检查导入链接")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("取消", action: onCancel)
        }
        ToolbarItem(placement: .confirmationAction) {
          Button("确认") { onConfirm() }
            .disabled(preview.rejection != nil)
        }
      }
    }
  }

  private static func safeEndpointLabel(_ rawValue: String) -> String {
    guard let components = URLComponents(string: rawValue),
          let scheme = components.scheme,
          let host = components.host else {
      return "地址无效"
    }
    let path = components.path.isEmpty ? "" : components.path
    return "\(scheme)://\(host)\(path)"
  }
}

struct NativeShareItem: Identifiable {
  var id = UUID()
  var url: URL
}
