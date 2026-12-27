import SwiftUI

enum NativeDiagnosticsMetric: String, CaseIterable {
  case fps = "帧率"
  case cpu = "CPU"
  case memory = "内存"
  case latency = "最长间隔"
  case battery = "电量"

  static func available(_ sampling: NativeDiagnosticsSampling) -> [Self] {
    allCases.filter { metric in
      switch metric {
      case .fps, .latency: return sampling.frames
      case .cpu: return sampling.cpu
      case .memory: return sampling.memory
      case .battery: return sampling.battery
      }
    }
  }

  var unit: String {
    switch self {
    case .fps: return "FPS"
    case .cpu, .battery: return "%"
    case .memory: return "MiB"
    case .latency: return "ms"
    }
  }

  var tint: Color {
    switch self {
    case .fps: return .indigo
    case .cpu: return .teal
    case .memory: return .purple
    case .latency: return .orange
    case .battery: return .green
    }
  }

  func resolved(for sampling: NativeDiagnosticsSampling) -> Self {
    let available: [Self] = Self.available(sampling)
    return available.contains(self) ? self : available.first ?? self
  }

  func value(_ point: NativeDiagnosticsHistory.Point) -> Double? {
    let raw: Double?
    switch self {
    case .fps: raw = point.fps
    case .cpu: raw = point.cpuPercent
    case .memory: raw = point.footprintMiB
    case .latency: raw = point.longestMS
    case .battery: raw = point.batteryPercent.map { Double($0) }
    }
    guard let raw, raw.isFinite, raw >= 0, self != .battery || raw <= 100 else { return nil }
    return raw
  }

  func formatted(_ value: Double, compact: Bool = false) -> String {
    let digits: Int = compact || self == .battery ? 0 : 1
    let text: String = value.formatted(.number.precision(.fractionLength(digits)))
    return "\(text) \(unit)"
  }

  func reading(_ point: NativeDiagnosticsHistory.Point?, compact: Bool = false) -> String {
    guard let point, let number: Double = value(point) else { return "—" }
    return formatted(number, compact: compact)
  }
}

struct NativeDiagnosticsCurve: View {
  let snapshot: NativeDiagnosticsCurveSnapshot
  let metric: NativeDiagnosticsMetric
  let compact: Bool
  @Environment(\.colorSchemeContrast) private var contrast: ColorSchemeContrast
  @Environment(\.accessibilityReduceTransparency) private var solid: Bool
  @Environment(\.dynamicTypeSize) private var typeSize: DynamicTypeSize
  @ScaledMetric(relativeTo: .caption) private var tickHeight: CGFloat = 18

  private var summary: String {
    guard let minimum: Double = snapshot.minimum, let maximum: Double = snapshot.maximum else { return "暂无有效样本" }
    let latest: String = snapshot.latestValue.map { metric.formatted($0) } ?? "不可用"
    return "最近读数 \(latest)，最低 \(metric.formatted(minimum))，最高 \(metric.formatted(maximum))，共 \(snapshot.sampleCount) 个有效样本"
  }

  var body: some View {
    Group {
      if snapshot.sampleCount == 0 {
        Text(snapshot.endSeconds == 0 ? "暂无采样点" : "暂无有效读数")
          .foregroundStyle(.secondary)
          .frame(maxWidth: .infinity)
      } else if compact {
        plot
      } else {
        fullChart
      }
    }
    .font(.caption.monospacedDigit())
    .frame(minHeight: compact ? 0 : 172)
    .accessibilityElement(children: .ignore)
    .accessibilityLabel("\(metric.rawValue)曲线，最近 \(snapshot.seconds.formatted()) 秒")
    .accessibilityValue(summary)
    .accessibilityIdentifier(compact ? "magpie.diagnostics.sparkline" : "magpie.diagnostics.chart")
  }

  private var fullChart: some View {
    let ticks: [Double] = typeSize.isAccessibilitySize ? [snapshot.upperBound, snapshot.upperBound / 2, 0] : Array(snapshot.ticks.reversed())
    return VStack(spacing: 8) {
      HStack(spacing: 8) {
        plot.padding(.vertical, tickHeight / 2 - 6)
        VStack(alignment: .trailing, spacing: 0) {
          ForEach(ticks, id: \.self) { (tick: Double) in
            Text(tick.formatted(.number.precision(.fractionLength(0...2))))
              .frame(height: tickHeight)
            if tick > 0 { Spacer(minLength: 0) }
          }
        }
        .fixedSize(horizontal: true, vertical: false)
      }
      .frame(height: max(146, tickHeight * CGFloat(ticks.count + 1)))
      HStack {
        Text("\(snapshot.seconds.formatted()) 秒前")
        Spacer()
        Text("最近采样")
      }
      if let low: Double = snapshot.minimum, let high: Double = snapshot.maximum {
        ViewThatFits(in: .horizontal) {
          HStack {
            Text("最低 \(metric.formatted(low))")
            Spacer()
            Text("最高 \(metric.formatted(high))")
          }
          VStack(alignment: .leading, spacing: 4) {
            Text("最低 \(metric.formatted(low))")
            Text("最高 \(metric.formatted(high))")
          }.frame(maxWidth: .infinity, alignment: .leading)
        }
        .font(.footnote.weight(.medium).monospacedDigit())
        .foregroundStyle(.primary)
      }
    }
    .foregroundStyle(.secondary)
  }

  private func position(_ sample: NativeDiagnosticsCurveSnapshot.Sample, in box: CGRect) -> CGPoint {
    let offset: Double = (snapshot.endSeconds - sample.elapsedSeconds) / snapshot.seconds
    return CGPoint(
      x: box.maxX - box.width * CGFloat(offset),
      y: box.maxY - box.height * CGFloat(sample.value / snapshot.upperBound)
    )
  }

  private var plot: some View {
    let tint: Color = contrast == .increased ? .primary : metric.tint
    let shaded: Bool = !solid && contrast != .increased
    let weight: CGFloat = compact ? 1.8 : 2.5
    return Canvas { context, size in
      let inset: CGFloat = compact ? 4 : 6
      let box: CGRect = CGRect(origin: .zero, size: size).insetBy(dx: inset, dy: inset)
      guard size.width > 2 * inset, size.height > 2 * inset else { return }
      if !compact {
        for tick: Double in snapshot.ticks {
          let y: CGFloat = box.maxY - box.height * CGFloat(tick / snapshot.upperBound)
          var grid: Path = Path()
          grid.move(to: CGPoint(x: box.minX, y: y))
          grid.addLine(to: CGPoint(x: box.maxX, y: y))
          let style: StrokeStyle = StrokeStyle(lineWidth: 0.8, dash: tick == 0 ? [] : [3, 4])
          context.stroke(grid, with: .color(.secondary.opacity(shaded ? 0.3 : 0.6)), style: style)
        }
      }
      let gradient: Gradient = Gradient(colors: [tint.opacity(0.26), tint.opacity(0.025)])
      let fill: GraphicsContext.Shading = .linearGradient(gradient, startPoint: CGPoint(x: 0, y: box.minY), endPoint: CGPoint(x: 0, y: box.maxY))
      for segment: [NativeDiagnosticsCurveSnapshot.Sample] in snapshot.segments {
        guard let first: NativeDiagnosticsCurveSnapshot.Sample = segment.first else { continue }
        let start: CGPoint = position(first, in: box)
        var last: CGPoint = start
        var line: Path = Path()
        line.move(to: start)
        for sample: NativeDiagnosticsCurveSnapshot.Sample in segment.dropFirst() {
          last = position(sample, in: box)
          line.addLine(to: last)
        }
        if shaded && segment.count > 1 {
          var area: Path = line
          area.addLine(to: CGPoint(x: last.x, y: box.maxY))
          area.addLine(to: CGPoint(x: start.x, y: box.maxY))
          area.closeSubpath()
          context.fill(area, with: fill)
        }
        context.stroke(line, with: .color(tint), style: StrokeStyle(lineWidth: weight, lineCap: .round, lineJoin: .round))
        let latest: Bool = segment.last?.elapsedSeconds == snapshot.endSeconds
        if latest || segment.count == 1 {
          let radius: CGFloat = latest ? (compact ? 2.8 : 4) : 2
          let marker: Path = Path(ellipseIn: CGRect(x: last.x - radius, y: last.y - radius, width: radius * 2, height: radius * 2))
          if latest && !compact { context.stroke(marker, with: .color(NativePalette.card), lineWidth: 4) }
          context.fill(marker, with: .color(tint))
        }
      }
    }
  }
}
