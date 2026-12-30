import SwiftUI

@MainActor
struct NativeFingerprintView: View {
  @ObservedObject var model: NativeHostModel
  @StateObject private var store: NativeFingerprintStore
  @State private var picking: Bool = false
  @State private var clearing: Bool = false
  @State private var query: String = ""
  @Environment(\.scenePhase) private var phase: ScenePhase
  @Environment(\.accessibilityReduceMotion) private var reduced: Bool
  @Environment(\.colorScheme) private var scheme: ColorScheme
  @Environment(\.dynamicTypeSize) private var typeSize: DynamicTypeSize

  init(model: NativeHostModel) {
    self.model = model
    _store = StateObject(wrappedValue: NativeFingerprintStore(isolated: model.isUITest))
  }

  private var local: URL? { model.localState == .running && !model.isUITest ? model.localURL : nil }
  private var ink: Color { scheme == .dark ? .mint : Color(red: 0.03, green: 0.42, blue: 0.47) }

  var body: some View {
    List {
      Section {
        reference
          .listRowBackground(LinearGradient(colors: [ink.opacity(0.13), Color.accentColor.opacity(0.065), NativePalette.card], startPoint: .topLeading, endPoint: .bottomTrailing))
      } footer: {
        Text("参考数据来自 lm.ikale.io。首次下载约 8 MB，校验后保存在本机。检测时只向所选模型发送数字题，评分在本机完成。")
      }
      if let issue: String = store.issue {
        Section {
          Label(issue, systemImage: "exclamationmark.triangle").font(.subheadline)
          if local != nil { Button("重新读取本机状态") { store.start("refresh", url: local) }.disabled(store.busy) }
        }
      }
      setup
      if !store.states.isEmpty {
        Section("采样进度") {
          ForEach(store.states.indices, id: \.self) { index in
            LabeledContent("样本 \(index + 1)", value: FingerprintDetails.status(store.states[index]))
          }
        }
      }
      if let row: FingerprintRecord = store.result {
        FingerprintDetails(row: row)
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
    .listStyle(.insetGrouped)
    .magpiePage()
    .animation(reduced ? nil : .easeInOut(duration: 0.23), value: store.operation)
    .navigationTitle("模型指纹检测")
    .sheet(isPresented: $picking) { picker }
    .onAppear { if !store.busy && store.models.isEmpty { store.start("refresh", url: local) } }
    .onDisappear { store.cancel() }
    .magpieOnChange(of: phase) { _, value in
      if value == .background { store.cancel() }
    }
    .magpieOnChange(of: model.localState) { _, _ in
      store.cancel()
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
      Button { query = ""; picking = true } label: {
        HStack {
          Text(store.selected.isEmpty ? "选择模型" : store.selected).foregroundStyle(.primary).lineLimit(3)
          Spacer()
          Image(systemName: "chevron.right").font(.caption).foregroundStyle(.secondary)
        }
      }.disabled(store.busy || store.models.isEmpty).accessibilityIdentifier("magpie.fingerprint.choose")
      if store.models.isEmpty && !store.busy {
        Text("未发现可用模型，请先添加供应商并启用模型。").font(.footnote).foregroundStyle(.secondary)
      }
      Group {
        Picker("请求接口", selection: $store.format) {
          ForEach(FingerprintFormat.allCases, id: \.self) { item in Text(item.title).tag(item) }
        }
        Picker("采样次数", selection: $store.count) {
          Text("1 次 · 快速").tag(1)
          Text("2 次 · 初步").tag(2)
          Text("3 次 · 完整").tag(3)
        }
        Toggle("流式响应", isOn: $store.stream)
      }.disabled(store.busy)
      if store.operation == "detect" {
        HStack { ProgressView(); Text("正在检测"); Spacer(); Button("取消", role: .cancel) { store.cancel() } }
      } else {
        Button { store.start("detect", url: local) } label: {
          Label(store.result == nil ? "开始检测" : "重新检测", systemImage: "waveform.path.ecg").font(.headline).frame(maxWidth: .infinity).padding(.vertical, 5)
        }.buttonStyle(.borderedProminent).disabled(!store.ready || local == nil).accessibilityIdentifier("magpie.fingerprint.run")
      }
    } header: {
      HStack {
        Text("本机网关")
        Spacer()
        if store.operation == "refresh" { ProgressView() }
        else { Button("刷新模型") { store.start("refresh", url: local) }.disabled(store.busy || local == nil) }
      }
    } footer: {
      Text("将依次发起 \(store.count) 次模型请求，可能产生费用。3 份有效回复才有机会给出参考库内的概率。离开页面或切入后台会中止检测，已发出的请求仍可能计费。")
    }
  }

  private var picker: some View {
    NavigationStack {
      List(store.models.filter { query.isEmpty || $0.id.localizedCaseInsensitiveContains(query) }) { item in
        Button {
          store.choose(item)
          picking = false
        } label: {
          HStack {
            VStack(alignment: .leading, spacing: 5) {
              Text(item.id).foregroundStyle(.primary)
              Text(item.format.title).font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
            if store.selected == item.id { Image(systemName: "checkmark").foregroundStyle(.tint) }
          }
        }
      }
      .navigationTitle("选择模型")
      .navigationBarTitleDisplayMode(.inline)
      .searchable(text: $query, prompt: "模型或供应商")
      .toolbar { ToolbarItem(placement: .cancellationAction) { Button("取消") { picking = false } } }
    }
  }

  private var history: some View {
    Section {
      ForEach(store.history) { row in
        NavigationLink {
          List { FingerprintDetails(row: row) }.magpiePage().navigationTitle("检测详情")
        } label: {
          VStack(alignment: .leading, spacing: 4) {
            Text(row.target).lineLimit(2)
            Text(row.result.summary).font(.subheadline).foregroundStyle(.secondary)
            Text(row.time, style: .relative).font(.caption).foregroundStyle(.secondary)
          }
        }.disabled(store.busy)
      }
      Button("清空历史", role: .destructive) { clearing = true }.disabled(store.busy)
        .confirmationDialog("清空本机的全部检测记录？", isPresented: $clearing, titleVisibility: .visible) {
          Button("清空历史", role: .destructive) { store.clear() }
          Button("取消", role: .cancel) {}
        }
    } header: { Text("检测历史") } footer: { Text("本机最多保留 20 条结果摘要，不保存提示词和模型原始回复。") }
  }
}

private struct FingerprintDetails: View {
  let row: FingerprintRecord

  static func status(_ raw: String) -> String {
    switch raw {
    case "queued": return "等待采样"
    case "waiting": return "已发送"
    case "streaming": return "接收中"
    case "complete": return "完成"
    case "truncated": return "回复截断"
    case "cancelled": return "已取消"
    default: return "请求失败"
    }
  }

  var body: some View {
    Section {
      VStack(alignment: .leading, spacing: 6) {
        Text(row.target).font(.subheadline).foregroundStyle(.secondary)
        Text(row.result.summary).font(.title3.bold())
        Text("\(row.format.title) · \(row.result.used)/\(row.result.samples.count) 份有效样本").font(.footnote).foregroundStyle(.secondary)
        Text("参考库 \(String(row.version.prefix(10)))").font(.caption).foregroundStyle(.secondary)
      }
      ForEach(Array(row.result.candidates.enumerated()), id: \.offset) { rank, item in
        VStack(alignment: .leading, spacing: 7) {
          HStack {
            Text("\(rank + 1)").font(.caption.bold()).foregroundStyle(.secondary)
            Text(item.display_name).font(.subheadline.weight(.medium))
            Spacer()
            if let p: Double = item.probability, row.result.decision == "scored" {
              Text(p, format: .percent.precision(.fractionLength(1))).monospacedDigit().font(.subheadline)
            }
          }
          if let p: Double = item.probability, row.result.decision == "scored" {
            ProgressView(value: min(1, max(0, p))).tint(rank == 0 ? Color.accentColor : Color.secondary)
          }
        }
      }
    } header: { Text("检测结果") } footer: {
      Text(row.result.candidates.isEmpty ? "检查模型是否接受当前接口并能返回完整数字序列，再尝试检测。" : row.result.decision == "partial" ? "样本不足，只显示初步排序。" : "结果仅比较参考库内的候选模型，不能证明实际供应商或模型身份。")
    }
    Section("样本详情") {
      ForEach(row.result.samples.indices, id: \.self) { index in
        let sample: FingerprintResult.Sample = row.result.samples[index]
        VStack(alignment: .leading, spacing: 4) {
          LabeledContent("样本 \(index + 1)", value: Self.status(sample.state))
          HStack {
            Text("数字 \(sample.numbers)/\(sample.expected)")
            Spacer()
            if let latency: Int = sample.latency { Text("首包 \(latency) ms") }
          }.font(.caption.monospacedDigit()).foregroundStyle(.secondary)
        }
      }
    }
  }
}
