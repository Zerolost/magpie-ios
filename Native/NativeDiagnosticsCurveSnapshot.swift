import Foundation

struct NativeDiagnosticsCurveSnapshot {
  struct Sample: Equatable {
    let elapsedSeconds: Double
    let value: Double
  }

  let seconds: Double
  let endSeconds: Double
  let upperBound: Double
  let ticks: [Double]
  let segments: [[Sample]]
  let latestValue: Double?
  let minimum: Double?
  let maximum: Double?
  let sampleCount: Int

  init(history: NativeDiagnosticsHistory, metric: NativeDiagnosticsMetric, seconds requestedSeconds: Double) {
    let seconds: Double = requestedSeconds.isFinite && requestedSeconds > 0 ? min(120, max(0.5, requestedSeconds)) : 30
    let elapsed: Double = history.points.last?.elapsedSeconds ?? 0
    let end: Double = elapsed.isFinite ? elapsed : 0
    let start: Double = end - seconds
    var segments: [[Sample]] = []
    var current: [Sample] = []
    var minimum: Double?
    var maximum: Double?
    var count: Int = 0
    let interval: Double = history.sampling.intervalSeconds
    let maximumGap: Double = interval.isFinite && interval > 0 ? interval * 2.5 : .infinity
    for point: NativeDiagnosticsHistory.Point in history.points {
      guard point.elapsedSeconds.isFinite, point.elapsedSeconds >= start, point.elapsedSeconds <= end else { continue }
      guard let value: Double = metric.value(point) else {
        if !current.isEmpty { segments.append(current) }
        current = []
        continue
      }
      if let previous: Sample = current.last,
         point.elapsedSeconds <= previous.elapsedSeconds || point.elapsedSeconds - previous.elapsedSeconds > maximumGap {
        segments.append(current)
        current = []
      }
      current.append(Sample(elapsedSeconds: point.elapsedSeconds, value: value))
      count += 1
      minimum = min(minimum ?? value, value)
      maximum = max(maximum ?? value, value)
    }
    if !current.isEmpty { segments.append(current) }
    let upperBound: Double = Self.scaleTop(metric: metric, peak: maximum)
    self.seconds = seconds
    endSeconds = end
    self.upperBound = upperBound
    ticks = (0...4).map { Double($0) / 4 * upperBound }
    self.segments = segments
    latestValue = current.last?.value
    self.minimum = minimum
    self.maximum = maximum
    sampleCount = count
  }

  private static func scaleTop(metric: NativeDiagnosticsMetric, peak: Double?) -> Double {
    let maximum: Double = peak ?? 0
    let baseline: Double
    switch metric {
    case .battery: return 100
    case .fps:
      if maximum <= 60 { return 60 }
      if maximum <= 120 { return 120 }
      baseline = 120
    case .cpu:
      if maximum <= 100 { return 100 }
      baseline = 100
    case .memory: baseline = 1
    case .latency: baseline = 20
    }
    let padded: Double = maximum <= Double.greatestFiniteMagnitude / 1.1 ? maximum * 1.1 : maximum
    let step: Double = max(baseline, padded) / 4
    let power: Double = pow(10, floor(log10(step)))
    let fraction: Double = step / power
    let nice: Double = [1.0, 2.0, 2.5, 5.0, 10.0].first { $0 >= fraction } ?? 10
    let top: Double = nice * power * 4
    return top.isFinite ? top : Double.greatestFiniteMagnitude
  }
}
