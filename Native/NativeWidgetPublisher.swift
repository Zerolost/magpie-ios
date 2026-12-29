import SwiftUI
import WidgetKit

private actor NativeWidgetWriter {
  static let shared = NativeWidgetWriter()
  private var previous: NativeWidgetSnapshot?

  func publish(_ value: NativeWidgetSnapshot) {
    guard !Task.isCancelled, let url = NativeWidgetSnapshot.url else { return }
    let old = previous ?? NativeWidgetSnapshot.load(url)
    if let old, old.updatedAt > value.updatedAt { return }
    guard old?.rows != value.rows || old?.selected != value.selected || previous == nil else { return }
    do {
      let data = try PropertyListEncoder().encode(value)
      try data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
      previous = value
      WidgetCenter.shared.reloadAllTimelines()
    } catch { previous = nil }
  }
}

struct NativeWidgetPublisher: ViewModifier {
  @ObservedObject var model: NativeHostModel
  @AppStorage(NativeWidgetSnapshot.aliasKey) private var aliases = false
  @AppStorage(NativeWidgetSnapshot.scopeKey) private var scope = ""

  private struct Input: Equatable {
    let local: NativeHostModel.LocalState
    let connections: [NativeConnection]
    let status: [UUID: NativeConnectionStatus]
    let aliases: Bool
    let scope: String
  }

  func body(content: Content) -> some View {
    let input = Input(local: model.localState, connections: model.remoteConnections, status: model.remoteStatuses, aliases: aliases, scope: scope)
    return content.task(id: input) {
      guard !model.isUITest else { return }
      let local: String
      switch input.local {
      case .failed: local = "服务异常"
      default: local = input.local.title
      }
      var rows: [NativeWidgetSnapshot.Row] = [.init(id: "local", label: "本机", status: local, online: input.local == .running)]
      for (i, connection) in input.connections.prefix(255).enumerated() {
        let state: String
        let online: Bool?
        switch input.status[connection.id] ?? .idle {
        case .idle: state = "尚未检查"; online = nil
        case .connected: state = "已连接"; online = true
        case .connecting: state = "检查中"; online = nil
        case .failed: state = "连接失败"; online = false
        case .needsGatewayCredential: state = "待配置"; online = nil
        }
        rows.append(.init(id: connection.id.uuidString, label: NativeWidgetSnapshot.label(connection.name, number: i + 1, aliases: input.aliases), status: state, online: online))
      }
      let selected = rows.contains { $0.id == input.scope } ? input.scope : nil
      await NativeWidgetWriter.shared.publish(.init(updatedAt: Date(), rows: rows, selected: selected))
    }
  }
}

struct NativeWidgetSettings: View {
  @ObservedObject var model: NativeHostModel
  @AppStorage(NativeWidgetSnapshot.aliasKey) private var aliases = false
  @AppStorage(NativeWidgetSnapshot.scopeKey) private var scope = ""

  var body: some View {
    List {
      NativeWidgetPreview()
      Section {
        Picker("默认范围", selection: $scope) {
          Text("全部实例").tag("")
          Text("本机").tag("local")
          ForEach(model.remoteConnections.prefix(255)) { item in
            Text(item.name).tag(item.id.uuidString)
          }
        }
        Toggle("显示实例别名", isOn: $aliases)
      } footer: {
        Text("多实例看板始终汇总各实例。开启别名后，小组件和快捷指令会显示你设置的名称。请避免在名称里填写隐私信息。")
      }
      Section("数据来源") {
        Text("组件只读取本机快照。请在连接页检查实例，并在请求时间线刷新记录或开启前台采集。今日统计以已采集记录为准，费用不全时显示横线。")
        if NativeWidgetSnapshot.url == nil {
          Label("未获得共享容器。请为主应用和小组件签署同一 App Group。", systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
        }
      }
    }
    .magpiePage()
    .navigationTitle("桌面小组件")
    .navigationBarTitleDisplayMode(.inline)
  }
}

private struct NativeWidgetPreview: View {
  @State private var panel: NativeWidgetPanel = .overview
  @State private var size: WidgetFamily = .systemMedium
  @State private var sample: NativeWidgetEntry = .sample(at: Date())
  @Environment(\.accessibilityReduceMotion) private var reduced: Bool

  private var family: WidgetFamily { panel.families.contains(size) ? size : .systemMedium }
  private var animation: Animation? { reduced ? nil : .easeInOut(duration: 0.24) }

  var body: some View {
    Section {
      VStack(spacing: 16) {
        let card: NativeWidgetCard = .init(panel: panel, entry: sample, family: family)
        card.padding(14)
          .frame(maxWidth: family == .systemSmall ? 162 : 352)
          .frame(height: family == .systemLarge ? 348 : 162)
          .background(card.backdrop)
          .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
          .overlay(RoundedRectangle(cornerRadius: 24, style: .continuous).strokeBorder(.primary.opacity(0.06)))
          .shadow(color: .black.opacity(0.09), radius: 12, y: 5)
          .id(panel.rawValue + String(describing: family))
          .transition(.opacity.combined(with: reduced ? .identity : .scale(scale: 0.97)))
        if panel.families.count > 1 {
          Picker("组件尺寸", selection: Binding(get: { family }, set: { size = $0 })) {
            ForEach(panel.families, id: \.self) { item in
              Text(item == .systemLarge ? "大号" : item == .systemSmall ? "小号" : "中号").tag(item)
            }
          }.pickerStyle(.segmented).frame(maxWidth: 220)
        }
      }
      .frame(maxWidth: .infinity).padding(.vertical, 8)
      .animation(animation, value: family).animation(animation, value: panel)
      .listRowBackground(Color.clear).listRowInsets(EdgeInsets())
      Picker("小组件样式", selection: $panel) {
        ForEach(NativeWidgetPanel.allCases) { kind in
          Label(kind.title, systemImage: kind.symbol).tag(kind)
        }
      }.onChange(of: panel) { next in
        if !next.families.contains(size) { size = .systemMedium }
      }
    } header: {
      Text("外观预览 · 示例数据")
    }
  }
}
