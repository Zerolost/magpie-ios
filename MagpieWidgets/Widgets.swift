import SwiftUI
import WidgetKit

private struct SnapshotEntry: TimelineEntry {
  let date: Date
  let snapshot: NativeWidgetSnapshot?
  let stats: NativeRequestStatistics?

  var scope: String? { snapshot?.selected }
  var item: NativeWidgetSnapshot.Row? { snapshot?.rows.first { $0.id == scope } }
  var counts: NativeRequestStatistics.Counts? {
    if let scope { return stats?.instances[scope] }
    return stats?.total
  }
}

private struct SnapshotProvider: TimelineProvider {
  func placeholder(in context: Context) -> SnapshotEntry {
    let now = Date()
    let counts = NativeRequestStatistics.Counts(calls: 126, errors: 2, input: 13200, output: 4100, latestAt: now, costUSD: 0.21, lastErrorAt: now, buckets: [4, 16, 10, 46, 28, 22])
    return SnapshotEntry(date: now, snapshot: .init(updatedAt: now, rows: [.init(id: "local", label: "本机", status: "运行中", online: true)], selected: nil), stats: .init(updatedAt: now, total: counts, instances: ["local": counts]))
  }

  private func current() -> SnapshotEntry {
    let now = Date()
    let stats = NativeRequestStatistics.sharedURL.flatMap { NativeRequestStatistics.read(from: $0, now: now) }
    return SnapshotEntry(date: now, snapshot: .read(), stats: stats)
  }

  func getSnapshot(in context: Context, completion: @escaping (SnapshotEntry) -> Void) {
    completion(context.isPreview ? placeholder(in: context) : current())
  }

  func getTimeline(in context: Context, completion: @escaping (Timeline<SnapshotEntry>) -> Void) {
    let entry = current()
    let midnight = Calendar.current.dateInterval(of: .day, for: entry.date)?.end ?? entry.date.addingTimeInterval(3600)
    let reset = SnapshotEntry(date: midnight, snapshot: entry.snapshot, stats: nil)
    completion(Timeline(entries: [entry, reset], policy: .after(min(midnight, entry.date.addingTimeInterval(3600)))))
  }
}

private enum Panel: String {
  case status, usage, errors, overview, fleet

  var title: String {
    switch self {
    case .status: return "实例状态"
    case .usage: return "今日用量"
    case .errors: return "近期失败"
    case .overview: return "今日概览"
    case .fleet: return "多实例看板"
    }
  }

  var symbol: String {
    switch self {
    case .status: return "network"
    case .usage: return "chart.bar.fill"
    case .errors: return "exclamationmark.circle"
    case .overview: return "waveform.path.ecg"
    case .fleet: return "square.stack.3d.up"
    }
  }
}

private struct SnapshotView: View {
  @Environment(\.widgetFamily) private var family
  let panel: Panel
  let entry: SnapshotEntry

  private var rows: [NativeWidgetSnapshot.Row] { entry.snapshot?.rows ?? [] }
  private var counts: NativeRequestStatistics.Counts? { entry.counts }
  private var timestamp: Date? {
    panel == .status || panel == .fleet ? entry.snapshot?.updatedAt : entry.stats?.updatedAt
  }
  private var accent: Color { panel == .errors && (counts?.errors ?? 0) > 0 ? .orange : .indigo }

  private func figure(_ text: String) -> some View {
    Text(text).font(.system(.title, design: .rounded).bold()).monospacedDigit().minimumScaleFactor(0.55)
  }

  private func trend(_ buckets: [Int]) -> some View {
    let peak = max(1, buckets.max() ?? 1)
    return HStack(alignment: .bottom, spacing: 4) {
      ForEach(Array(buckets.prefix(6).enumerated()), id: \.offset) { index, count in
        Capsule().fill(accent.opacity(count > 0 ? 0.85 : 0.18))
          .frame(height: max(3, 25 * CGFloat(count) / CGFloat(peak)))
          .accessibilityLabel("\(index * 4) 点起 \(count) 次")
      }
    }.frame(height: 25, alignment: .bottom)
  }

  @ViewBuilder private var details: some View {
    if rows.isEmpty {
      Text("请打开 Magpie\n更新实例快照").lineLimit(2)
    } else if panel == .fleet {
      let limit = family == .systemLarge ? 8 : 3
      ForEach(rows.prefix(limit)) { row in
        HStack {
          Circle().fill(row.online == true ? Color.green : .secondary).frame(width: 7, height: 7)
          Text(row.label).bold()
          Spacer()
          Text(row.status).foregroundStyle(.secondary)
          if let stats = entry.stats?.instances[row.id] { Text("\(stats.calls) 次").monospacedDigit() }
        }
      }
      if rows.count > limit { Text("另有 \(rows.count - limit) 个实例").font(.caption2) }
    } else if panel == .status {
      if let row = entry.item {
        figure(row.status)
      } else {
        figure("\(rows.filter { $0.online == true }.count) / \(rows.count)")
        Text("上次检查为在线").foregroundStyle(.secondary)
      }
    } else if let counts, counts.calls > 0 {
      switch panel {
      case .usage:
        figure("\(counts.calls) 次")
        Text("\((counts.input + counts.output).formatted(.number.notation(.compactName))) Token")
        Text(counts.costUSD.map { $0.formatted(.currency(code: "USD").precision(.fractionLength(2...4))) } ?? "费用 —").foregroundStyle(.secondary)
      case .errors:
        figure("\(counts.errors) 次")
        if let date = counts.lastErrorAt { Text(date, style: .relative) } else { Text("今日暂无失败") }
      case .overview:
        HStack {
          figure("\(counts.calls) 次")
          Spacer()
          Text("失败 \(counts.errors) · \((Double(counts.errors) / Double(counts.calls)).formatted(.percent.precision(.fractionLength(1))))")
        }
        Text("\(counts.input + counts.output) Token · 重试 \(counts.retries) 次")
        trend(counts.buckets)
      default: EmptyView()
      }
    } else {
      Text("暂无今日记录\n在请求时间线刷新").lineLimit(2)
    }
  }

  private var content: some View {
    VStack(alignment: .leading, spacing: 4) {
      HStack {
        Image(systemName: panel.symbol).foregroundStyle(accent).widgetAccentable()
        Text(panel.title).fontWeight(.semibold)
        Spacer(minLength: 1)
        if panel != .fleet && (entry.item != nil || family != .systemSmall) {
          Text(entry.item?.label ?? "全部").font(.caption2).foregroundStyle(.secondary)
        }
      }
      Spacer(minLength: 0)
      details
      Spacer(minLength: 0)
      if let timestamp {
        HStack(spacing: 3) {
          Text(panel == .fleet ? "状态快照" : "快照")
          Text(timestamp, style: .time)
          if !Calendar.current.isDate(timestamp, inSameDayAs: entry.date) { Text("已过期") }
        }.font(.caption2).foregroundStyle(.secondary)
      }
    }
    .font(.caption).lineLimit(1).minimumScaleFactor(0.7)
    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
    .privacySensitive()
  }

  var body: some View {
    if #available(iOS 17.0, *) {
      content.containerBackground(for: .widget) { Color(uiColor: .systemBackground) }
    } else {
      content.padding(14).background(Color(uiColor: .systemBackground))
    }
  }
}

private protocol PanelDefinition {
  static var panel: Panel { get }
}

private enum StatusPanel: PanelDefinition { static let panel = Panel.status }
private enum UsagePanel: PanelDefinition { static let panel = Panel.usage }
private enum ErrorsPanel: PanelDefinition { static let panel = Panel.errors }
private enum OverviewPanel: PanelDefinition { static let panel = Panel.overview }
private enum FleetPanel: PanelDefinition { static let panel = Panel.fleet }

private struct DashboardWidget<Definition: PanelDefinition>: Widget {
  private var panel: Panel { Definition.panel }
  private var families: [WidgetFamily] {
    switch panel {
    case .fleet: return [.systemMedium, .systemLarge]
    case .overview: return [.systemMedium]
    default: return [.systemSmall, .systemMedium]
    }
  }

  var body: some WidgetConfiguration {
    StaticConfiguration(kind: "Magpie." + panel.rawValue, provider: SnapshotProvider()) { entry in
      SnapshotView(panel: panel, entry: entry)
    }
    .configurationDisplayName(Text(panel.title))
    .description("在连接页选择范围，查看上次采集的脱敏快照。")
    .supportedFamilies(families)
  }
}

@main
struct MagpieWidgets: WidgetBundle {
  var body: some Widget {
    DashboardWidget<StatusPanel>()
    DashboardWidget<UsagePanel>()
    DashboardWidget<ErrorsPanel>()
    DashboardWidget<OverviewPanel>()
    DashboardWidget<FleetPanel>()
  }
}
