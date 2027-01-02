import SwiftUI
import UIKit

@MainActor
struct NativeFingerprintView: View {
  @ObservedObject var model: NativeHostModel
  @StateObject private var store: NativeFingerprintStore
  @State private var picking: Bool = false
  @State private var clearing: Bool = false
  @State private var advanced: Bool = false
  @State private var draft: [FingerprintModel] = []
  @State private var viewing: FingerprintBatch?
  @State private var query: String = ""
  @Environment(\.scenePhase) private var phase: ScenePhase
  @Environment(\.colorScheme) private var scheme: ColorScheme
  @Environment(\.dynamicTypeSize) private var typeSize: DynamicTypeSize

  init(model: NativeHostModel) {
    self.model = model
    _store = StateObject(wrappedValue: NativeFingerprintStore(isolated: model.isUITest))
  }

  private var local: URL? { model.localState == .running && !model.isUITest ? model.localURL : nil }
  @Environment(\.magpieAccent) private var ink: Color

  var body: some View {
    List {
      Section {
        reference
          .listRowBackground(NativePalette.card.overlay(LinearGradient(colors: [ink.opacity(0.13), ink.opacity(0.065), .clear], startPoint: .topLeading, endPoint: .bottomTrailing)))
      } footer: {
        Text("参考数据来自 lm.ikale.io 或 jsdmirror 镜像。首次下载约 8 MB，校验后保存在本机。检测时只向所选模型发送数字题，评分在本机完成。")
      }
      Group {
        if let issue: String = store.issue {
          Section {
            Label(issue, systemImage: "exclamationmark.triangle").font(.subheadline)
            if local != nil { Button("重新读取本机状态") { store.start("refresh", url: local) }.disabled(store.busy) }
          }
        }
        setup
        if let batch: FingerprintBatch = store.current {
          if store.operation == "detect" { live(batch) }
          else { summary(batch) }
        }
        if !store.history.isEmpty { history }
        Section {
          Link(destination: URL(string: "https://lm.ikale.io/docs/en/sdk")!) {
            Label("检测原理与参考数据", systemImage: "arrow.up.right.square")
          }
        } footer: {
          Text("lmfpd 0.4.0 · MIT · © 2026 xqy2006")
        }
      }
      .listRowBackground(NativePalette.card)
    }
    .listStyle(.insetGrouped)
    .magpiePage()
    .magpieMotion(value: store.operation)
    .overlay(alignment: .top) {
      if let item: FingerprintFeedback = store.feedback {
        FingerprintCelebration(item: item)
          .id(item.id)
          .allowsHitTesting(false)
          .transition(.opacity)
          .task {
            UIAccessibility.post(notification: .announcement, argument: item.title + "。" + item.detail)
            do { try await Task.sleep(nanoseconds: 2_600_000_000) } catch { return }
            if store.feedback?.id == item.id { store.feedback = nil }
          }
      }
    }
    .magpieMotion(value: store.feedback?.id)
    .navigationTitle("模型指纹检测")
    .magpieSheet(isPresented: $picking) { picker }
    .magpieSheet(item: $viewing) { batch in FingerprintReport(batch: batch) }
    .onAppear { if !store.busy && store.models.isEmpty { store.start("refresh", url: local) } }
    .onDisappear { store.cancel("interrupted") }
    .magpieOnChange(of: phase) { _, value in
      if value == .background { store.cancel("interrupted") }
    }
    .magpieOnChange(of: model.localState) { _, _ in
      store.cancel("interrupted")
      store.models = []
      store.start("refresh", url: local)
    }
  }

  private var reference: some View {
    VStack(alignment: .leading, spacing: 14) {
      HStack {
        Label("模型指纹库", systemImage: "square.stack.3d.up.fill").font(.subheadline.weight(.medium))
        Spacer()
        Text("lm.ikale.io").font(.caption.monospaced()).foregroundStyle(ink)
      }
      HStack(alignment: .center) {
        VStack(alignment: .leading, spacing: 4) {
          if let bank: FingerprintBank = store.bank {
            HStack(alignment: .firstTextBaseline, spacing: 6) {
              Text("\(bank.models)").font(.system(.largeTitle, design: .rounded).bold()).monospacedDigit()
              Text("个参考模型").font(.subheadline)
            }
            Text("\(String(bank.builtAt.prefix(10))) · \(bank.source == "cache" ? "本机缓存" : bank.source == "mirror" ? "镜像" : "主站")").font(.caption).foregroundStyle(.secondary)
          } else {
            Text(store.operation == "refresh" ? "正在读取" : "尚未下载").font(.title2.bold())
            Text("下载后即可在本机评分").font(.caption).foregroundStyle(.secondary)
          }
        }
        Spacer(minLength: 6)
        if !typeSize.isAccessibilitySize {
          Image(systemName: "touchid").font(.system(size: 57, weight: .thin)).foregroundStyle(ink.gradient).accessibilityHidden(true)
        }
      }
      if store.operation == "update" {
        HStack { ProgressView(); Text("下载并校验中"); Spacer(); Button("取消") { store.cancel() } }
      } else {
        HStack {
          Button { store.start("update", url: local) } label: {
            Label(store.bank == nil ? "下载指纹库" : "检查更新", systemImage: "icloud.and.arrow.down")
          }.buttonStyle(.bordered).tint(ink).disabled(store.busy || local == nil).accessibilityIdentifier("magpie.fingerprint.update")
          if let notice: String = store.notice { Text(notice).font(.caption).foregroundStyle(.secondary) }
        }
      }
    }.padding(.vertical, 6)
  }

  private var setup: some View {
    Section {
      Button {
        query = ""
        draft = store.selected
        picking = true
      } label: {
        HStack {
          VStack(alignment: .leading, spacing: 5) {
            Text(store.selected.isEmpty ? "选择模型" : "已选择 \(store.selected.count) / 24 个模型").foregroundStyle(ink)
            if !store.selected.isEmpty {
              Text(store.selected.map(\.id).joined(separator: " · ")).font(.caption).foregroundStyle(.secondary).lineLimit(3)
            }
          }
          Spacer()
          Image(systemName: "chevron.right").font(.caption).foregroundStyle(.secondary)
        }
      }.disabled(store.busy || store.models.isEmpty).accessibilityIdentifier("magpie.fingerprint.choose")
      if store.models.isEmpty && !store.busy {
        Text("未发现可用模型，请先添加供应商并启用模型。").font(.footnote).foregroundStyle(.secondary)
      }
      Group {
        Picker("请求接口", selection: Binding<FingerprintFormat?>(get: { store.automatic ? nil : store.format }, set: { format in
          store.automatic = format == nil
          if let format { store.format = format }
        })) {
          Text("自动").tag(nil as FingerprintFormat?)
          ForEach(FingerprintFormat.allCases, id: \.self) { item in Text(item.title).tag(Optional(item)) }
        }
        Picker("采样次数", selection: $store.count) {
          Text("1 次 · 快速").tag(1)
          Text("2 次 · 初步").tag(2)
          Text("3 次 · 完整").tag(3)
        }.disabled(store.options.strict)
        Toggle("要求 3 条样本均完整", isOn: $store.options.strict)
          .magpieOnChange(of: store.options.strict) { _, strict in if strict { store.count = 3 } }
        DisclosureGroup("高级设置", isExpanded: $advanced) { controls }
      }.disabled(store.busy)
      if let validation: String = store.validation { Label(validation, systemImage: "exclamationmark.circle").font(.footnote) }
      LabeledContent("预计请求", value: "\(store.selected.count) × \(store.count) = \(store.selected.count * store.count) 次")
      if store.operation == "detect" {
        HStack { ProgressView(); Text("正在检测"); Spacer(); Button("取消任务", role: .cancel) { store.cancel() } }
      } else {
        Button {
          advanced = false
          store.start("detect", url: local)
        } label: {
          NativePrimaryActionLabel(title: store.current == nil ? "开始检测" : "重新检测", symbol: "waveform.path.ecg", fallback: "waveform")
            .foregroundStyle(scheme == .dark ? Color.black : Color.white)
        }.buttonStyle(.borderedProminent).disabled(!store.ready || local == nil).accessibilityIdentifier("magpie.fingerprint.run")
          .alignmentGuide(.listRowSeparatorLeading) { _ in 0 }
      }
    } header: {
      HStack {
        Text("本机网关 · 运行设置")
        Spacer()
        if store.operation == "refresh" { ProgressView() }
        else { Button("刷新模型") { store.start("refresh", url: local) }.disabled(store.busy || local == nil) }
      }
    } footer: {
      Text("同一批次共用 \(store.count) 道数字题。请求可能计费，离开页面或切入后台会中止任务。获得 3 份有效回复后才可能给出库内概率。")
    }
  }

  @ViewBuilder private var controls: some View {
    Toggle("流式响应", isOn: $store.options.stream)
    Picker("推理强度", selection: $store.options.effort) {
      Text("默认").tag("default")
      ForEach(["none", "minimal", "low", "medium", "high", "xhigh", "max"], id: \.self) { value in Text(value).tag(value) }
    }
    Picker("服务等级", selection: $store.options.serviceTier) {
      Text("默认").tag("default")
      ForEach(["flex", "fast", "ultrafast"], id: \.self) { value in Text(value).tag(value) }
    }
    Stepper("模型并行 \(store.options.targetParallel)", value: $store.options.targetParallel, in: 1...3)
    Stepper("样本并行 \(store.options.sampleParallel)", value: $store.options.sampleParallel, in: 1...3)
    HStack {
      Text("总超时（秒）")
      TextField("10–900", value: $store.options.deadlineSeconds, format: .number.grouping(.never))
        .multilineTextAlignment(.trailing).keyboardType(.numberPad)
    }
    SecureField("可选 · 固定账号 ID 或名称", text: $store.options.account).textInputAutocapitalization(.never).autocorrectionDisabled()
    Menu("客户端标识预设") {
      Button("默认") { store.headerText = "" }
      Button("Codex CLI") { store.headerText = "User-Agent: codex_cli_rs/0.169.0\noriginator: codex_cli_rs" }
      Button("OpenCode") { store.headerText = "User-Agent: opencode/1.19.6\noriginator: opencode" }
      Button("Cline") { store.headerText = "User-Agent: Cline/4.1.26\nHTTP-Referer: https://cline.bot\nX-Title: Cline" }
      Button("Roo Code") { store.headerText = "User-Agent: RooCode/3.53.0\nHTTP-Referer: https://github.com/RooVetGit/Roo-Cline\nX-Title: Roo Code" }
    }
    TextField("自定义请求头", text: $store.headerText, axis: .vertical).lineLimit(2...6).font(.footnote.monospaced()).textInputAutocapitalization(.never).autocorrectionDisabled()
    Text("支持 User-Agent、originator、HTTP-Referer 和 X-Title。需在供应商中配置 passHeaders。请勿输入密钥。账号和头值仅本批使用，历史仅保存是否固定及头名。").font(.caption).foregroundStyle(.secondary)
  }

  private var picker: some View {
    NavigationStack {
      List {
        Section {
          ForEach(store.models.filter { query.isEmpty || $0.id.localizedCaseInsensitiveContains(query) }) { item in
            let checked: Bool = draft.contains(item)
            Button {
              if checked { draft.removeAll { $0.id == item.id } }
              else if draft.count < 24 { draft.append(item) }
            } label: {
              HStack {
                Image(systemName: checked ? "checkmark.circle.fill" : "circle").foregroundStyle(checked ? ink : Color.secondary)
                VStack(alignment: .leading, spacing: 5) {
                  Text(item.id).foregroundStyle(checked ? ink : Color.primary)
                  Text(item.format.title).font(.caption).foregroundStyle(.secondary)
                }
              }
            }.disabled(!checked && draft.count == 24).accessibilityValue(checked ? "已选择" : "未选择")
          }
        } header: {
          HStack { Text("已选择 \(draft.count) / 24"); Spacer(); Button("清空选择") { draft = [] } }
        }
        .listRowBackground(NativePalette.card)
      }
      .listStyle(.insetGrouped)
      .magpiePage()
      .navigationTitle("选择模型")
      .navigationBarTitleDisplayMode(.inline)
      .searchable(text: $query, prompt: "模型或供应商")
      .toolbar {
        ToolbarItem(placement: .cancellationAction) { Button("取消") { picking = false } }
        ToolbarItem(placement: .confirmationAction) { Button("完成") { store.select(draft); picking = false } }
      }
    }
  }

  private func live(_ batch: FingerprintBatch) -> some View {
    let finished: Int = batch.rows.filter { $0.result.decision != "running" }.count
    let settled: Int = batch.rows.reduce(0) { $0 + $1.result.samples.filter(\.settled).count }
    return Section("实时进度") {
      VStack(alignment: .leading, spacing: 8) {
        Text("\(finished)/\(batch.rows.count) 个模型完成 · \(settled)/\(store.states.count) 条采样已结束").font(.footnote).monospacedDigit()
        ProgressView(value: Double(settled), total: Double(max(1, store.states.count))).tint(ink)
          .magpieMotion(value: settled)
      }
      ForEach(batch.rows) { row in
        VStack(alignment: .leading, spacing: 6) {
          Text(row.target).font(.subheadline.bold())
          if row.result.decision != "running" { Text(row.result.summary).foregroundStyle(ink) }
          else if row.result.samples.isEmpty { Text("正在加载参考库…").foregroundStyle(.secondary) }
          else {
            ForEach(row.result.samples.indices, id: \.self) { index in
              let sample: FingerprintResult.Sample = row.result.samples[index]
              LabeledContent("样本 \(index + 1) · \(sample.status)", value: "\(sample.numbers)/\(sample.expected)").font(.caption.monospacedDigit())
            }
          }
        }
      }
    }
  }

  private func summary(_ batch: FingerprintBatch) -> some View {
    Section {
      ForEach(batch.rows) { row in
        VStack(alignment: .leading, spacing: 5) {
          Text(row.target).font(.subheadline).foregroundStyle(.secondary)
          Text(row.result.summary).font(.headline)
          FingerprintComparisonLabel(row: row)
          Text("\(row.result.label) · \(row.result.used)/\(row.result.samples.count) 有效样本").font(.caption).foregroundStyle(.secondary)
        }
      }
      Button { viewing = batch } label: { Label("候选排名、采样证据与导出", systemImage: "doc.text.magnifyingglass") }
        .accessibilityIdentifier("magpie.fingerprint.report")
    } header: { Text("检测结果") } footer: { Text("排名仅供核查，无法证明模型身份。") }
  }

  private var history: some View {
    Section {
      ForEach(store.history) { batch in
        Button { viewing = store.current?.id == batch.id ? store.current : batch } label: {
          VStack(alignment: .leading, spacing: 5) {
            Text(batch.rows.map(\.target).joined(separator: " · ")).lineLimit(2).foregroundStyle(ink)
            Text(batch.rows.count == 1 ? batch.rows.first?.result.summary ?? "" : "\(batch.rows.count) 个模型 · \(batch.rows.filter { !$0.result.candidates.isEmpty }.count) 个有排名").font(.subheadline).foregroundStyle(.secondary)
            Text(batch.time, style: .relative).font(.caption).foregroundStyle(.secondary)
          }
        }.disabled(store.busy)
          .swipeActions(allowsFullSwipe: false) { Button("删除", role: .destructive) { store.clear(batch.id) }.disabled(store.busy) }
      }
      Button("清空历史", role: .destructive) { clearing = true }.disabled(store.busy)
        .confirmationDialog("清空本机的全部检测记录？", isPresented: $clearing, titleVisibility: .visible) {
          Button("清空历史", role: .destructive) { store.clear() }
          Button("取消", role: .cancel) {}
        }
    } header: { Text("检测历史") } footer: { Text("左滑可删除单批。受保护的本机历史最多保留 20 批、1 MB。原始回复仅在本次结果页临时显示，不写入历史和导出文件。") }
  }
}

struct FingerprintComparisonLabel: View {
  let row: FingerprintRecord
  var body: some View {
    Group {
      switch row.comparison {
      case .same:
        Label("首位候选相符", systemImage: "checkmark.seal.fill").foregroundStyle(.green)
      case .different:
        Label("首位候选不同", systemImage: "arrow.triangle.branch").foregroundStyle(.orange)
      case .undecided:
        if row.result.decision == "partial" || row.result.decision == "scored" {
          Label("暂无法判断是否相符", systemImage: "questionmark.circle").foregroundStyle(.secondary)
        }
      }
    }.font(.subheadline.weight(.medium))
  }
}

private struct FingerprintCelebration: View {
  let item: FingerprintFeedback
  @State private var start: Date = Date()
  @Environment(\.nativeMotion) private var motion: NativeMotionPolicy
  @Environment(\.accessibilityReduceMotion) private var reduced: Bool

  var body: some View {
    ZStack(alignment: .top) {
      if motion.enabled && !reduced {
        TimelineView(.animation(minimumInterval: 1.0 / 60.0)) { timeline in
          FingerprintTrails(matched: item.matched, elapsed: timeline.date.timeIntervalSince(start))
        }.frame(maxHeight: 350).accessibilityHidden(true)
      }
      FingerprintBanner(item: item).padding(.horizontal, 16).padding(.top, 12)
    }.frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
  }
}

struct FingerprintBanner: View {
  let item: FingerprintFeedback
  @Environment(\.accessibilityReduceTransparency) private var solid: Bool
  var body: some View {
    HStack(spacing: 12) {
      Image(systemName: item.matched ? "checkmark.seal.fill" : "arrow.triangle.branch")
        .font(.title2.weight(.semibold))
        .foregroundStyle(item.matched ? Color.green : Color.orange)
        .accessibilityHidden(true)
      VStack(alignment: .leading, spacing: 3) {
        Text(item.title).font(.subheadline.weight(.semibold))
        Text(item.detail).font(.footnote).foregroundStyle(.secondary).lineLimit(2)
      }
    }
    .padding(.horizontal, 18).padding(.vertical, 12)
    .background {
      let shape: RoundedRectangle = RoundedRectangle(cornerRadius: 22, style: .continuous)
      if solid { shape.fill(Color(uiColor: .secondarySystemBackground)) }
      else { shape.fill(.regularMaterial) }
    }
    .shadow(color: .black.opacity(0.12), radius: 12, y: 4)
    .accessibilityElement(children: .combine)
  }
}

struct FingerprintTrails: View {
  let matched: Bool
  let elapsed: TimeInterval
  private static let palette: [Color] = [.pink, .yellow, .cyan, .indigo, .orange, .mint]

  var body: some View {
    Canvas { context, size in
      let t: CGFloat = CGFloat(elapsed)
      guard t >= 0, t < 2, size.width > 0, size.height > 0 else { return }
      for side: CGFloat in [-1, 1] {
        if matched {
          burst(context, size: size, side: side, time: t - (side > 0 ? 0.28 : 0))
        } else {
          branch(context, size: size, side: side, time: t)
        }
      }
    }.clipped()
  }

  private func burst(_ canvas: GraphicsContext, size: CGSize, side: CGFloat, time: CGFloat) {
    guard time >= 0, time < 1.62 else { return }
    var context: GraphicsContext = canvas
    let span: CGFloat = min(size.width, 520)
    let center: CGPoint = CGPoint(x: size.width / 2 + side * span * 0.245, y: size.height * (side < 0 ? 0.46 : 0.37))
    if time < 0.3 {
      let remaining: CGFloat = 1 - time / 0.3
      let distance: CGFloat = remaining * remaining
      let x: CGFloat = center.x + side * distance * 26
      let y: CGFloat = center.y + distance * 142
      var spark: Path = Path()
      spark.move(to: CGPoint(x: x, y: y))
      spark.addLine(to: CGPoint(x: x + side * 4, y: y + 22))
      context.stroke(spark, with: .color(.orange), style: StrokeStyle(lineWidth: 3, lineCap: .round))
      return
    }
    let age: CGFloat = time - 0.3
    let fade: CGFloat = min(1, (1.32 - age) / 0.7)
    let spread: CGFloat = min(1, span / 390) * (1 - exp(-3.5 * age))
    for index: Int in 0..<36 {
      let angle: CGFloat = CGFloat(index) * 2.39996 + side
      let radius: CGFloat = CGFloat(42 + index * 53 % 80) * spread
      let x: CGFloat = center.x + cos(angle) * radius + side * age * 8
      let y: CGFloat = center.y + sin(angle) * radius + 104 * age * age
      let color: Color = Self.palette[index % Self.palette.count]
      var dot: GraphicsContext = context
      dot.opacity = Double(fade)
      dot.translateBy(x: x, y: y)
      dot.rotate(by: .radians(Double(angle + age * CGFloat(2 + index % 7))))
      let length: CGFloat = 4 + 6 * abs(cos(angle + age * 6))
      let rect: CGRect = CGRect(x: -length / 2, y: -1.8, width: length, height: 3.6)
      dot.fill(Path(roundedRect: rect, cornerRadius: 1.5), with: .color(color))
    }
  }

  private func branch(_ canvas: GraphicsContext, size: CGSize, side: CGFloat, time: CGFloat) {
    guard time < 1.35 else { return }
    var context: GraphicsContext = canvas
    let width: CGFloat = min(size.width * 0.34, 160)
    let p: CGFloat = min(1, time / 0.88)
    func point(_ u: CGFloat) -> CGPoint {
      let x: CGFloat = size.width / 2 + side * width * u * u * (3 - 2 * u)
      return CGPoint(x: x, y: 66 + 114 * u + side * 10 * u)
    }
    context.opacity = Double(min(1, (1.35 - time) / 0.55))
    let color: Color = side < 0 ? .orange : .yellow
    for i: Int in 1...24 {
      let head: CGFloat = p - CGFloat(i - 1) * 0.025
      if head <= 0 { break }
      var line: Path = Path()
      line.move(to: point(head))
      line.addLine(to: point(max(0, head - 0.025)))
      context.stroke(line, with: .color(color.opacity(1 - Double(i) / 25)), style: StrokeStyle(lineWidth: 3, lineCap: .round))
    }
    let tip: CGPoint = point(p)
    context.fill(Path(ellipseIn: CGRect(x: tip.x - 4, y: tip.y - 4, width: 8, height: 8)), with: .color(color))
    if p == 1 {
      let radius: CGFloat = 5 + (time - 0.88) * 32
      let ring: CGRect = CGRect(x: tip.x - radius, y: tip.y - radius, width: radius * 2, height: radius * 2)
      context.stroke(Path(ellipseIn: ring), with: .color(color), lineWidth: 1.5)
    }
  }
}
