import Foundation

struct NativeDiagnosticsSampling: Equatable, Encodable {
  var frames: Bool = false
  var cpu: Bool = false
  var memory: Bool = false
  var thermal: Bool = false
  var lowPower: Bool = false
  var battery: Bool = false
  var preferredFPS: Int = 0
  var intervalSeconds: Double = 1
  var slowThresholdMS: Int = 0

  var isEmpty: Bool { !frames && !cpu && !memory && !thermal && !lowPower && !battery }
}

struct NativeDiagnosticsFrames {
  let seconds: Double
  let count: Int
  let slow: Int?
  let longestMS: Double
}

struct NativeDiagnosticsWindow {
  private var start: Double?
  private var previous: Double?
  private var count: Int = 0
  private var slow: Int = 0
  private var longestMS: Double = 0

  private let sampling: NativeDiagnosticsSampling

  init(sampling: NativeDiagnosticsSampling) {
    self.sampling = sampling
  }

  mutating func record(_ timestamp: Double) -> NativeDiagnosticsFrames? {
    guard timestamp.isFinite else { return nil }
    guard let start, let previous else {
      self.start = timestamp
      self.previous = timestamp
      return nil
    }
    guard timestamp > previous else { return nil }
    let gap: Double = (timestamp - previous) * 1_000
    self.previous = timestamp
    count += 1
    longestMS = max(gap, longestMS)
    if sampling.slowThresholdMS > 0 && gap > Double(sampling.slowThresholdMS) + 0.0001 { slow += 1 }
    let seconds: Double = timestamp - start
    guard seconds + 0.000001 >= sampling.intervalSeconds else { return nil }
    let frames: NativeDiagnosticsFrames = NativeDiagnosticsFrames(
      seconds: seconds, count: count, slow: sampling.slowThresholdMS > 0 ? slow : nil, longestMS: longestMS
    )
    self = NativeDiagnosticsWindow(sampling: sampling)
    self.start = timestamp
    self.previous = timestamp
    return frames
  }
}

struct NativeDiagnosticsCPU {
  let wallSeconds: Double
  let processSeconds: Double

  func percent(since previous: Self?) -> Double? {
    guard let previous, wallSeconds > previous.wallSeconds, processSeconds >= previous.processSeconds else { return nil }
    return (processSeconds - previous.processSeconds) * 100 / (wallSeconds - previous.wallSeconds)
  }
}

enum NativeDiagnosticsThermal: String, Encodable {
  case nominal = "正常"
  case fair = "轻度"
  case serious = "严重"
  case critical = "危急"
  case unknown = "未知"
}

struct NativeDiagnosticsHistory: Encodable {
  struct Point: Encodable {
    let elapsedSeconds: Double
    let fps: Double?
    let cpuPercent: Double?
    let footprintMiB: Double?
    let slowIntervals: Int?
    let longestMS: Double?
    let thermal: NativeDiagnosticsThermal?
    let lowPower: Bool?
    let batteryPercent: Int?
  }

  let sampling: NativeDiagnosticsSampling
  private(set) var points: [Point] = []
  private(set) var totalIntervals: Int?
  private(set) var totalSlow: Int?
  private(set) var longestMS: Double?
  var memoryWarnings: Int?

  init(sampling: NativeDiagnosticsSampling) {
    self.sampling = sampling
    if sampling.memory { memoryWarnings = 0 }
  }

  mutating func append(_ frames: NativeDiagnosticsFrames?, timerSeconds: Double = 0, cpu: Double?, footprint: Double?, thermal: NativeDiagnosticsThermal?, lowPower: Bool?, battery: Int?) {
    let duration: Double = frames?.seconds ?? timerSeconds
    guard duration.isFinite, duration > 0, !sampling.isEmpty else { return }
    let elapsed: Double = (points.last?.elapsedSeconds ?? 0) + duration
    points.append(Point(
      elapsedSeconds: elapsed, fps: frames.map { Double($0.count) / duration }, cpuPercent: cpu,
      footprintMiB: footprint, slowIntervals: frames?.slow, longestMS: frames?.longestMS,
      thermal: thermal, lowPower: lowPower, batteryPercent: battery
    ))
    while let first = points.first, points.count > 241 || elapsed - first.elapsedSeconds > 120 {
      points.removeFirst()
    }
    if let frames {
      totalIntervals = (totalIntervals ?? 0) + frames.count
      if let slow = frames.slow { totalSlow = (totalSlow ?? 0) + slow }
      longestMS = max(longestMS ?? 0, frames.longestMS)
    }
  }

  func export() throws -> String {
    let encoder: JSONEncoder = JSONEncoder()
    encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
    return String(decoding: try encoder.encode(self), as: UTF8.self)
  }
}
