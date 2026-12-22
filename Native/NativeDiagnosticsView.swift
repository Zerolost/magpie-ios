import SwiftUI

@MainActor
private final class NativeDiagnostics: ObservableObject {
  static let shared: NativeDiagnostics = NativeDiagnostics()
  let recorder: NativeDiagnosticsRecorder = NativeDiagnosticsRecorder()
  private var active: Bool = false
  @Published var enabled: Bool = false {
    didSet {
      if paused { paused = false }
      NativeRuntimeLog.shared.setEnabled(enabled)
      refresh(reset: true)
    }
  }
  @Published var paused: Bool = false {
    didSet { refresh() }
  }
  @Published var sampling: NativeDiagnosticsSampling = NativeDiagnosticsSampling() {
    didSet {
      let choices: [NativeDiagnosticsMetric] = NativeDiagnosticsMetric.available(sampling)
      if let first = choices.first, !choices.contains(metric) { metric = first }
      if enabled { refresh() }
    }
  }
  @Published var metric: NativeDiagnosticsMetric = .fps
  @Published var seconds: Double = 30
  @Published var floating: Bool = false
  @Published var curve: Bool = false
  @Published var draggable: Bool = false
  var showCurve: Bool { curve && NativeDiagnosticsMetric.available(sampling).contains(metric) }
  @Published var anchor: UnitPoint = .topTrailing

  func setActive(_ value: Bool) {
    guard active != value else { return }
    active = value
    if enabled { refresh() }
  }

  func refresh(reset: Bool = false) {
    recorder.update(running: active && enabled && !paused, sampling: sampling, reset: reset)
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
        samplingSettings
        NativeDiagnosticsRuntimeLogSection()
        if controls.enabled && !controls.sampling.isEmpty {
          NativeDiagnosticsDashboard(recorder: controls.recorder, controls: controls)
          Section {
            Button("重置统计", role: .destructive) { confirmingReset = true }
              .accessibilityIdentifier("magpie.diagnostics.reset")
          }
        }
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
        .accessibilityIdentifier("magpie.diagnostics.curve")
      Toggle("显示悬浮窗", isOn: $controls.floating)
        .accessibilityIdentifier("magpie.diagnostics.overlay")
      if controls.floating {
        Toggle("允许拖动", isOn: $controls.draggable)
          .accessibilityIdentifier("magpie.diagnostics.drag")
        Button("恢复到右上角") { controls.anchor = .topTrailing }
      }
    } header: {
      Text("显示")
    } footer: {
      Text("可绘制已开启的帧率、帧间隔、CPU、内存与电量曲线。悬浮窗默认不拦截触摸。允许拖动后，仅左侧手柄响应手势。")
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

  private var graph: some View {
    let history: NativeDiagnosticsHistory = recorder.history
    let metric: NativeDiagnosticsMetric = controls.metric
    let latest: NativeDiagnosticsHistory.Point? = history.points.last
    return Section {
      Picker("曲线指标", selection: $controls.metric) {
        ForEach(NativeDiagnosticsMetric.available(history.sampling), id: \.self) { item in Text(item.rawValue).tag(item) }
      }
      VStack(alignment: .leading, spacing: 12) {
        HStack(alignment: .firstTextBaseline) {
          Text(metric.reading(latest))
            .font(.title2.weight(.semibold).monospacedDigit())
            .foregroundStyle(metric.tint)
            .accessibilityIdentifier("magpie.diagnostics.reading")
          Spacer()
          Text(controls.paused ? "已暂停" : latest == nil ? "等待采样" : "采样中")
            .font(.caption).foregroundStyle(.secondary)
        }
        NativeDiagnosticsCurve(history: history, metric: metric, seconds: controls.seconds, compact: false)
          .frame(height: 144)
      }
      .padding(.vertical, 6)
      Picker("时间范围", selection: $controls.seconds) {
        ForEach([15.0, 30.0, 60.0, 120.0], id: \.self) { duration in Text("\(duration.formatted()) 秒").tag(duration) }
      }
    } header: {
      Text("性能曲线")
    } footer: {
      Text("横轴仅计算采样时间。")
    }
  }

  var body: some View {
    let history: NativeDiagnosticsHistory = recorder.history
    let sampling: NativeDiagnosticsSampling = history.sampling
    if controls.showCurve { graph }
    if let latest = history.points.last {
      Section {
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
      } header: {
        Text(controls.paused ? "已暂停" : "本次采样")
      } footer: {
        Text("CPU 以单核为 100%，多核可超过 100%。内存为进程物理占用估计值。两项均不含独立的网页内容进程。读数不可用时显示 —。")
      }
      .monospacedDigit()
      Section {
        Button {
          do { report = Report(text: try history.export()) } catch { exportFailed = true }
        } label: {
          Label("分享脱敏报告", systemImage: "square.and.arrow.up")
        }
        .accessibilityIdentifier("magpie.diagnostics.export")
        .sheet(item: $report) { report in NativeActivitySheet(items: [report.text]) }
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
      HStack {
        Button("清空") { log.clear() }
          .accessibilityIdentifier("magpie.diagnostics.log.clear")
        Spacer()
        ShareLink(item: log.export()) {
          Label("导出日志", systemImage: "square.and.arrow.up")
        }
        .accessibilityIdentifier("magpie.diagnostics.log.export")
      }
      if log.events.isEmpty {
        Text("暂无运行事件")
          .font(.footnote)
          .foregroundStyle(.secondary)
          .accessibilityIdentifier("magpie.diagnostics.log.empty")
      } else {
        ForEach(log.events.suffix(40).reversed()) { event in
          VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
              Text(event.time, format: .dateTime.hour().minute().second())
                .monospacedDigit()
              Text(event.level.title)
                .foregroundStyle(event.level == .error ? Color.red : event.level == .warning ? Color.orange : Color.secondary)
              Text(event.stage.title)
                .foregroundStyle(.secondary)
            }
            .font(.caption)
            Text(event.message)
              .font(.footnote)
              .textSelection(.enabled)
              .accessibilityIdentifier("magpie.diagnostics.log.entry")
          }
          .padding(.vertical, 2)
        }
      }
    } header: {
      Text("运行日志")
        .accessibilityIdentifier("magpie.diagnostics.log.header")
    } footer: {
      Text("只记录本次运行的有限结构化阶段结果；最多保留 300 条，不含请求正文、地址、路径、令牌、用户内容或原始错误。")
    }
    .accessibilityIdentifier("magpie.diagnostics.logs")
    .onAppear { log.drainCoreEvents() }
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
      let height: CGFloat = (twoLines ? 54 : 44) + (controls.showCurve ? 30 : 0)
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
      if controls.showCurve {
        HStack(spacing: 4) {
          Text(controls.metric.rawValue).foregroundStyle(controls.metric.tint)
          NativeDiagnosticsCurve(history: recorder.history, metric: controls.metric, seconds: controls.seconds, compact: true)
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
