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
      .listRowBackground(NativePalette.card)
      Section("数据来源") {
        Text("组件只读取本机快照。请在连接页检查实例，并在请求时间线刷新记录或开启前台采集。今日统计以已采集记录为准，费用不全时显示横线。")
        if NativeWidgetSnapshot.url == nil {
          Label("未获得共享容器。请为主应用和小组件签署同一 App Group。", systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
        }
      }
      .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .navigationTitle("桌面小组件")
    .navigationBarTitleDisplayMode(.inline)
  }
}

struct NativeWidgetPreviewSelection: Equatable {
  static let sizes: [WidgetFamily] = [.systemSmall, .systemMedium, .systemLarge]
  private(set) var panel: NativeWidgetPanel = .overview
  private(set) var family: WidgetFamily = .systemMedium
  private(set) var forward: Bool = true

  var size: CGSize {
    CGSize(width: family == .systemSmall ? 162 : 352, height: family == .systemLarge ? 348 : 162)
  }

  var radius: CGFloat { family == .systemSmall ? 20 : family == .systemLarge ? 22 : 21 }

  mutating func select(panel next: NativeWidgetPanel) {
    let panels: [NativeWidgetPanel] = NativeWidgetPanel.allCases
    guard next != panel, let from = panels.firstIndex(of: panel), let to = panels.firstIndex(of: next) else { return }
    forward = to > from
    panel = next
    if !panel.families.contains(family) { family = .systemMedium }
  }

  mutating func select(family next: WidgetFamily) {
    guard next != family, panel.families.contains(next),
          let from = Self.sizes.firstIndex(of: family), let to = Self.sizes.firstIndex(of: next) else { return }
    forward = to > from
    family = next
  }
}

struct NativeWidgetPreviewCard: View {
  @Environment(\.nativeMotion) private var motion: NativeMotionPolicy
  @Environment(\.layoutDirection) private var direction: LayoutDirection
  @Environment(\.colorScheme) private var scheme: ColorScheme
  let selection: NativeWidgetPreviewSelection
  let entry: NativeWidgetEntry

  private var transition: AnyTransition {
    guard motion.enabled else { return .identity }
    let distance: CGFloat = motion.style == .gentle ? 5 : motion.style == .lively ? 13 : 9
    let offset: CGFloat = selection.forward == (direction == .leftToRight) ? distance : -distance
    return .asymmetric(
      insertion: .opacity.combined(with: .offset(x: offset, y: 0)),
      removal: .opacity.combined(with: .scale(scale: 0.985))
    )
  }

  var body: some View {
    let card: NativeWidgetCard = .init(panel: selection.panel, entry: entry, family: selection.family)
    let shape: RoundedRectangle = .init(cornerRadius: selection.radius, style: .continuous)
    let dark: Bool = scheme == .dark
    card.backdrop
      .frame(maxWidth: selection.size.width)
      .frame(height: selection.size.height)
      .overlay {
        ZStack {
          card.padding(selection.family == .systemSmall ? 14 : 16)
            .id("\(selection.panel.rawValue)-\(selection.family.rawValue)")
            .transition(transition)
        }
      }
      .clipShape(shape)
      .overlay(shape.strokeBorder(Color.primary.opacity(dark ? 0.12 : 0.075), lineWidth: 0.5))
      .background {
        shape.fill(Color(uiColor: .systemBackground))
          .shadow(color: .black.opacity(dark ? 0.18 : 0.07), radius: 7, y: 3)
      }
  }
}

private struct NativeWidgetPreview: View {
  @Environment(\.nativeMotion) private var motion: NativeMotionPolicy
  @Environment(\.colorScheme) private var scheme: ColorScheme
  @Environment(\.magpieAccent) private var accent: Color
  @Namespace private var sizes
  @State private var selection: NativeWidgetPreviewSelection = .init()
  @State private var sample: NativeWidgetEntry = .sample(at: Date())

  private var panel: Binding<NativeWidgetPanel> {
    Binding(get: { selection.panel }, set: { next, transaction in
      motion.perform(in: transaction) { selection.select(panel: next) }
    })
  }

  private var sizePicker: some View {
    HStack(spacing: 0) {
      ForEach(NativeWidgetPreviewSelection.sizes, id: \.self) { item in
        let active: Bool = selection.family == item
        let available: Bool = selection.panel.families.contains(item)
        Button {
          motion.perform { selection.select(family: item) }
        } label: {
          Text(item == .systemLarge ? "大号" : item == .systemSmall ? "小号" : "中号")
            .font(.subheadline.weight(.medium)).lineLimit(1).minimumScaleFactor(0.75)
            .foregroundStyle(active ? accent : Color.primary.opacity(available ? 1 : 0.32))
            .frame(maxWidth: .infinity, minHeight: 44)
            .background {
              if active {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                  .fill(scheme == .dark ? NativePalette.card : Color.white)
                  .shadow(color: .black.opacity(0.08), radius: 2, y: 1)
                  .matchedGeometryEffect(id: "size", in: sizes)
                  .padding(.vertical, 3)
              }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!available)
        .accessibilityAddTraits(active ? .isSelected : [])
      }
    }
    .padding(.horizontal, 3).frame(maxWidth: 232)
    .background(Color(uiColor: .tertiarySystemFill), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
    .accessibilityElement(children: .contain).accessibilityLabel("组件尺寸")
  }

  var body: some View {
    Section {
      VStack(spacing: 15) {
        sizePicker
        NativeWidgetPreviewCard(selection: selection, entry: sample)
      }
      .frame(maxWidth: .infinity).padding(.horizontal, 7).padding(.vertical, 12)
      .listRowBackground(Color.clear).listRowInsets(EdgeInsets())
      Picker("小组件样式", selection: panel) {
        ForEach(NativeWidgetPanel.allCases) { kind in
          Label(kind.title, systemImage: kind.symbol).tag(kind)
        }
      }
      .listRowBackground(NativePalette.card)
    } header: {
      Text("外观预览 · 示例数据")
    }
  }
}
