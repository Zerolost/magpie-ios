import SwiftUI

@MainActor
private final class NativeDiagnostics: ObservableObject {
  static let shared: NativeDiagnostics = NativeDiagnostics()
  let recorder: NativeDiagnosticsRecorder = NativeDiagnosticsRecorder()
  private let runtimeLogPoller: NativeRuntimeLogPoller = NativeRuntimeLogPoller(log: NativeRuntimeLog.shared)
  private var active: Bool = false
  @Published var enabled: Bool = false {
    didSet {
      if paused { paused = false }
      NativeRuntimeLog.shared.setEnabled(enabled)
      updateRuntimeLogPolling()
      refresh(reset: true)
    }
  }
  @Published var paused: Bool = false {
    didSet { refresh() }
  }
  @Published var sampling: NativeDiagnosticsSampling = NativeDiagnosticsSampling() {
    didSet { if enabled { refresh() } }
  }
  @Published private var preferredMetric: NativeDiagnosticsMetric = .fps
  @Published var seconds: Double = 30
  @Published var floating: Bool = false
  @Published var curve: Bool = false
  @Published var floatingCurve: Bool = false
  @Published var draggable: Bool = false
  @Published var anchor: UnitPoint = .topTrailing

  var metric: NativeDiagnosticsMetric {
    get { preferredMetric.resolved(for: sampling) }
    set { preferredMetric = newValue }
  }

  var canPlot: Bool { !NativeDiagnosticsMetric.available(sampling).isEmpty }
  var showCurve: Bool { enabled && curve && canPlot }
  var showFloatingCurve: Bool { enabled && floating && floatingCurve && canPlot }

  func setActive(_ value: Bool) {
    guard active != value else { return }
    active = value
    updateRuntimeLogPolling()
    if enabled { refresh() }
  }

  func refresh(reset: Bool = false) {
    recorder.update(running: active && enabled && !paused, sampling: sampling, reset: reset)
  }

  private func updateRuntimeLogPolling() {
    runtimeLogPoller.update(diagnosticsEnabled: enabled, appIsActive: active)
  }
}

@MainActor
struct NativeDiagnosticsView: View {
  @ObservedObject private var controls: NativeDiagnostics = .shared
  @State private var confirmingReset: Bool = false

  var body: some View {
    Form {
      Group {
        Section {
          Toggle(isOn: $controls.enabled) {
            Label("启用诊断模式", systemImage: "waveform.path.ecg")
          }
          .accessibilityIdentifier("magpie.diagnostics.enabled")
          if controls.enabled && controls.sampling.isEmpty {
            Text("请在下方选择要采集的指标。当前未运行采样。")
              .font(.footnote).foregroundStyle(.secondary)
          } else if controls.enabled {
            Button {
              controls.paused.toggle()
            } label: {
              Label(controls.paused ? "继续采样" : "暂停采样", systemImage: controls.paused ? "play.fill" : "pause.fill")
            }
            .accessibilityIdentifier("magpie.diagnostics.pause")
          }
        } footer: {
          Text("仅本次启动有效。离开前台时暂停，关闭诊断会清空记录。采样和绘图会增加耗电，也可能影响读数。")
        }
        Section {
          Toggle("帧率与帧间隔", isOn: $controls.sampling.frames)
            .accessibilityIdentifier("magpie.diagnostics.frames")
          Toggle("CPU 使用率", isOn: $controls.sampling.cpu)
          Toggle("内存与内存警告", isOn: $controls.sampling.memory)
          Toggle("系统热状态", isOn: $controls.sampling.thermal)
          Toggle("低电量模式", isOn: $controls.sampling.lowPower)
          Toggle("剩余电量", isOn: $controls.sampling.battery)
        } header: {
          Text("采集指标")
        } footer: {
          Text("更改采集指标会清空统计。只选择资源与系统指标时不启动显示链路。电量是系统估计值，更新可能延迟。")
        }
        overlaySettings
        if controls.enabled && !controls.sampling.isEmpty {
          NativeDiagnosticsDashboard(recorder: controls.recorder, controls: controls)
          Section {
            Button("重置统计", role: .destructive) { confirmingReset = true }
              .accessibilityIdentifier("magpie.diagnostics.reset")
          }
        }
        samplingSettings
        NativeDiagnosticsRuntimeLogSection()
      }
      .listRowBackground(NativePalette.card)
    }
    .magpiePage()
    .navigationTitle("诊断模式")
    .navigationBarTitleDisplayMode(.inline)
    .confirmationDialog("清空曲线和累计统计？", isPresented: $confirmingReset, titleVisibility: .visible) {
      Button("重置统计", role: .destructive) { controls.refresh(reset: true) }
      Button("取消", role: .cancel) { }
    }
  }

  private var overlaySettings: some View {
    Section {
      Toggle("显示性能曲线", isOn: $controls.curve)
        .disabled(!controls.canPlot)
        .accessibilityHint("在下方诊断信息内显示，不会开启悬浮窗")
        .accessibilityIdentifier("magpie.diagnostics.curve")
      Toggle("显示悬浮窗", isOn: $controls.floating)
        .accessibilityIdentifier("magpie.diagnostics.overlay")
      if controls.floating {
        Toggle("悬浮窗内显示曲线", isOn: $controls.floatingCurve)
          .disabled(!controls.canPlot)
          .accessibilityIdentifier("magpie.diagnostics.overlay.curve")
        Toggle("允许拖动", isOn: $controls.draggable)
          .accessibilityIdentifier("magpie.diagnostics.drag")
        Button("恢复到右上角") { controls.anchor = .topTrailing }
      }
    } header: {
      Text("显示")
    } footer: {
      if !controls.canPlot {
        Text("选择帧率、CPU、内存或剩余电量后可绘制曲线。热状态和低电量模式仅显示读数。")
      } else {
        Text("性能曲线显示在下方诊断信息中。悬浮窗可单独开启，默认不拦截触摸。允许拖动后，仅左侧手柄响应手势。")
      }
    }
  }

  private var samplingSettings: some View {
    Section {
      Picker("刷新周期", selection: $controls.sampling.intervalSeconds) {
        ForEach([0.5, 1.0, 2.0, 5.0], id: \.self) { period in Text("\(period.formatted()) 秒").tag(period) }
      }
      .accessibilityIdentifier("magpie.diagnostics.interval")
      if controls.sampling.frames {
        Picker("帧率偏好", selection: $controls.sampling.preferredFPS) {
          Text("系统自动").tag(0)
          ForEach([30, 60, 120], id: \.self) { fps in Text("\(fps) FPS").tag(fps) }
        }
        .accessibilityIdentifier("magpie.diagnostics.fps")
        Picker("慢帧统计", selection: $controls.sampling.slowThresholdMS) {
          Text("关闭").tag(0)
          ForEach([25, 34, 50, 100], id: \.self) { ms in Text("超过 \(ms) ms").tag(ms) }
        }
      }
    } header: {
      Text("采样")
    } footer: {
      Text("修改采样选项会重新统计。FPS 是主线程显示链路的回调频率，偏好值由系统调节，不能强制屏幕或网页帧率。慢帧按超过阈值的回调间隔计数，系统降频也会计入。")
    }
  }
}

@MainActor
private struct NativeDiagnosticsDashboard: View {
  private struct Report: Identifiable {
    let id: UUID = UUID()
    let text: String
  }

  @ObservedObject var recorder: NativeDiagnosticsRecorder
  @ObservedObject var controls: NativeDiagnostics
  @State private var report: Report?
  @State private var exportFailed: Bool = false

  @Environment(\.dynamicTypeSize) private var typeSize: DynamicTypeSize

  @ViewBuilder private var graph: some View {
    let history: NativeDiagnosticsHistory = recorder.history
    let metric: NativeDiagnosticsMetric = controls.metric
    Picker("曲线指标", selection: $controls.metric) {
      ForEach(NativeDiagnosticsMetric.available(history.sampling), id: \.self) { (item: NativeDiagnosticsMetric) in
        Text(item.rawValue).tag(item)
      }
    }
    .accessibilityIdentifier("magpie.diagnostics.metric")
    if controls.showCurve {
      let snapshot: NativeDiagnosticsCurveSnapshot = NativeDiagnosticsCurveSnapshot(history: history, metric: metric, seconds: controls.seconds)
      let reading: String = snapshot.latestValue.map { metric.formatted($0) } ?? "— \(metric.unit)"
      let status: String = controls.paused ? "已暂停" : history.points.isEmpty ? "等待采样" : snapshot.latestValue == nil ? "本次无读数" : "采样中"
      let value: Text = Text(verbatim: reading).font(.system(.title2, design: .rounded).weight(.semibold).monospacedDigit())
      VStack(alignment: .leading, spacing: 12) {
        ViewThatFits(in: .horizontal) {
          HStack(alignment: .firstTextBaseline) {
            value.accessibilityIdentifier("magpie.diagnostics.reading")
            Spacer()
            graphStatus(status, metric: metric)
          }
          VStack(alignment: .leading, spacing: 6) {
            value.accessibilityIdentifier("magpie.diagnostics.reading")
            graphStatus(status, metric: metric)
          }
        }
        .contentTransition(.opacity)
        .magpieMotion(value: controls.paused)
        NativeDiagnosticsCurve(snapshot: snapshot, metric: metric, compact: false)
          .id(metric)
          .transition(.opacity)
      }
      .padding(.vertical, 6)
      .magpieMotion(value: metric)
    }
    if controls.showCurve && !typeSize.isAccessibilitySize {
      rangePicker.pickerStyle(.segmented)
    } else {
      rangePicker.pickerStyle(.menu)
    }
  }

  private var rangePicker: some View {
    Picker("时间范围", selection: $controls.seconds) {
      ForEach([15.0, 30.0, 60.0, 120.0], id: \.self) { (duration: Double) in
        Text("\(duration.formatted()) 秒").tag(duration)
      }
    }
    .accessibilityIdentifier("magpie.diagnostics.range")
  }

  private func graphStatus(_ status: String, metric: NativeDiagnosticsMetric) -> some View {
    Label {
      Text(status).foregroundStyle(.secondary)
    } icon: {
      Image(systemName: controls.paused ? "pause.circle.fill" : "waveform.path.ecg")
        .foregroundStyle(metric.tint)
    }
    .font(.caption.weight(.medium))
  }

  var body: some View {
    let history: NativeDiagnosticsHistory = recorder.history
    let sampling: NativeDiagnosticsSampling = history.sampling
    Section {
      if controls.showCurve || controls.showFloatingCurve { graph }
      if let latest: NativeDiagnosticsHistory.Point = history.points.last {
        LabeledContent("采样时长", value: "\(latest.elapsedSeconds.formatted(.number.precision(.fractionLength(1)))) 秒")
        if sampling.frames {
          LabeledContent("帧率", value: NativeDiagnosticsMetric.fps.reading(latest))
          if let slow = history.totalSlow, let total = history.totalIntervals {
            LabeledContent("慢帧 / 总间隔", value: "\(slow) / \(total)")
          }
          if let longest = history.longestMS {
            LabeledContent("最长间隔", value: "\(longest.formatted(.number.precision(.fractionLength(1)))) ms")
          }
        }
        if sampling.cpu { LabeledContent("CPU", value: NativeDiagnosticsMetric.cpu.reading(latest)) }
        if sampling.memory {
          LabeledContent("内存", value: NativeDiagnosticsMetric.memory.reading(latest))
          if let warnings = history.memoryWarnings { LabeledContent("内存警告", value: "\(warnings) 次") }
        }
        if let thermal = latest.thermal { LabeledContent("系统热状态", value: thermal.rawValue) }
        if let lowPower = latest.lowPower { LabeledContent("低电量模式", value: lowPower ? "开启" : "关闭") }
        if sampling.battery { LabeledContent("剩余电量", value: NativeDiagnosticsMetric.battery.reading(latest, compact: true)) }
      } else if !controls.showCurve {
        Label(controls.paused ? "已暂停，继续后开始采样" : "等待首次采样", systemImage: controls.paused ? "pause.circle" : "clock")
          .foregroundStyle(.secondary)
          .accessibilityIdentifier("magpie.diagnostics.waiting")
      }
    } header: {
      Text(controls.paused ? "诊断信息 · 已暂停" : "诊断信息")
    } footer: {
      VStack(alignment: .leading, spacing: 4) {
        if controls.showCurve || controls.showFloatingCurve {
          Text("横轴仅计算采样时间，缺失读数处断开。最低与最高值仅统计所选时段。")
        }
        Text("CPU 以单核为 100%，多核可超过 100%。内存为进程物理占用估计值。两项均不含独立的网页内容进程。读数不可用时显示 —。")
      }
    }
    .monospacedDigit()
    if !history.points.isEmpty {
      Section {
        Button {
          do { report = Report(text: try history.export()) } catch { exportFailed = true }
        } label: {
          Label("分享脱敏报告", systemImage: "square.and.arrow.up")
        }
        .accessibilityIdentifier("magpie.diagnostics.export")
        .magpieSheet(item: $report) { report in NativeActivitySheet(items: [report.text]) }
        .alert("报告生成失败", isPresented: $exportFailed) { Button("好", role: .cancel) { } }
      } footer: {
        Text("JSON 文本只包含采样选项、累计统计和最近两分钟的性能与系统状态。无设备标识、绝对时间、请求或日志。")
      }
    }
  }
}

@MainActor
private struct NativeDiagnosticsRuntimeLogSection: View {
  @ObservedObject private var log: NativeRuntimeLog = .shared

  var body: some View {
    Section {
      NavigationLink {
        NativeRuntimeLogView()
      } label: {
        HStack(spacing: 12) {
          VStack(alignment: .leading, spacing: 5) {
            Label("运行日志", systemImage: "text.alignleft")
              .font(.body.weight(.medium))
            Text(log.isEnabled ? "自动更新 · 本次运行保留" : "启用诊断模式后开始记录")
              .font(.caption)
              .foregroundStyle(.secondary)
          }
          Spacer(minLength: 8)
          VStack(alignment: .trailing, spacing: 4) {
            Text("\(log.retainedCount) / \(log.maximumCount)")
              .font(.subheadline.monospacedDigit())
              .foregroundStyle(.secondary)
            if log.overwrittenEventCount > 0 {
              Text("已覆盖 \(log.overwrittenEventCount)")
                .font(.caption2)
                .foregroundStyle(.orange)
            }
          }
        }
        .contentShape(Rectangle())
      }
      .accessibilityIdentifier("magpie.diagnostics.log.open")
    } header: {
      Text("运行日志")
        .accessibilityIdentifier("magpie.diagnostics.log.header")
    } footer: {
      Text("仅保留本次运行的结构化阶段结果；不含请求正文、地址、路径、令牌、用户内容或原始错误。")
    }
  }
}

@MainActor
struct NativeDiagnosticsOverlay: View {
  @Environment(\.scenePhase) private var phase: ScenePhase
  @ObservedObject private var controls: NativeDiagnostics = .shared

  var body: some View {
    ZStack {
      Color.clear.frame(width: 0, height: 0).allowsHitTesting(false).accessibilityHidden(true)
      if controls.enabled && !controls.sampling.isEmpty && controls.floating && phase == .active {
        NativeDiagnosticsPanel(controls: controls)
          .allowsHitTesting(controls.draggable)
      }
    }
    .onAppear { controls.setActive(phase == .active) }
    .magpieOnChange(of: phase) { _, value in controls.setActive(value == .active) }
    .onDisappear { controls.setActive(false) }
  }
}

@MainActor
private struct NativeDiagnosticsPanel: View {
  @ObservedObject var controls: NativeDiagnostics
  @GestureState private var drag: CGSize = .zero
  @Environment(\.accessibilityReduceTransparency) private var solid: Bool

  var body: some View {
    GeometryReader { proxy in
      let insets: EdgeInsets = proxy.safeAreaInsets
      let available: CGFloat = max(0, proxy.size.width - insets.leading - insets.trailing - 24)
      let sample: NativeDiagnosticsSampling = controls.sampling
      let twoLines: Bool = (sample.frames || sample.memory || sample.cpu) && (sample.lowPower || sample.thermal || sample.battery)
      let width: CGFloat = min(available, controls.draggable ? 232 : 198)
      let height: CGFloat = (twoLines ? 54 : 44) + (controls.showFloatingCurve ? 30 : 0)
      let room: CGSize = CGSize(
        width: available - width,
        height: max(0, proxy.size.height - insets.top - insets.bottom - 136 - height)
      )
      let shift: CGPoint = CGPoint(
        x: min(room.width, max(0, controls.anchor.x * room.width + drag.width)),
        y: min(room.height, max(0, controls.anchor.y * room.height + drag.height))
      )
      HStack(spacing: 0) {
        if controls.draggable {
          Image(systemName: "arrow.up.and.down.and.arrow.left.and.right")
            .font(.body.weight(.medium))
            .foregroundStyle(.secondary)
            .frame(width: 44, height: 44)
            .contentShape(Rectangle())
            .gesture(move(in: room))
            .accessibilityLabel("移动诊断悬浮窗")
            .accessibilityHint("轻点两下可切换上下位置")
            .accessibilityAction { controls.anchor.y = controls.anchor.y < 0.5 ? 1 : 0 }
        }
        NativeDiagnosticsReadout(recorder: controls.recorder, controls: controls)
          .padding(.trailing, 10)
          .padding(.leading, controls.draggable ? 0 : 10)
          .allowsHitTesting(false)
      }
      .frame(width: width, height: height)
      .background { backdrop.allowsHitTesting(false) }
      .offset(x: insets.leading + 12 + shift.x, y: insets.top + 56 + shift.y)
    }
  }

  @ViewBuilder private var backdrop: some View {
    let shape: RoundedRectangle = RoundedRectangle(cornerRadius: 18, style: .continuous)
    if solid {
      shape.fill(NativePalette.card).shadow(color: .black.opacity(0.15), radius: 6)
    } else if #available(iOS 26.0, *) {
      Color.clear.glassEffect(.regular, in: shape)
    } else {
      shape.fill(.regularMaterial).shadow(color: .black.opacity(0.12), radius: 6)
    }
  }

  private func move(in room: CGSize) -> some Gesture {
    DragGesture(minimumDistance: 2, coordinateSpace: .global)
      .updating($drag) { value, state, _ in state = value.translation }
      .onEnded { value in
        let x: CGFloat = controls.anchor.x + value.translation.width / max(room.width, 1)
        let y: CGFloat = controls.anchor.y + value.translation.height / max(room.height, 1)
        controls.anchor = UnitPoint(x: min(1, max(0, x)), y: min(1, max(0, y)))
      }
  }
}

@MainActor
private struct NativeDiagnosticsReadout: View {
  @ObservedObject var recorder: NativeDiagnosticsRecorder
  @ObservedObject var controls: NativeDiagnostics

  var body: some View {
    let sampling: NativeDiagnosticsSampling = recorder.history.sampling
    let latest: NativeDiagnosticsHistory.Point? = recorder.history.points.last
    VStack(spacing: 2) {
      HStack(spacing: 3) {
        if controls.paused { Image(systemName: "pause.fill").accessibilityLabel("暂停") }
        VStack(spacing: 2) {
          HStack(spacing: 6) {
            if sampling.frames { Text(NativeDiagnosticsMetric.fps.reading(latest, compact: true)) }
            if sampling.cpu { Text("CPU \(NativeDiagnosticsMetric.cpu.reading(latest, compact: true))") }
            if sampling.memory { Text(NativeDiagnosticsMetric.memory.reading(latest, compact: true)) }
          }
          .fontWeight(.semibold)
          HStack(spacing: 6) {
            if sampling.thermal { Text("热 \(latest?.thermal?.rawValue ?? "—")") }
            if sampling.lowPower { Text("低电量 \(latest?.lowPower.map { $0 ? "开" : "关" } ?? "—")") }
            if sampling.battery { Text("电量 \(NativeDiagnosticsMetric.battery.reading(latest, compact: true))") }
          }
        }
      }
      if controls.showFloatingCurve {
        let metric: NativeDiagnosticsMetric = controls.metric
        let snapshot: NativeDiagnosticsCurveSnapshot = NativeDiagnosticsCurveSnapshot(history: recorder.history, metric: metric, seconds: controls.seconds)
        HStack(spacing: 4) {
          Text(metric.rawValue).foregroundStyle(.primary)
          NativeDiagnosticsCurve(snapshot: snapshot, metric: metric, compact: true)
          Text(snapshot.latestValue.map { metric.formatted($0, compact: true) } ?? "— \(metric.unit)")
            .font(.caption.weight(.medium))
            .layoutPriority(1)
            .accessibilityHidden(true)
        }
        .frame(height: 28)
      }
    }
    .font(.caption)
    .dynamicTypeSize(...DynamicTypeSize.large)
    .monospacedDigit()
    .lineLimit(1)
    .minimumScaleFactor(0.7)
    .frame(maxWidth: .infinity)
    .accessibilityElement(children: .combine)
    .accessibilityIdentifier("magpie.diagnostics.readout")
  }
}
