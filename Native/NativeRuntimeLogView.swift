import SwiftUI
import UIKit

@MainActor
struct NativeRuntimeLogView: View {
  @ObservedObject private var log: NativeRuntimeLog = .shared
  @State private var searchText: String = ""
  @State private var selectedLevel: NativeRuntimeLog.Level?
  @State private var selectedStage: NativeRuntimeLog.Stage?
  @State private var frozenEvents: [NativeRuntimeLog.Event]?
  @State private var frozenOverwriteCount: Int = 0
  @State private var selectedEvent: NativeRuntimeLog.Event?
  @State private var confirmingClear: Bool = false

  private var sourceEvents: [NativeRuntimeLog.Event] {
    frozenEvents ?? log.events
  }

  private var sourceOverwriteCount: Int {
    frozenEvents == nil ? log.overwrittenEventCount : frozenOverwriteCount
  }

  @State private var sharedText: RuntimeLogShare?

  var body: some View {
    let snapshot: [NativeRuntimeLog.Event] = sourceEvents
    let matches: [NativeRuntimeLog.Event] = log.filteredEvents(snapshot, query: searchText, level: selectedLevel, stage: selectedStage)
    let newest: ReversedCollection<[NativeRuntimeLog.Event]> = matches.reversed()
    return List {
      Section {
        HStack(spacing: 12) {
          Label(log.isEnabled ? (frozenEvents == nil ? "实时记录" : "显示已暂停") : "未启用诊断", systemImage: log.isEnabled && frozenEvents == nil ? "dot.radiowaves.left.and.right" : "pause.circle")
            .font(.subheadline.weight(.medium))
            .contentTransition(.opacity)
            .magpieMotion(value: frozenEvents == nil)
          Spacer()
          Text("\(matches.count) / \(snapshot.count) 条")
            .font(.caption.monospacedDigit())
            .foregroundStyle(.secondary)
        }
        Button {
          if frozenEvents == nil {
            frozenEvents = log.events
            frozenOverwriteCount = log.overwrittenEventCount
          } else {
            frozenEvents = nil
            frozenOverwriteCount = 0
          }
        } label: {
          Label(frozenEvents == nil ? "暂停列表更新" : "恢复实时更新", systemImage: frozenEvents == nil ? "pause.fill" : "arrow.clockwise")
        }
        .disabled(snapshot.isEmpty && frozenEvents == nil)
        .accessibilityIdentifier("magpie.diagnostics.log.pause")
        HStack(spacing: 10) {
          levelFilter
          stageFilter
        }
        .buttonStyle(.borderless)
        .accessibilityIdentifier("magpie.diagnostics.log.filters")
        LabeledContent("保留记录", value: "\(snapshot.count) / \(log.maximumCount)")
          .font(.caption)
          .monospacedDigit()
        if sourceOverwriteCount > 0 {
          Label("缓存已覆盖 \(sourceOverwriteCount) 条旧记录", systemImage: "exclamationmark.triangle")
            .font(.caption)
            .foregroundStyle(.orange)
            .accessibilityIdentifier("magpie.diagnostics.log.overflow")
        }
      } header: {
        Text("日志概览")
      } footer: {
        Text("列表只暂停显示，诊断采集仍会继续。最多保留最近 \(log.maximumCount) 条。关闭诊断模式会清空记录。")
      }
      .listRowBackground(NativePalette.card)

      Section {
        if newest.isEmpty {
          VStack(spacing: 8) {
            Label(searchText.isEmpty && selectedLevel == nil && selectedStage == nil ? "暂无运行事件" : "没有匹配的事件", systemImage: "text.magnifyingglass")
              .font(.subheadline.weight(.medium))
            Text(log.isEnabled ? "稍后产生的结构化事件会自动显示。" : "启用诊断模式后开始收集。")
              .font(.footnote)
              .foregroundStyle(.secondary)
              .multilineTextAlignment(.center)
          }
          .frame(maxWidth: .infinity)
          .padding(.vertical, 20)
          .accessibilityIdentifier("magpie.diagnostics.log.empty")
        } else {
          ForEach(newest) { event in
            Button {
              selectedEvent = event
            } label: {
              NativeRuntimeLogRow(event: event)
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("magpie.diagnostics.log.entry")
            .accessibilityLabel(event.copyText)
            .accessibilityHint("轻点查看脱敏事件详情")
          }
        }
      } header: {
        HStack {
          Text("事件")
          Spacer()
          Text("最新优先")
            .font(.caption)
            .foregroundStyle(.secondary)
        }
        .accessibilityIdentifier("magpie.diagnostics.log.header")
      }
      .listRowBackground(NativePalette.card)
    }
    .listStyle(.insetGrouped)
    .magpiePage()
    .navigationTitle("运行日志")
    .magpieToolbarTitle("运行日志", page: .runtimeLog)
    .navigationBarTitleDisplayMode(.inline)
    .searchable(text: $searchText, prompt: "搜索请求编号、阶段或 HTTP 状态")
    .toolbar {
      ToolbarItemGroup(placement: .navigationBarTrailing) {
        Menu {
          Button { sharedText = RuntimeLogShare(text: log.export(events: snapshot)) } label: {
            Label("导出全部保留记录", systemImage: "square.and.arrow.up")
          }
          .accessibilityIdentifier("magpie.diagnostics.log.export")
          Button { sharedText = RuntimeLogShare(text: log.export(events: matches)) } label: {
            Label("导出当前筛选结果", systemImage: "line.3.horizontal.decrease.circle")
          }
          .accessibilityIdentifier("magpie.diagnostics.log.export.filtered")
        } label: {
          Image(systemName: "square.and.arrow.up")
        }
        .accessibilityLabel("导出运行日志")
        .accessibilityIdentifier("magpie.diagnostics.log.export.menu")
        .magpieToolbarEntrance(pair: .trailingExport, page: .runtimeLog)
        Button {
          confirmingClear = true
        } label: {
          Image(systemName: "trash")
        }
        .accessibilityLabel("清空运行日志")
        .accessibilityIdentifier("magpie.diagnostics.log.clear")
        .magpieToolbarEntrance(pair: .trailingClear, page: .runtimeLog)
      }
    }
    .confirmationDialog("清空本次运行日志？", isPresented: $confirmingClear, titleVisibility: .visible) {
      Button("清空日志", role: .destructive) {
        log.clear()
        if frozenEvents != nil {
          frozenEvents = []
          frozenOverwriteCount = 0
        }
      }
      Button("取消", role: .cancel) { }
    } message: {
      Text("此操作不可撤销。新的事件仍会按诊断设置继续收集。")
    }
    .magpieSheet(item: $sharedText) { item in
      RuntimeLogShareSheet(text: item.text)
    }
    .magpieSheet(item: $selectedEvent) { event in
      NativeRuntimeLogEventDetail(event: event) { trace in
        selectedLevel = nil
        selectedStage = nil
        searchText = "#\(trace)"
        selectedEvent = nil
      }
        .presentationDetents([.medium, .large])
    }
    .magpieOnChange(of: log.revision) { _, _ in
      if !log.isEnabled {
        frozenEvents = nil
        frozenOverwriteCount = 0
        selectedEvent = nil
        sharedText = nil
      }
    }
  }

  private var levelFilter: some View {
    Menu {
      Button { selectedLevel = nil } label: {
        if selectedLevel == nil { Label("全部级别", systemImage: "checkmark") } else { Text("全部级别") }
      }
      ForEach(NativeRuntimeLog.Level.allCases, id: \.self) { level in
        Button { selectedLevel = level } label: {
          if selectedLevel == level { Label(level.title, systemImage: "checkmark") } else { Text(level.title) }
        }
      }
    } label: {
      Label(selectedLevel?.title ?? "全部级别", systemImage: "line.3.horizontal.decrease.circle")
    }
    .accessibilityIdentifier("magpie.diagnostics.log.level")
  }

  private var stageFilter: some View {
    Menu {
      Button { selectedStage = nil } label: {
        if selectedStage == nil { Label("所有阶段", systemImage: "checkmark") } else { Text("所有阶段") }
      }
      ForEach(NativeRuntimeLog.Stage.allCases, id: \.self) { stage in
        Button { selectedStage = stage } label: {
          if selectedStage == stage { Label(stage.title, systemImage: "checkmark") } else { Text(stage.title) }
        }
      }
    } label: {
      Label(selectedStage?.title ?? "所有阶段", systemImage: "square.stack.3d.up")
    }
    .accessibilityIdentifier("magpie.diagnostics.log.stage")
  }
}

@MainActor
private struct NativeRuntimeLogRow: View {
  let event: NativeRuntimeLog.Event

  private var levelColor: Color {
    switch event.level {
    case .info: return .secondary
    case .warning: return .orange
    case .error: return .red
    }
  }

  var body: some View {
    HStack(alignment: .top, spacing: 12) {
      Circle()
        .fill(levelColor)
        .frame(width: 8, height: 8)
        .padding(.top, 6)
      VStack(alignment: .leading, spacing: 5) {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
          Text(event.stage.title)
            .font(.subheadline.weight(.medium))
            .foregroundStyle(.primary)
          if let source = event.source {
            Text(source.title)
              .font(.caption.weight(.medium))
              .foregroundStyle(.secondary)
          }
          Text(event.level.title)
            .font(.caption.weight(.medium))
            .foregroundStyle(levelColor)
          Spacer(minLength: 4)
          Text(event.time, format: .dateTime.hour().minute().second())
            .font(.caption.monospacedDigit())
            .foregroundStyle(.secondary)
        }
        let requestLabel: String = event.requestLabel
        if !requestLabel.isEmpty {
          Text(requestLabel)
            .font(.caption.monospacedDigit())
            .foregroundStyle(.secondary)
        }
        Text([event.outcome.title, event.failurePoint?.title].compactMap { $0 }.joined(separator: " · "))
          .font(.footnote)
          .foregroundStyle(levelColor)
        HStack(spacing: 10) {
          if let status = event.status {
            Text("HTTP \(status)")
          }
          if let duration = event.durationText { Text(duration) }
          if let attempt = event.attempt {
            Text("第\(attempt)次")
          }
        }
        .font(.caption.monospacedDigit())
        .foregroundStyle(.secondary)
        HStack(spacing: 10) {
          if let requestBytes = event.requestBytes {
            Text("请求 \(requestBytes) B")
          }
          if let responseBytes = event.responseBytes {
            Text("响应 \(responseBytes) B")
          }
        }
        .font(.caption.monospacedDigit())
        .foregroundStyle(.secondary)
      }
      Image(systemName: "chevron.right")
        .font(.caption.weight(.semibold))
        .foregroundStyle(.tertiary)
        .padding(.top, 3)
    }
    .padding(.vertical, 4)
    .contentShape(Rectangle())
  }
}

@MainActor
private struct NativeRuntimeLogEventDetail: View {
  @Environment(\.dismiss) private var dismiss
  @State private var copied: Bool = false
  let event: NativeRuntimeLog.Event
  let showTrace: (UInt64) -> Void

  private var levelColor: Color {
    switch event.level {
    case .info: return .secondary
    case .warning: return .orange
    case .error: return .red
    }
  }

  var body: some View {
    NavigationStack {
      Form {
        Section("结果") {
          LabeledContent("级别") {
            Text(event.level.title).foregroundStyle(levelColor)
          }
          LabeledContent("阶段", value: event.stage.title)
          if let source = event.source { LabeledContent("来源", value: source.title) }
          LabeledContent("结果", value: event.outcome.title)
          LabeledContent("时间", value: event.time.formatted(.dateTime.year().month().day().hour().minute().second()))
          if let status = event.status { LabeledContent("HTTP 状态", value: String(status)) }
          if let duration = event.durationText { LabeledContent("耗时", value: duration) }
          if let point = event.failurePoint { LabeledContent("失败位置", value: point.title) }
        }
        .listRowBackground(NativePalette.card)
        if event.requestBytes != nil || event.responseBytes != nil || event.traceID != nil || event.attempt != nil {
          requestDetails
        }
        Section {
          Button {
            UIPasteboard.general.string = event.copyText
            copied = true
          } label: {
            Label("复制脱敏摘要", systemImage: "doc.on.doc")
          }
          .accessibilityIdentifier("magpie.diagnostics.log.copy")
          ShareLink(item: NativeRuntimeLog.shared.export(events: [event])) {
            Label("分享此事件", systemImage: "square.and.arrow.up")
          }
        } footer: {
          Text("摘要只含分类和计数，不含网址、请求头、正文或密钥。")
        }
        .listRowBackground(NativePalette.card)
      }
      .magpiePage()
      .navigationTitle("事件详情")
      .magpieToolbarTitle("事件详情", page: .sheet)
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .confirmationAction) {
          Button("完成") { dismiss() }
            .magpieToolbarEntrance(pair: .trailingConfirm, page: .sheet)
        }
      }
      .alert("已复制脱敏摘要", isPresented: $copied) {
        Button("好", role: .cancel) { }
      }
    }
  }

  private var requestDetails: some View {
    Section {
      if let trace = event.traceID {
        Button { showTrace(trace) } label: {
          LabeledContent("查看同一请求", value: "#\(trace)")
        }
        .accessibilityIdentifier("magpie.diagnostics.log.trace")
      }
      if let method = event.method { LabeledContent("请求方式", value: method.title) }
      if let endpoint = event.endpoint { LabeledContent("接口类型", value: endpoint.title) }
      if let attempt = event.attempt, attempt > 0 { LabeledContent("尝试次数", value: String(attempt)) }
      if event.status == nil && event.stage != .pluginStorage {
        LabeledContent("HTTP 状态", value: "未取得")
      }
      if let bytes = event.requestBytes { LabeledContent("请求正文", value: "\(bytes) B") }
      if let bytes = event.sentBytes { LabeledContent("传输层已读取", value: "\(bytes) B") }
      if let bytes = event.responseBytes { LabeledContent("已读响应正文", value: "\(bytes) B") }
    } header: {
      Text("请求明细")
    } footer: {
      Text("请求大小按当前阶段的正文计算，不含请求头。传输层读取字节数不代表服务器已收到。未取得 HTTP 状态时，读取 0 字节不能证明上游返回了空正文。")
    }
    .listRowBackground(NativePalette.card)
  }
}

private struct RuntimeLogShare: Identifiable {
  let id: UUID = UUID()
  let text: String
}

private struct RuntimeLogShareSheet: UIViewControllerRepresentable {
  let text: String
  func makeUIViewController(context: Context) -> UIActivityViewController {
    UIActivityViewController(activityItems: [text], applicationActivities: nil)
  }
  func updateUIViewController(_ controller: UIActivityViewController, context: Context) {}
}
