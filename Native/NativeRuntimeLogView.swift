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

  private var matchingEvents: [NativeRuntimeLog.Event] {
    log.filteredEvents(sourceEvents, query: searchText, level: selectedLevel, stage: selectedStage)
  }

  private var newestFirstEvents: [NativeRuntimeLog.Event] {
    Array(matchingEvents.reversed())
  }

  var body: some View {
    List {
      Section {
        HStack(spacing: 12) {
          Label(frozenEvents == nil ? "实时记录" : "显示已暂停", systemImage: frozenEvents == nil ? "dot.radiowaves.left.and.right" : "pause.circle")
            .font(.subheadline.weight(.medium))
          Spacer()
          Text("\(matchingEvents.count) / \(sourceEvents.count) 条")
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
        .disabled(sourceEvents.isEmpty && frozenEvents == nil)
        .accessibilityIdentifier("magpie.diagnostics.log.pause")
        HStack(spacing: 10) {
          levelFilter
          stageFilter
        }
        .buttonStyle(.borderless)
        .accessibilityIdentifier("magpie.diagnostics.log.filters")
        LabeledContent("保留记录", value: "\(sourceEvents.count) / \(log.maximumCount)")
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
        Text("列表只暂停显示，诊断采集仍会继续。最多保留最近 \(log.maximumCount) 条；关闭诊断模式会清空记录。")
      }

      Section {
        if newestFirstEvents.isEmpty {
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
          ForEach(newestFirstEvents) { event in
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
    }
    .listStyle(.insetGrouped)
    .navigationTitle("运行日志")
    .navigationBarTitleDisplayMode(.inline)
    .searchable(text: $searchText, prompt: "搜索阶段、结果或 HTTP 状态")
    .toolbar {
      ToolbarItemGroup(placement: .navigationBarTrailing) {
        Menu {
          ShareLink(item: log.export(events: sourceEvents)) {
            Label("导出全部保留记录", systemImage: "square.and.arrow.up")
          }
          .accessibilityIdentifier("magpie.diagnostics.log.export")
          ShareLink(item: log.export(events: matchingEvents)) {
            Label("导出当前筛选结果", systemImage: "line.3.horizontal.decrease.circle")
          }
          .accessibilityIdentifier("magpie.diagnostics.log.export.filtered")
        } label: {
          Image(systemName: "square.and.arrow.up")
        }
        .accessibilityLabel("导出运行日志")
        .accessibilityIdentifier("magpie.diagnostics.log.export.menu")
        Button {
          confirmingClear = true
        } label: {
          Image(systemName: "trash")
        }
        .accessibilityLabel("清空运行日志")
        .accessibilityIdentifier("magpie.diagnostics.log.clear")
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
    .sheet(item: $selectedEvent) { event in
      NativeRuntimeLogEventDetail(event: event)
        .presentationDetents([.medium, .large])
    }
    .magpieOnChange(of: log.revision) { _, _ in
      if !log.isEnabled {
        frozenEvents = nil
        frozenOverwriteCount = 0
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
        Text(event.outcome.title)
          .font(.footnote)
          .foregroundStyle(levelColor)
        HStack(spacing: 10) {
          if let status = event.status {
            Text("HTTP \(status)")
          }
          if let durationMS = event.durationMS {
            Text("\(durationMS) ms")
          }
          if let attempt = event.attempt {
            Text("第\(attempt)次")
          }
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
          if let durationMS = event.durationMS { LabeledContent("耗时", value: "\(durationMS) ms") }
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
          Text("摘要仅由预定义的阶段、来源、结果、时间、HTTP 状态、耗时、尝试次数和字节数组成。")
        }
      }
      .navigationTitle("事件详情")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .confirmationAction) {
          Button("完成") { dismiss() }
        }
      }
      .alert("已复制脱敏摘要", isPresented: $copied) {
        Button("好", role: .cancel) { }
      }
    }
  }
}
