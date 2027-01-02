import SwiftUI
import UIKit

struct NativeSettingsScreen: View {
  @ObservedObject var model: NativeHostModel
  @ObservedObject var updates: NativeUpdateCenter
  let onOpenSync: () -> Void
  let onShowHome: () -> Void
  let onShareFile: (URL) -> Void

  var body: some View {
    NavigationStack {
      NativeSettingsList(
        localState: model.localState,
        gatewayEnabled: model.localGatewayInfo.enabled,
        webShare: model.webShare,
        version: updates.currentVersion,
        isUITest: model.isUITest,
        onOpenSync: onOpenSync
      )
      .navigationDestination(for: NativeSettingsPage.self) { page in
        destination(for: page)
          .navigationBarTitleDisplayMode(.inline)
          .magpieToolbarTitle(page.rawValue, page: .detail(page))
          .modifier(NativeAccentScope())
      }
    }
    .onAppear {
      model.refreshLocalGatewayInfo()
      if model.localState == .running && !model.isUITest { model.webShare.refresh() }
    }
    .magpieOnChange(of: model.localState) { _, state in
      if state == .running && !model.isUITest { model.webShare.refresh() }
    }
    .onDisappear {
      model.webShare.hideKey()
      model.hideLocalGatewayAPIKey()
    }
  }

  @ViewBuilder
  private func destination(for page: NativeSettingsPage) -> some View {
    switch page {
    case .service:
      NativeSettingsServiceView(model: model)
        .navigationTitle(page.rawValue)
    case .gateway:
      NativeSettingsGatewayView(model: model, onShareFile: onShareFile)
        .navigationTitle(page.rawValue)
    case .webShare:
      NativeSettingsSharingView(model: model, onShareFile: onShareFile)
        .navigationTitle(page.rawValue)
    case .tailscale:
      NativeTailscaleView(model: .shared, host: model, onShowHome: onShowHome, onShareFile: onShareFile)
        .navigationTitle(page.rawValue)
    case .files:
      NativeSettingsFilesView(model: model, onShareFile: onShareFile)
        .navigationTitle(page.rawValue)
    case .storage:
      NativeStorageView(available: model.localState == .running)
    case .fingerprint:
      NativeFingerprintView(model: model)
        .navigationTitle(page.rawValue)
    case .diagnostics:
      NativeDiagnosticsView()
    case .updates:
      NativeUpdatesView(center: updates)
    case .about:
      NativeAboutScreen(version: updates.currentVersion)
    case .appearance:
      NativeSettingsAppearanceView()
    }
  }
}

private struct NativeSettingsList: View {
  let localState: NativeHostModel.LocalState
  let gatewayEnabled: Bool
  @ObservedObject var webShare: NativeWebShareModel
  let version: String
  let isUITest: Bool
  let onOpenSync: () -> Void
  @State private var query: String = ""
  @Environment(\.magpieAccent) private var accent: Color

  var body: some View {
    let groups: [NativeSettingsGroup] = NativeSettingsGroup.matching(query)
    let filtering: Bool = !query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    List {
      ForEach(groups) { group in
        Section(group.id) {
          ForEach(group.entries) { entry in
            row(entry, filtering: filtering)
              .accessibilityIdentifier(entry.id)
          }
        }
        .listRowBackground(NativePalette.card)
      }
      if isUITest && !filtering {
        Section("UI 测试隔离") {
          Label("当前处于 UI 测试模式，使用独立临时数据目录并关闭远程网络。", systemImage: "checkmark.shield")
        }
        .listRowBackground(NativePalette.card)
      }
    }
    .listStyle(.insetGrouped)
    .magpiePage()
    .overlay {
      ZStack {
        if groups.isEmpty {
          NativeUnavailableView("没有匹配的设置", systemImage: "magnifyingglass", description: Text("试试搜索“亮屏”、“端口”或“备份”。"))
            .accessibilityIdentifier("magpie.settings.empty")
            .transition(.opacity)
        }
      }
      .magpieMotion(value: groups.isEmpty)
    }
    .scrollDismissesKeyboard(.interactively)
    .navigationTitle("设置")
    .navigationBarTitleDisplayMode(.inline)
    .magpieToolbarTitle("设置", page: .settings)
    .searchable(text: $query, placement: .navigationBarDrawer(displayMode: .always), prompt: "搜索设置")
  }

  @ViewBuilder
  private func row(_ entry: NativeSettingsEntry, filtering: Bool) -> some View {
    switch entry.action {
    case .push(let page):
      NavigationLink(value: page) {
        if let value: String = summary(for: page) {
          LabeledContent {
            Text(verbatim: value)
          } label: {
            label(entry, filtering: filtering)
          }
        } else {
          label(entry, filtering: filtering)
        }
      }
    case .sync:
      Button(action: onOpenSync) {
        HStack {
          label(entry, filtering: filtering)
          Spacer()
          Image(systemName: "arrow.up.right")
            .font(.footnote.weight(.semibold))
            .foregroundStyle(.secondary)
            .accessibilityHidden(true)
        }
      }
      .accessibilityHint("打开本机 Magpie 的同步与备份设置")
    }
  }

  private func label(_ entry: NativeSettingsEntry, filtering: Bool) -> some View {
    Label {
      VStack(alignment: .leading, spacing: 3) {
        Text(entry.action.title).foregroundStyle(accent)
        if filtering {
          Text(entry.detail).font(.footnote).foregroundStyle(.secondary)
        }
      }
    } icon: {
      Image(systemName: entry.symbol).foregroundStyle(accent)
    }
  }

  private func summary(for page: NativeSettingsPage) -> String? {
    switch page {
    case .service:
      switch localState {
      case .starting: return "启动中"
      case .running: return "运行中"
      case .stopping: return "停止中"
      case .stopped: return "已停止"
      case .failed: return "启动失败"
      }
    case .gateway: return localState == .running ? (gatewayEnabled ? "已共享" : "仅本机") : nil
    case .webShare: return webShare.info.enabled ? "已开启" : "已关闭"
    case .tailscale: return "仅 Magpie"
    case .about: return version
    case .files, .storage, .fingerprint, .diagnostics, .updates, .appearance: return nil
    }
  }
}

struct NativeActivitySheet: UIViewControllerRepresentable {
  var items: [Any]

  func makeUIViewController(context: Context) -> UIActivityViewController {
    UIActivityViewController(activityItems: items, applicationActivities: nil)
  }

  func updateUIViewController(_ controller: UIActivityViewController, context: Context) {
  }
}

@MainActor
private struct NativeAboutScreen: View {
  @ObservedObject private var icons: NativeAppIconModel = .shared
  let version: String
  private let build: String = Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "—"

  var body: some View {
    Form {
      Group {
        Section {
          VStack(spacing: 8) {
            Image(icons.current == .classic ? "MagpieClassicPreview" : "MagpieIconPreview")
              .renderingMode(.original)
              .resizable()
              .scaledToFit()
              .frame(width: 68, height: 68)
              .clipShape(RoundedRectangle(cornerRadius: 15, style: .continuous))
              .shadow(color: .black.opacity(0.10), radius: 5, y: 3)
              .accessibilityHidden(true)
            Text("Magpie iOS").font(.title2.bold())
            if icons.writeFailed {
              Text("系统未能切换图标").font(.caption).foregroundStyle(.secondary)
            } else if icons.unverified != nil {
              Text("图标待系统确认").font(.caption).foregroundStyle(.secondary)
            }
            Text(verbatim: "\(version) (\(build))").font(.subheadline.monospacedDigit()).foregroundStyle(.secondary)
          }
          .padding(.vertical, 12)
          .frame(maxWidth: .infinity)
        }
        Section {
          NativeCommunityLink()
        }
        Section("项目") {
          Link(destination: URL(string: "https://github.com/Zerolost/magpie-ios")!) {
            Label("Zerolost/magpie-ios", systemImage: "chevron.left.forwardslash.chevron.right")
          }
          .accessibilityIdentifier("magpie.about.project")
        }
        Section {
          Link(destination: URL(string: "https://github.com/yetone/magpie")!) {
            Label("yetone/magpie", systemImage: "heart")
          }
          .accessibilityIdentifier("magpie.about.upstream")
        } header: {
          Text("上游致谢")
        } footer: {
          Text("感谢 yetone 和 Magpie 社区的贡献。本项目沿用了 Magpie 的核心服务、管理网页和插件系统，并为 iPhone 和 iPad 适配了原生界面。")
        }
        Section("插件运行") {
          Text("本机可安装 npm 和公开 GitHub 仓库里的插件，也可以从「文件」导入。需要完整 Bun 环境、原生 Node 模块或外部程序的插件，请在「远程实例」中运行。")
            .font(.footnote)
            .foregroundStyle(.secondary)
        }

        Section("隐私与兼容性") {
          if #available(iOS 17.0, *) {
            Label("每个远程实例单独持久保存 Cookie，远程页面无法使用原生权限桥接。", systemImage: "hand.raised")
          } else {
            Label("每个远程实例单独在内存中保存 Cookie，重启 App 后清空。远程页面无法使用原生权限桥接。", systemImage: "hand.raised")
          }
          Label("服务地址保存在 App 沙盒中，远程密钥保存在钥匙串。", systemImage: "lock.shield")
          Label("支持 iOS 16 及以上版本。", systemImage: "iphone")
        }
      }
      .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .onAppear { icons.refresh() }
    .navigationTitle("关于 Magpie")
    .navigationBarTitleDisplayMode(.inline)
  }
}
