import SwiftUI

@MainActor
struct NativeShortcutSettings: View {
  @ObservedObject var model: NativeHostModel

  var body: some View {
    List {
      Section {
        ForEach(NativeRequestTarget.all(model)) { target in
          NavigationLink {
            NativeShortcutInstanceSettings(target: target)
              .id(target.id)
          } label: {
            VStack(alignment: .leading, spacing: 4) {
              Text(target.name)
              if case .remote(let connection) = target {
                Text("实例编号 · \(connection.id.uuidString.prefix(6))")
                  .font(.caption.monospaced()).foregroundStyle(.secondary)
              }
            }
          }
          .disabled(model.isUITest)
        }
      } header: {
        Text("按实例授权")
      } footer: {
        Text("默认只读。快捷指令可查询状态快照、今日用量和近期失败。只有你单独授权的路由预设才能更改实例。")
      }
      .listRowBackground(NativePalette.card)
      Section("在快捷指令中使用") {
        Text("在系统「快捷指令」中添加 Magpie 操作。查询时选择实例，切换成员或启停路由组时选择对应预设。撤销后，原快捷指令需重新选择预设。")
      }
      .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .navigationTitle("快捷指令")
    .onAppear { NativeShortcutRuntime.attach(model) }
    .accessibilityIdentifier("magpie.shortcuts")
  }
}

@MainActor
private struct NativeShortcutInstanceSettings: View {
  let target: NativeRequestTarget
  @State private var policy: NativeShortcutPolicy?
  @State private var groups: [NativeShortcutRuntime.Choice]?
  @State private var pending: NativeShortcutPreset?
  @State private var request: UUID?
  @State private var issue: String?

  var body: some View {
    List {
      if let policy {
        Section {
          Toggle("允许锁屏执行", isOn: Binding(get: { policy.allowLocked }, set: { value in
            var next = policy
            next.allowLocked = value
            save(next, replacing: policy)
          }))
        } footer: {
          Text("关闭后，查询和路由操作均需解锁。打开后，锁屏可读取本机快照。当前没有可用于锁屏写入的受限凭据，路由操作仍需解锁，不会排队。")
        }
        .listRowBackground(NativePalette.card)
        Section {
          if policy.presets.isEmpty {
            Label("仅允许查询", systemImage: "lock")
          }
          ForEach(policy.presets) { preset in
            VStack(alignment: .leading, spacing: 8) {
              Text(preset.title).font(.body.monospaced())
              Button("撤销授权", role: .destructive) {
                var next = policy
                next.presets.removeAll { $0.id == preset.id }
                save(next, replacing: policy)
              }
              .buttonStyle(.bordered)
              .accessibilityLabel("撤销 \(preset.title)")
            }
          }
        } header: {
          Text("已授权预设")
        } footer: {
          Text("每个预设只允许指定操作。撤销会阻止后续提交，已发送的请求无法撤回。")
        }
        .listRowBackground(NativePalette.card)
        editor(policy)
      } else {
        Button("重新读取授权", action: reload)
      }
      if let issue {
        Section { Label(issue, systemImage: "exclamationmark.triangle") }
          .listRowBackground(NativePalette.card)
      }
    }
    .magpiePage()
    .navigationTitle(target.name)
    .onAppear(perform: reload)
    .task(id: request) {
      if let request { await refresh(request) }
    }
    .alert("授权快捷指令更改路由？", isPresented: Binding(get: { pending != nil }, set: { if !$0 { pending = nil } }), presenting: pending) { preset in
      Button("授权此预设") {
        guard var next = policy, let previous = policy else { return }
        next.presets.append(preset)
        save(next, replacing: previous)
      }
      Button("取消", role: .cancel) {}
    } message: { preset in
      Text("\(target.name) · \(preset.title)\n授权后，快捷指令可重复执行此项操作，不再逐次询问。现在不会更改路由。")
    }
  }

  @ViewBuilder
  private func editor(_ policy: NativeShortcutPolicy) -> some View {
    Section {
      Button {
        issue = nil
        groups = nil
        request = UUID()
      } label: {
        if request != nil {
          HStack { ProgressView(); Text("正在读取路由组…") }
        } else {
          Label(groups == nil ? "读取路由组" : "刷新路由组", systemImage: "arrow.clockwise")
        }
      }
      .disabled(request != nil)
      if groups?.isEmpty == true { Text("没有可授权的用户路由组。") }
    } header: {
      Text("新建预设")
    } footer: {
      Text("使用此实例的 Web 管理权限读取组列表。仅手动路由组可指定成员。自动发现、隐藏或标识可能包含敏感信息的项目不会列出。")
    }
    .listRowBackground(NativePalette.card)
    if let groups {
      ForEach(groups) { group in
        Section {
          action("启用路由组", .power(true), group.id, policy)
          action("停用路由组", .power(false), group.id, policy)
          ForEach(group.members, id: \.self) { member in
            action("选择 \(member)", .pick(member), group.id, policy)
          }
        } header: {
          Text(group.id).textCase(nil)
        }
        .listRowBackground(NativePalette.card)
      }
    }
  }

  private func action(_ label: String, _ action: NativeShortcutPreset.Action, _ group: String, _ policy: NativeShortcutPolicy) -> some View {
    let granted = policy.presets.contains { $0.group == group && $0.action == action }
    return Button {
      do {
        pending = NativeShortcutPreset(id: UUID(), instance: target.id, endpoint: try NativeShortcutPreset.binding(target), group: group, action: action)
      } catch { issue = NativeShortcutFailure.describe(error) }
    } label: {
      Label(label, systemImage: granted ? "checkmark.circle" : "plus.circle")
    }
    .disabled(granted)
    .accessibilityValue(granted ? "已授权" : "未授权")
  }

  private func refresh(_ id: UUID) async {
    defer { if request == id { request = nil } }
    do {
      let binding = try NativeShortcutPreset.binding(target)
      let values = try await NativeShortcutRuntime.choices(target.id, binding: binding)
      if request == id && !Task.isCancelled { groups = values }
    } catch {
      if request == id && !Task.isCancelled { issue = NativeShortcutFailure.describe(error) }
    }
  }

  private func reload() {
    do {
      policy = try NativeShortcutRuntime.policy(target.id)
      issue = nil
    } catch {
      policy = nil
      issue = NativeShortcutFailure.describe(error)
    }
  }

  private func save(_ next: NativeShortcutPolicy, replacing previous: NativeShortcutPolicy) {
    do {
      try NativeShortcutRuntime.save(next, replacing: previous, instance: target.id)
      policy = next
      issue = nil
    } catch {
      reload()
      issue = NativeShortcutFailure.describe(error)
    }
  }
}
