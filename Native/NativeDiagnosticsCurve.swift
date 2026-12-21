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

  func value(_ point: NativeDiagnosticsHistory.Point) -> Double? {
    switch self {
    case .fps: return point.fps
    case .cpu: return point.cpuPercent
    case .memory: return point.footprintMiB
    case .latency: return point.longestMS
    case .battery: return point.batteryPercent.map { Double($0) }
    }
  }

  func reading(_ point: NativeDiagnosticsHistory.Point?, compact: Bool = false) -> String {
    guard let point, let number = value(point) else { return "—" }
    let text: String = number.formatted(.number.precision(.fractionLength(compact ? 0 : 1)))
    return "\(text) \(unit)"
  }
}

struct NativeDiagnosticsCurve: View {
  let history: NativeDiagnosticsHistory
  let metric: NativeDiagnosticsMetric
  let seconds: Double
  let compact: Bool

  var body: some View {
    let end: Double = history.points.last?.elapsedSeconds ?? 0
    let points: ArraySlice<NativeDiagnosticsHistory.Point> = history.points.drop { end - $0.elapsedSeconds > seconds }
    let peak: Double? = points.lazy.compactMap(metric.value).max()
    let top: Double = max(1, ((peak ?? 0) * 1.08).rounded(.up))
    VStack(spacing: 4) {
      if !compact {
        HStack {
          Text("\(top.formatted()) \(metric.unit)")
          Spacer()
          if let peak { Text("峰值 \(peak.formatted(.number.precision(.fractionLength(1)))) \(metric.unit)") }
        }
      }
      Canvas { context, size in
        let width: CGFloat = max(0, size.width - 8)
        let height: CGFloat = max(0, size.height - 8)
        if !compact {
          for fraction: CGFloat in [0, 0.5, 1] {
            var line: Path = Path()
            let y: CGFloat = 4 + height * fraction
            line.move(to: CGPoint(x: 4, y: y))
            line.addLine(to: CGPoint(x: 4 + width, y: y))
            context.stroke(line, with: .color(.secondary.opacity(0.3)), style: StrokeStyle(lineWidth: 1, dash: [3, 4]))
          }
        }
        var path: Path = Path()
        var last: CGPoint?
        for point in points {
          guard let value = metric.value(point) else {
            last = nil
            continue
          }
          let position: CGPoint = CGPoint(
            x: 4 + width * CGFloat(1 - (end - point.elapsedSeconds) / seconds),
            y: 4 + height * CGFloat(1 - value / top)
          )
          if last == nil { path.move(to: position) } else { path.addLine(to: position) }
          last = position
        }
        context.stroke(path, with: .color(metric.tint), style: StrokeStyle(lineWidth: 2, lineCap: .round, lineJoin: .round))
        if let last {
          context.fill(Path(ellipseIn: CGRect(x: last.x - 3, y: last.y - 3, width: 6, height: 6)), with: .color(metric.tint))
        }
      }
      if !compact {
        HStack {
          Text("0 · \(seconds.formatted()) 秒前")
          Spacer()
          Text("最近采样")
        }
      }
    }
    .font(.caption.monospacedDigit())
    .foregroundStyle(.secondary)
    .accessibilityElement(children: .combine)
    .accessibilityLabel("\(metric.rawValue)曲线，最近 \(seconds.formatted()) 秒")
    .accessibilityValue(metric.reading(history.points.last))
  }
}
