import SwiftUI
import WidgetKit

enum NativeWidgetPanel: String, CaseIterable, Identifiable {
  case status, usage, errors, overview, fleet

  var id: String { rawValue }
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
    case .status: return "antenna.radiowaves.left.and.right"
    case .usage: return "bolt.fill"
    case .errors: return "waveform.path.ecg"
    case .overview: return "chart.xyaxis.line"
    case .fleet: return "square.stack.3d.up.fill"
    }
  }
  var families: [WidgetFamily] {
    switch self {
    case .fleet: return [.systemMedium, .systemLarge]
    case .overview: return [.systemMedium]
    default: return [.systemSmall, .systemMedium]
    }
  }
  func accent(dark: Bool, errors: Int?, preview: Color? = nil) -> Color {
    if let preview, self != .errors { return preview }
    switch self {
    case .status, .fleet: return Self.jade(dark)
    case .usage: return dark ? Color(red: 0.49, green: 0.79, blue: 1) : Color(red: 0.045, green: 0.38, blue: 0.78)
    case .errors: return errors == 0 ? Self.jade(dark) : Self.rust(dark)
    case .overview: return dark ? Color(red: 0.74, green: 0.68, blue: 1) : Color(red: 0.36, green: 0.25, blue: 0.8)
    }
  }
  static func jade(_ dark: Bool) -> Color { dark ? Color(red: 0.31, green: 0.89, blue: 0.74) : Color(red: 0, green: 0.45, blue: 0.36) }
  static func rust(_ dark: Bool) -> Color { dark ? Color(red: 1, green: 0.64, blue: 0.44) : Color(red: 0.76, green: 0.26, blue: 0.075) }
}

struct NativeWidgetEntry: TimelineEntry {
  let date: Date
  let snapshot: NativeWidgetSnapshot?
  let stats: NativeRequestStatistics?
  var item: NativeWidgetSnapshot.Row? { snapshot?.rows.first { $0.id == snapshot?.selected } }
  var counts: NativeRequestStatistics.Counts? {
    if let scope = snapshot?.selected { return stats?.instances[scope] }
    return stats?.total
  }
  static func sample(at date: Date) -> Self {
    let labels: [String] = ["本机", "实例 1", "实例 2", "实例 3"]
    let rows: [NativeWidgetSnapshot.Row] = labels.enumerated().map { index, name in
      .init(id: index == 0 ? "local" : String(index), label: name, status: index == 0 ? "运行中" : index == 2 ? "连接失败" : "已连接", online: index != 2)
    }
    let total: NativeRequestStatistics.Counts = .init(calls: 1286, errors: 9, input: 96400, output: 28800, retries: 13, latestAt: date, costUSD: 2.48, lastErrorAt: date.addingTimeInterval(-420), buckets: [72, 166, 113, 361, 243, 331])
    var instances: [String: NativeRequestStatistics.Counts] = [:]
    for (i, row) in rows.enumerated() {
      instances[row.id] = .init(calls: [681, 354, 32, 219][i], errors: [1, 2, 6, 0][i])
    }
    return Self(date: date, snapshot: .init(updatedAt: date, rows: rows, selected: nil), stats: .init(updatedAt: date, total: total, instances: instances))
  }
}

struct NativeWidgetTrendLayout {
  struct Bucket: Identifiable {
    let id: Int
    let value: Int?
    let top: CGPoint
    let height: CGFloat
    let cornerRadius: CGFloat
  }

  let buckets: [Bucket]
  let barWidth: CGFloat
  let peak: Int

  var points: [CGPoint] {
    guard peak > 0 else { return [] }
    return buckets.compactMap { $0.value == nil ? nil : $0.top }
  }

  init(values: [Int], size: CGSize) {
    let samples: ArraySlice<Int> = values.prefix(6)
    let maximum: Int = max(0, samples.max() ?? 0)
    let width: CGFloat = max(0, size.width)
    let height: CGFloat = max(0, size.height)
    let gap: CGFloat = min(6, width / 12)
    let column: CGFloat = (width - 5 * gap) / 6
    let inset: CGFloat = min(3, height / 2)
    peak = maximum
    barWidth = column
    buckets = (0..<6).map { index in
      let value: Int? = index < samples.count ? max(0, samples[index]) : nil
      let fraction: CGFloat = CGFloat(value ?? 0) / CGFloat(max(1, maximum))
      let x: CGFloat = column / 2 + CGFloat(index) * (column + gap)
      let y: CGFloat = height - inset - fraction * (height - 2 * inset)
      let barHeight: CGFloat = height - y
      let radius: CGFloat = min(1.5, column / 8, barHeight / 4)
      return Bucket(id: index, value: value, top: CGPoint(x: x, y: y), height: barHeight, cornerRadius: radius)
    }
  }
}

private struct NativeWidgetSurface: View {
  @Environment(\.colorScheme) private var scheme: ColorScheme
  @Environment(\.widgetRenderingMode) private var rendering: WidgetRenderingMode
  let panel: NativeWidgetPanel
  let errors: Int?
  let previewAccent: Color?
  var body: some View {
    let dark: Bool = scheme == .dark
    let accent: Color = panel.accent(dark: dark, errors: errors, preview: previewAccent)
    ZStack {
      Color(uiColor: .systemBackground)
      if rendering == .fullColor {
        LinearGradient(colors: [accent.opacity(dark ? 0.065 : 0.02), accent.opacity(dark ? 0.19 : 0.13)], startPoint: .bottomLeading, endPoint: .topTrailing)
        RadialGradient(colors: [accent.opacity(dark ? 0.17 : 0.10), .clear], center: .topTrailing, startRadius: 0, endRadius: 150)
      }
    }
  }
}

struct NativeWidgetCard: View {
  @Environment(\.colorScheme) private var scheme: ColorScheme
  @Environment(\.widgetRenderingMode) private var rendering: WidgetRenderingMode
  let panel: NativeWidgetPanel
  let entry: NativeWidgetEntry
  let family: WidgetFamily
  var previewAccent: Color? = nil
  var small: Bool { family == .systemSmall }
  var large: Bool { family == .systemLarge }
  var rows: [NativeWidgetSnapshot.Row] { entry.snapshot?.rows ?? [] }
  var online: Int { rows.filter { $0.online == true }.count }
  var unknown: Int { rows.filter { $0.online == nil }.count }
  var stamp: Date? { panel == .status || panel == .fleet ? entry.snapshot?.updatedAt : entry.stats?.updatedAt }
  var selected: String { entry.item?.label ?? (entry.snapshot?.selected == nil ? "全部实例" : "所选实例") }
  var tint: Color { rendering == .fullColor ? panel.accent(dark: scheme == .dark, errors: entry.counts?.errors, preview: previewAccent) : .primary }
  var jade: Color { NativeWidgetPanel.jade(scheme == .dark) }
  var rust: Color { NativeWidgetPanel.rust(scheme == .dark) }
  var backdrop: some View { NativeWidgetSurface(panel: panel, errors: entry.counts?.errors, previewAccent: previewAccent) }
  var caption: Font { .system(.caption2, design: .rounded).weight(.medium) }
  var label: Font { .system(.caption, design: .rounded).weight(.semibold) }
  var body: some View {
    VStack(alignment: .leading, spacing: panel == .fleet ? (large ? 5 : 3) : (small ? 4 : 6)) {
      header
      if panel == .fleet {
        fleet
      } else {
        Spacer(minLength: 0)
        if panel == .status && !rows.isEmpty && (entry.snapshot?.selected == nil || entry.item != nil) { status }
        else if panel != .status, let data = entry.counts, data.calls > 0 { activity(data) }
        else { empty }
        Spacer(minLength: 0)
        footer
      }
    }
    .lineLimit(1).minimumScaleFactor(0.72).font(label).monospacedDigit()
    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
    .dynamicTypeSize(...DynamicTypeSize.xxLarge)
  }

  private var header: some View {
    HStack(spacing: 6) {
      Image(systemName: panel.symbol).font(.system(size: 12, weight: .bold))
        .frame(width: 23, height: 23).background(tint.opacity(0.13), in: Circle())
        .foregroundStyle(tint).widgetAccentable().accessibilityHidden(true)
      Text(panel.title).font(.system(.subheadline, design: .rounded).weight(.semibold))
      Spacer(minLength: 0)
      if !small {
        if panel == .fleet {
          Text("在线 \(online)/\(rows.count)").foregroundStyle(tint).widgetAccentable()
        } else {
          Text(selected).foregroundStyle(.secondary).font(caption).truncationMode(.middle)
        }
      }
    }
  }

  private var snapshotTime: some View {
    HStack(spacing: 3) {
      if let stamp {
        if Calendar.current.isDate(stamp, inSameDayAs: entry.date) {
          Image(systemName: "clock").font(.system(size: 9, weight: .semibold)).accessibilityHidden(true)
          Text(stamp, style: .time)
        } else { Text("已过期").foregroundStyle(rust) }
      } else { Text("待更新") }
    }.font(caption).foregroundStyle(.secondary)
  }

  private var footer: some View {
    HStack(spacing: 4) {
      if small { Text(selected).truncationMode(.middle) }
      else if panel == .errors, let date = entry.counts?.lastErrorAt {
        Text("上次失败")
        Text(date, style: .time)
      } else if panel == .overview, let counts = entry.counts {
        Text("\(tokens(counts)) Token  ·  重试 \(counts.retries)")
      } else if panel == .usage, let counts = entry.counts {
        Text("预估费用")
        Text(cost(counts)).foregroundStyle(.primary)
      } else { Text("上次快照") }
      Spacer(minLength: 0)
      snapshotTime.layoutPriority(1)
    }.font(caption).foregroundStyle(.secondary)
  }

  private func hero(_ value: String, unit: String) -> some View {
    HStack(alignment: .firstTextBaseline, spacing: 5) {
      Text(value).font(.system(size: small ? 31 : 34, weight: .bold, design: .rounded)).minimumScaleFactor(0.53)
      Text(unit).font(label).foregroundStyle(.secondary)
    }.accessibilityElement(children: .combine)
  }

  private var empty: some View {
    VStack(alignment: .leading, spacing: 5) {
      Text(panel == .status || panel == .fleet ? "等待连接" : "今天暂无记录").font(.headline)
      Text(panel == .status || panel == .fleet ? "打开 Magpie 检查实例" : "在请求时间线刷新").foregroundStyle(.secondary).lineLimit(2).font(caption)
    }
  }

  private func ring(_ value: Double, symbol: String, color: Color) -> some View {
    ZStack {
      Circle().stroke(color.opacity(0.15), lineWidth: small ? 4 : 7)
      if value > 0 {
        Circle().trim(from: 0, to: CGFloat(min(1, value)))
          .stroke(color.gradient, style: StrokeStyle(lineWidth: small ? 4 : 7, lineCap: .round))
          .rotationEffect(.degrees(-90))
      }
      Image(systemName: symbol).font(.system(size: small ? 14 : 23, weight: .bold)).foregroundStyle(color)
    }.frame(width: small ? 35 : 65, height: small ? 35 : 65)
      .padding(small ? 3 : 6).widgetAccentable().accessibilityHidden(true)
  }

  private var status: some View {
    let single: NativeWidgetSnapshot.Row? = entry.item ?? (rows.count == 1 ? rows.first : nil)
    let ratio: Double = single.map { $0.online == true ? 1.0 : 0.0 } ?? Double(online) / Double(max(rows.count, 1))
    let offline: Int = rows.count - online - unknown
    let color: Color = single?.online == false ? rust : tint
    return HStack(spacing: 5) {
      VStack(alignment: .leading, spacing: 3) {
        if let single {
          Text(single.status).font(.system(size: small ? 21 : 27, weight: .bold, design: .rounded)).minimumScaleFactor(0.6)
          if single.label != selected { Text(single.label).foregroundStyle(.secondary).truncationMode(.middle) }
        } else {
          hero("\(online)", unit: "/ \(rows.count) 在线")
          Text(small ? (unknown > 0 ? "待检查 \(unknown)" : "离线 \(offline)") : "离线 \(offline)  ·  待检查 \(unknown)").foregroundStyle(.secondary).font(caption)
        }
      }
      Spacer(minLength: 0)
      ring(ratio, symbol: ratio == 1 ? "checkmark" : ratio > 0 ? "network" : single?.online == false ? "minus" : "ellipsis", color: color)
    }
  }

  private func compact(_ n: Int) -> String {
    n < 10000 ? n.formatted() : n.formatted(.number.notation(.compactName).precision(.significantDigits(1...3)))
  }

  private func tokens(_ data: NativeRequestStatistics.Counts) -> String {
    compact(max(0, data.input) + min(max(0, data.output), Int.max - max(0, data.input)))
  }

  private func cost(_ data: NativeRequestStatistics.Counts) -> String {
    guard let amount = data.costUSD else { return "—" }
    return "$" + amount.formatted(.number.precision(.fractionLength(2...4)))
  }

  @ViewBuilder private func activity(_ data: NativeRequestStatistics.Counts) -> some View {
    let ratio: Double = Double(data.errors) / Double(max(1, data.calls))
    let rate: String = ratio.formatted(.percent.precision(.fractionLength(0...1)))
    HStack(spacing: small ? 0 : 15) {
      VStack(alignment: .leading, spacing: 3) {
        if panel == .errors {
          hero(compact(data.errors), unit: "次失败")
          Text(data.errors == 0 ? "今日暂无失败" : "失败率 \(rate)").foregroundStyle(tint).widgetAccentable()
          if small, let date = data.lastErrorAt {
            HStack(spacing: 3) {
              Text("最近")
              Text(date, style: .time)
            }.font(caption).foregroundStyle(.secondary)
          }
        } else {
          hero(compact(data.calls), unit: "次请求")
          if panel == .overview {
            Text("失败 \(data.errors)  ·  \(rate)").foregroundStyle(.secondary)
          } else {
            Text("\(tokens(data)) Token").foregroundStyle(tint).widgetAccentable()
            if small { Text("费用 \(cost(data))").font(caption).foregroundStyle(.secondary) }
          }
        }
      }
      if !small {
        Spacer(minLength: 0)
        if panel == .usage { usage(data).frame(maxWidth: 136) }
        if panel == .overview { trend(data.buckets).frame(maxWidth: 145) }
        if panel == .errors {
          VStack(alignment: .trailing, spacing: 5) {
            Text("共 \(compact(data.calls)) 次").foregroundStyle(.secondary)
            Text("重试 \(data.retries) 次")
          }.font(caption)
          ring(ratio, symbol: data.errors > 0 ? "exclamationmark" : "checkmark", color: tint)
        }
      }
    }
  }

  private func usage(_ data: NativeRequestStatistics.Counts) -> some View {
    let total: Double = Double(data.input) + Double(data.output)
    let fraction: CGFloat = total > 0 ? CGFloat(max(0, min(1, Double(data.input) / total))) : 0
    return VStack(spacing: 7) {
      metric("输入", value: compact(data.input), shade: 1)
      GeometryReader { area in
        Capsule().fill(tint.opacity(total > 0 ? 0.32 : 0.1))
          .overlay(alignment: .leading) { Rectangle().fill(tint).frame(width: area.size.width * fraction) }
          .clipShape(Capsule())
      }.frame(height: 7).widgetAccentable().accessibilityHidden(true)
      metric("输出", value: compact(data.output), shade: 0.4)
    }
  }

  private func metric(_ name: String, value: String, shade: Double) -> some View {
    HStack(spacing: 4) {
      Circle().fill(tint.opacity(shade)).frame(width: 6, height: 6).widgetAccentable()
      Text(name).foregroundStyle(.secondary)
      Spacer(minLength: 0)
      Text(value)
    }.font(caption).accessibilityElement(children: .combine)
  }

  private func trend(_ values: [Int]) -> some View {
    VStack(spacing: 4) {
      GeometryReader { area in
        let layout: NativeWidgetTrendLayout = .init(values: values, size: area.size)
        let points: [CGPoint] = layout.points
        let diameter: CGFloat = min(5.5, layout.barWidth)
        ZStack(alignment: .topLeading) {
          ForEach(layout.buckets) { bucket in
            let count: Int = bucket.value ?? 0
            let opacity: Double = count == 0 ? 0.12 : count == layout.peak ? 0.42 : 0.26
            let label: String = bucket.value.map { "\($0) 次" } ?? "暂无数据"
            Group {
              if panel == .overview {
                RoundedRectangle(cornerRadius: bucket.cornerRadius, style: .circular).fill(tint.opacity(opacity))
              } else {
                Capsule().fill(tint.opacity(opacity))
              }
            }
            .frame(width: layout.barWidth, height: bucket.height)
            .position(x: bucket.top.x, y: bucket.top.y + bucket.height / 2)
            .accessibilityLabel("\(bucket.id * 4) 点起 \(label)")
          }
          if points.count > 1 {
            Path { path in path.addLines(points) }
              .stroke(tint, style: StrokeStyle(lineWidth: 1.8, lineCap: .round, lineJoin: .round))
              .accessibilityHidden(true)
          }
          ForEach(points.indices, id: \.self) { index in
            Circle().fill(tint)
              .overlay(Circle().strokeBorder(Color(uiColor: .systemBackground), lineWidth: 1))
              .frame(width: diameter, height: diameter)
              .position(points[index])
              .accessibilityHidden(true)
          }
        }
      }.frame(height: 43).widgetAccentable()
      HStack {
        Text("00")
        Spacer()
        Text("12")
        Spacer()
        Text("24")
      }.font(.system(size: 10, weight: .medium, design: .rounded)).foregroundStyle(.secondary).accessibilityHidden(true)
    }
  }

  @ViewBuilder private var fleet: some View {
    let limit: Int = large ? 8 : 3
    if rows.isEmpty {
      Spacer(minLength: 0)
      empty
      Spacer(minLength: 0)
    } else {
      Spacer(minLength: 0)
      if large && rows.count <= 5 {
        HStack(spacing: 12) {
          VStack(alignment: .leading, spacing: 2) {
            if let data = entry.stats?.total, data.calls > 0 {
              Text("今日请求").foregroundStyle(.secondary).font(caption)
              Text(compact(data.calls)).font(.system(size: 28, weight: .bold, design: .rounded))
              Text("失败 \(data.errors)  ·  重试 \(data.retries)").font(caption).foregroundStyle(.secondary)
            } else {
              Text("在线实例").foregroundStyle(.secondary).font(caption)
              Text("\(online) / \(rows.count)").font(.system(size: 28, weight: .bold, design: .rounded))
              Text("待检查 \(unknown)").font(caption).foregroundStyle(.secondary)
            }
          }
          Spacer(minLength: 0)
          if let data = entry.stats?.total, data.calls > 0 {
            trend(data.buckets).frame(maxWidth: 132)
          } else {
            ring(Double(online) / Double(rows.count), symbol: "globe", color: tint).frame(width: 68, height: 68)
          }
        }.padding(.vertical, 4)
        Spacer(minLength: 0)
      }
      ForEach(rows.prefix(limit)) { row in
        HStack(spacing: 6) {
          Image(systemName: row.id == "local" ? "iphone" : "server.rack")
            .font(.system(size: 12, weight: .semibold)).frame(width: 18).foregroundStyle(.secondary).accessibilityHidden(true)
          Text(row.label).truncationMode(.middle)
          Spacer(minLength: 1)
          if let stats = entry.stats?.instances[row.id] {
            Text("\(compact(stats.calls)) 次").foregroundStyle(.secondary).font(caption)
          }
          HStack(spacing: 4) {
            Circle().fill(row.online == true ? jade : row.online == false ? rust : Color.secondary).frame(width: 6, height: 6).widgetAccentable()
            Text(row.status).font(caption)
          }.frame(width: 73, alignment: .leading)
        }.accessibilityElement(children: .combine)
        if large && rows.count <= 5, let stats = entry.stats, let value = stats.instances[row.id]?.calls {
          let peak: Int = max(1, rows.compactMap { stats.instances[$0.id]?.calls }.max() ?? 0)
          GeometryReader { geometry in
            Capsule().fill(tint.opacity(0.12)).overlay(alignment: .leading) {
              Capsule().fill(tint.opacity(0.84)).frame(width: geometry.size.width * CGFloat(max(0, value)) / CGFloat(peak))
            }
          }.frame(height: 4).widgetAccentable().accessibilityHidden(true)
          if rows.count < 5 { Spacer(minLength: 0) }
        } else if large && row.id != rows.prefix(limit).last?.id { Divider() }
      }
      Spacer(minLength: 0)
    }
    HStack {
      Text(rows.count > limit ? "另有 \(rows.count - limit) 个实例" : "共 \(rows.count) 个实例")
      Spacer()
      snapshotTime
    }.font(caption).foregroundStyle(.secondary)
  }
}
