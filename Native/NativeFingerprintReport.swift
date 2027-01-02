import SwiftUI
import UniformTypeIdentifiers
import UIKit

private struct FingerprintDocument: FileDocument {
  static var readableContentTypes: [UTType] { [.json] }
  let data: Data

  init(data: Data) { self.data = data }

  init(configuration: ReadConfiguration) throws {
    guard let data: Data = configuration.file.regularFileContents else { throw CocoaError(.fileReadCorruptFile) }
    self.data = data
  }

  func fileWrapper(configuration: WriteConfiguration) throws -> FileWrapper { FileWrapper(regularFileWithContents: data) }
}

@MainActor
struct FingerprintReport: View {
  let batch: FingerprintBatch
  @Environment(\.dismiss) private var dismiss: DismissAction
  @State private var document: FingerprintDocument?
  @State private var saving: Bool = false
  @State private var notice: String?

  var body: some View {
    NavigationStack {
      List {
        Group {
          if batch.rows.count == 1, let row: FingerprintRecord = batch.rows.first {
            FingerprintDetails(row: row, replies: batch.replies[row.id] ?? [])
          } else {
            Section("同批模型对比") {
              ForEach(batch.rows) { row in
                NavigationLink {
                  List { FingerprintDetails(row: row, replies: batch.replies[row.id] ?? []).listRowBackground(NativePalette.card) }
                    .listStyle(.insetGrouped)
                    .magpiePage().navigationTitle("检测详情").navigationBarTitleDisplayMode(.inline)
                } label: { FingerprintHeading(row: row) }
              }
            }
          }
          parameters
          Section {
            Button { export(copy: true) } label: { Label("复制 JSON", systemImage: "doc.on.doc") }
            Button { export(copy: false) } label: { Label("导出 JSON 文件", systemImage: "square.and.arrow.up") }
            if let notice { Text(notice).font(.footnote).foregroundStyle(.secondary) }
          } footer: { Text("导出本批所有模型、题目、路由和评分信息。账号标识、头值与原始回答不会导出。") }
        }
        .listRowBackground(NativePalette.card)
      }
      .listStyle(.insetGrouped)
      .magpiePage()
      .navigationTitle("检测结果")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) { Button("完成") { dismiss() } }
        ToolbarItem(placement: .primaryAction) {
          Menu {
            Button("复制 JSON") { export(copy: true) }
            Button("导出 JSON") { export(copy: false) }
          } label: { Label("导出", systemImage: "square.and.arrow.up") }
        }
      }
      .fileExporter(isPresented: $saving, document: document, contentType: .json, defaultFilename: "Magpie-Fingerprint-\(batch.id.uuidString.prefix(8))") { result in
        switch result {
        case .success: notice = "文件已导出"
        case .failure: notice = "未能导出文件，请重试。"
        }
      }
    }
  }

  private func export(copy: Bool) {
    do {
      let data: Data = try batch.export()
      if copy {
        UIPasteboard.general.setItems([[UTType.utf8PlainText.identifier: String(decoding: data, as: UTF8.self)]], options: [.localOnly: true, .expirationDate: Date().addingTimeInterval(120)])
        notice = "已复制到本机剪贴板，2 分钟后过期。"
      } else {
        document = FingerprintDocument(data: data)
        saving = true
      }
    } catch { notice = "生成 JSON 失败，请重试。" }
  }

  @ViewBuilder private var parameters: some View {
    if !batch.challenges.isEmpty {
      Section("本批次共享的 \(batch.challenges.count) 个挑战") {
        ForEach(batch.challenges.indices, id: \.self) { i in
          let item: FingerprintChallenge = batch.challenges[i]
          DisclosureGroup("挑战 \(i + 1) · \(item.expected_count) 个数字") {
            Text(item.prompt).font(.footnote).textSelection(.enabled)
          }
        }
      }
    }
    Section("运行设置") {
      Text(batch.time.formatted(date: .abbreviated, time: .standard))
      if let version: String = batch.rows.first?.version { LabeledContent("参考库", value: version).textSelection(.enabled) }
      if let settings: FingerprintSettings = batch.settings {
        LabeledContent("推理强度", value: settings.effort)
        LabeledContent("服务等级", value: settings.serviceTier)
        LabeledContent("流式响应", value: settings.stream ? "开启" : "关闭")
        LabeledContent("完整样本", value: settings.strict ? "要求全部完整" : "允许部分样本")
        LabeledContent("并行数", value: "模型 \(settings.targetParallel) · 样本 \(settings.sampleParallel)")
        LabeledContent("总超时", value: "\(settings.deadlineSeconds) 秒")
        LabeledContent("账号", value: settings.pinned ? "已固定" : "自动")
        if !settings.headerNames.isEmpty { LabeledContent("额外请求头", value: settings.headerNames.joined(separator: "、")) }
      }
    }.font(.subheadline)
  }
}

private struct FingerprintHeading: View {
  let row: FingerprintRecord
  var body: some View {
    VStack(alignment: .leading, spacing: 6) {
      Text(row.target).font(.subheadline).foregroundStyle(.secondary)
      Text(row.result.summary).font(.title3.bold())
      FingerprintComparisonLabel(row: row)
      if let best: FingerprintResult.Candidate = row.result.candidates.first {
        Text("模型家族 · \(best.family_name)").font(.subheadline).foregroundStyle(.tint)
      }
      Text("\(row.result.label) · \(row.format.title) · \(row.result.used)/\(row.result.samples.count) 有效样本").font(.footnote).foregroundStyle(.secondary)
    }.padding(.vertical, 3)
  }
}

private struct FingerprintDetails: View {
  @Environment(\.magpieAccent) private var accent: Color
  let row: FingerprintRecord
  let replies: [String]
  private var calibrated: Bool { row.result.decision == "scored" && row.result.candidates.first?.probability != nil }
  private var explanation: String {
    switch row.result.decision {
    case "route_changed": return "实际供应商或模型与目标不同，已停止此目标的评分。请核对网关路由与回退配置。"
    case "not_model": return "数字之间的变化与参考样本不符，无法给出候选排名。"
    case "partial": return "少于 3 份有效样本，只展示初步排序。排名分数不是概率。"
    case "scored": return calibrated ? "概率只在参考库候选中分配。库外模型也可能得到相近候选，排名无法证明身份。" : "校准不可用，仅显示排名分数。"
    case "cancelled", "interrupted", "timeout": return "任务提前结束，保留已收到的采样状态。"
    default: return "请检查接口、请求状态或数字数量后重试。"
    }
  }

  var body: some View {
    Section {
      FingerprintHeading(row: row)
      ForEach(row.result.candidates.indices, id: \.self) { rank in
        candidate(row.result.candidates[rank], rank: rank)
      }
    } header: {
      Text(calibrated ? "候选排名 · 参考库内概率" : "候选排名 · 分数")
    } footer: { Text(explanation) }
    if let sequence: FingerprintResult.Sequence = row.result.sequence {
      Section("判定证据") {
        LabeledContent("符合序列假设", value: sequence.model_like ? "是" : "否")
        LabeledContent("自相关系数", value: sequence.autocorrelation.formatted(.number.precision(.fractionLength(3))))
        LabeledContent("小步长占比", value: sequence.small_step_share.formatted(.percent.precision(.fractionLength(1))))
        if let method: String = row.result.method { LabeledContent("判定方法", value: method) }
      }.font(.subheadline)
    }
    Section {
      ForEach(row.result.samples.indices, id: \.self) { i in
        sample(row.result.samples[i], index: i)
      }
    } header: { Text("样本详情") } footer: {
      Text("路由来自网关响应头。模型自报值仅供核对。仅当前批次且格式为纯数字列表时可查看临时回复。")
    }
  }

  private func candidate(_ item: FingerprintResult.Candidate, rank: Int) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      HStack(alignment: .firstTextBaseline) {
        Text("\(rank + 1)").font(.caption.bold()).foregroundStyle(.secondary)
        Text(item.display_name).font(.subheadline.weight(.medium))
        Spacer()
        if calibrated, let probability: Double = item.probability {
          Text(probability, format: .percent.precision(.fractionLength(1))).monospacedDigit()
        } else if let score: Double = item.score {
          Text(score, format: .number.precision(.fractionLength(3))).monospacedDigit()
        }
      }
      Text("\(item.family_name) · \(item.model)").font(.caption).foregroundStyle(.secondary).textSelection(.enabled)
      if calibrated, let probability: Double = item.probability {
        ProgressView(value: min(1, max(0, probability))).tint(rank == 0 ? accent : Color.secondary)
      }
    }
  }

  private func sample(_ item: FingerprintResult.Sample, index: Int) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      LabeledContent("样本 \(index + 1)", value: item.status).font(.subheadline.bold())
      LabeledContent("数字", value: "\(item.numbers)/\(item.expected)")
      if let minimum: Int = item.minimum { LabeledContent("最低数量", value: "\(minimum)") }
      if let outliers: Int = item.outliers { LabeledContent("越界数量", value: "\(outliers)") }
      if let latency: Int = item.latency { LabeledContent("首包或整包响应", value: "\(latency) ms") }
      if let elapsed: Int = item.elapsed { LabeledContent("总耗时", value: "\(elapsed) ms") }
      if let provider: String = item.provider { LabeledContent("实际供应商", value: provider) }
      LabeledContent("实际路由", value: item.route ?? "待确认")
      if let model: String = item.reported { LabeledContent("模型自报", value: model) }
      if replies.indices.contains(index), !replies[index].isEmpty {
        DisclosureGroup("查看数字回复") { Text(replies[index]).font(.caption.monospaced()).textSelection(.enabled) }
      }
    }.font(.footnote.monospacedDigit()).padding(.vertical, 3)
  }
}
