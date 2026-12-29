import SwiftUI
import WidgetKit

private typealias SnapshotEntry = NativeWidgetEntry
private typealias Panel = NativeWidgetPanel

private struct SnapshotProvider: TimelineProvider {
  func placeholder(in context: Context) -> SnapshotEntry {
    .sample(at: Date())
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

private struct SnapshotView: View {
  @Environment(\.widgetFamily) private var family: WidgetFamily
  let panel: Panel
  let entry: SnapshotEntry

  var body: some View {
    let card: NativeWidgetCard = .init(panel: panel, entry: entry, family: family)
    if #available(iOS 17.0, *) {
      card.privacySensitive().containerBackground(for: .widget) { card.backdrop }
    } else {
      card.privacySensitive().padding(14).background(card.backdrop)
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
  var body: some WidgetConfiguration {
    StaticConfiguration(kind: "Magpie." + panel.rawValue, provider: SnapshotProvider()) { entry in
      SnapshotView(panel: panel, entry: entry)
    }
    .configurationDisplayName(Text(panel.title))
    .description("在连接页选择范围，查看上次采集的脱敏快照。")
    .supportedFamilies(panel.families)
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
