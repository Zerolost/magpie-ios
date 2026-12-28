import SwiftUI

@MainActor
struct NativeRequestTimelineSection: View {
  @ObservedObject var model: NativeHostModel
  @EnvironmentObject private var collection: NativeRequestCollection

  var body: some View {
    Section {
      NavigationLink {
        NativeRequestTimeline(model: model)
      } label: {
        VStack(alignment: .leading, spacing: 5) {
          Label("请求时间线", systemImage: "clock.arrow.circlepath")
          if !collection.issues.isEmpty || collection.storageError != nil {
            Label("部分数据未更新，查看详情", systemImage: "exclamationmark.triangle")
              .font(.footnote)
              .foregroundStyle(.orange)
          } else if let stats = collection.snapshot?.statistics, Calendar.current.isDateInToday(stats.updatedAt) {
            Text("本机与 \(model.remoteConnections.count) 个远程实例 · 今日已采集 \(stats.total.calls) 条")
              .font(.footnote)
              .foregroundStyle(.secondary)
              .contentTransition(.opacity)
          }
        }
      }
      .accessibilityIdentifier("magpie.requests.open")
    }
    .listRowBackground(NativePalette.card)
  }
}

@MainActor
private struct NativeRequestTimeline: View {
  @ObservedObject var model: NativeHostModel
  @EnvironmentObject private var collection: NativeRequestCollection
  @State private var scope: String?
  @State private var confirmingClear = false
  @State private var limit = 50

  private var targets: [NativeRequestTarget] { NativeRequestTarget.all(model) }
  private var selected: NativeRequestTarget? { targets.first { $0.id == scope } }

  private var controls: some View {
    Section {
      Picker("实例", selection: $scope) {
        Text("全部实例").tag(String?.none)
        ForEach(targets) { target in Text(target.name).tag(Optional(target.id)) }
      }
      .accessibilityIdentifier("magpie.requests.scope")
      if let selected {
        Toggle("在前台持续采集", isOn: Binding(
          get: { collection.enabled.contains(selected.id) },
          set: { collection.setEnabled($0, for: selected.id) }
        ))
        .disabled(model.isUITest || collection.busy)
        .accessibilityIdentifier("magpie.requests.collect")
      }
      Button {
        collection.refresh(scope)
      } label: {
        Label(collection.busy ? "正在更新" : (scope == nil ? "刷新全部实例" : "刷新此实例"), systemImage: "arrow.clockwise")
      }
      .disabled(model.isUITest || collection.busy)
      .accessibilityIdentifier("magpie.requests.refresh")
      ForEach(targets.filter { scope == nil || scope == $0.id }) { target in
        VStack(alignment: .leading, spacing: 6) {
          Label(target.name, systemImage: collection.enabled.contains(target.id) ? "dot.radiowaves.left.and.right" : "clock")
          if let issue = collection.issues[target.id] {
            Label(issue, systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
          } else if let date = collection.checked[target.id] {
            Text("上次更新 \(date.formatted(date: .abbreviated, time: .standard))").foregroundStyle(.secondary)
          } else {
            Text("尚未刷新").foregroundStyle(.secondary)
          }
        }
        .font(.footnote)
      }
      if let error = collection.storageError {
        Label(error, systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
      }
    } header: {
      Text("采集范围")
    } footer: {
      Text("使用 Web 管理权限读取近期阶段和最近 200 条用量摘要。选择单个实例可开启每 30 秒采集，进入后台即暂停。")
    }
    .listRowBackground(NativePalette.card)
  }

  var body: some View {
    let names = Dictionary(targets.map { ($0.id, $0.name) }, uniquingKeysWith: { first, _ in first })
    let entries = (collection.snapshot?.entries ?? []).filter { names[$0.instance] != nil && (scope == nil || scope == $0.instance) }
    List {
      controls
      if let selected {
        Section {
          Button("清除此实例的历史", role: .destructive) { confirmingClear = true }
            .disabled(entries.isEmpty || collection.busy)
            .accessibilityIdentifier("magpie.requests.clear")
            .confirmationDialog("清除“\(selected.name)”的请求历史？", isPresented: $confirmingClear, titleVisibility: .visible) {
              Button("清除本机记录", role: .destructive) { collection.clear(selected.id) }
              Button("取消", role: .cancel) { }
            } message: {
              Text("此操作不可撤销。服务器上的数据不受影响，后续只采集新的请求。")
            }
        }
        .listRowBackground(NativePalette.card)
      }
      Section {
        if entries.isEmpty {
          if collection.busy {
            ProgressView("正在读取请求")
          } else {
            NativeUnavailableView("暂无请求", systemImage: "clock", description: Text("点按刷新，读取所选实例的近期记录。"))
          }
        }
        ForEach(entries.prefix(limit)) { row in
          DisclosureGroup {
            NativeRequestDetail(row: row)
          } label: {
            VStack(alignment: .leading, spacing: 4) {
              Text(row.model).font(.headline)
              Text("\(names[row.instance] ?? "") · \(row.time.formatted(date: .abbreviated, time: .standard))")
                .foregroundStyle(.secondary)
                .font(.caption.monospacedDigit())
              Label(row.title, systemImage: row.symbol)
                .foregroundStyle(row.failed ? Color.red : Color.secondary)
                .font(.subheadline)
            }
            .padding(.vertical, 4)
            .accessibilityElement(children: .combine)
          }
          .accessibilityIdentifier("magpie.requests.entry")
        }
        if entries.count > limit {
          Button("显示更多") { limit += 50 }
        }
      } header: {
        Text("已采集 \(entries.count) 条 · 最新优先")
      } footer: {
        Text("脱敏历史在本机保留最多 30 天。每个实例最多 \(NativeRequestHistory.perInstance) 条，合计最多 \(NativeRequestHistory.capacity) 条。仅有结果的请求标为“仅有摘要”。")
      }
      .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .navigationTitle("请求时间线")
    .navigationBarTitleDisplayMode(.inline)
    .magpieMotion(value: scope)
    .magpieMotion(value: collection.busy)
    .magpieOnChange(of: scope) { _, _ in limit = 50 }
    .magpieOnChange(of: targets.map(\.id)) { _, ids in
      if let scope, !ids.contains(scope) { self.scope = nil }
    }
  }
}

private struct NativeRequestDetail: View {
  let row: NativeRequestEntry

  var body: some View {
    VStack(alignment: .leading, spacing: 9) {
      if row.summary {
        Text("仅有摘要，实例没有提供完整的尝试过程。")
          .foregroundStyle(.secondary)
      } else if !row.state.finished {
        Text("采集时\(row.state.rawValue)，刷新后可查看最新进度。")
          .foregroundStyle(.secondary)
      }
      if let failure = row.failure {
        Label(failure.rawValue, systemImage: "exclamationmark.triangle")
          .foregroundStyle(.orange)
      }
      if let value = row.queued { LabeledContent("排队耗时", value: "\(value) ms") }
      if row.retries > 0 {
        LabeledContent("重试", value: "\(row.retries) 次")
        if !row.summary {
          LabeledContent("其中切换目标（Fallback）", value: "\(row.fallbacks) 次")
        }
      }
      ForEach(row.attempts.indices, id: \.self) { index in
        let attempt = row.attempts[index]
        VStack(alignment: .leading, spacing: 3) {
          Label("\(index + 1) · \(attempt.model)", systemImage: attempt.switched ? "arrow.triangle.branch" : "arrow.right.circle")
          Text(attemptLabel(attempt, index: index))
            .font(.caption.monospacedDigit())
            .foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
      }
      if !row.summary && row.retries >= row.attempts.count && !row.attempts.isEmpty {
        Text("仅展示前 \(row.attempts.count) 次尝试。")
          .foregroundStyle(.secondary)
      }
      if let value = row.sent { LabeledContent("发送完成", value: "+\(value) ms") }
      if let value = row.ttft { LabeledContent("首个内容（TTFT）", value: "+\(value) ms") }
      if let value = row.firstText { LabeledContent("首字", value: "+\(value) ms") }
      if let value = row.ms { LabeledContent("总耗时", value: "\(value) ms") }
      if row.input + row.output > 0 { LabeledContent("输入 / 输出", value: "\(row.input) / \(row.output) tokens") }
    }
    .font(.subheadline.monospacedDigit())
    .padding(.vertical, 6)
  }

  private func attemptLabel(_ item: NativeRequestEntry.Attempt, index: Int) -> String {
    var parts = [index == 0 ? "首次请求" : (item.switched ? "切换目标" : "重试")]
    if !item.done { parts.append("采集时进行中") }
    if let status = item.status { parts.append("HTTP \(status)") }
    if let cause = item.failure { parts.append(cause.rawValue) }
    if let ms = item.ms { parts.append("\(ms) ms") }
    if let ms = item.firstText { parts.append("首字 \(ms) ms") }
    return parts.joined(separator: " · ")
  }
}
