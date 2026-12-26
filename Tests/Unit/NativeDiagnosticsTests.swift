import XCTest
@testable import Magpie

final class NativeDiagnosticsTests: XCTestCase {
  func testIntervalsAreNotCallbacksAndWindowsShareOnlyTheirBoundary() throws {
    let sampling: NativeDiagnosticsSampling = NativeDiagnosticsSampling(frames: true, slowThresholdMS: 50)
    var window: NativeDiagnosticsWindow = NativeDiagnosticsWindow(sampling: sampling)
    for index: Int in 0..<60 {
      XCTAssertNil(window.record(Double(index) / 60))
    }
    let first: NativeDiagnosticsFrames = try XCTUnwrap(window.record(1))
    XCTAssertEqual(first.count, 60)
    XCTAssertEqual(first.seconds, 1, accuracy: 0.00001)
    XCTAssertEqual(first.slow, 0)
    XCTAssertNil(window.record(.nan))
    XCTAssertNil(window.record(1))
    XCTAssertNil(window.record(0.5))
    XCTAssertNil(window.record(1.05))
    let next: NativeDiagnosticsFrames = try XCTUnwrap(window.record(2.25))
    XCTAssertEqual(next.count, 2)
    XCTAssertEqual(next.slow, 1)
    XCTAssertEqual(next.longestMS, 1_200, accuracy: 0.00001)
    XCTAssertEqual(next.seconds, 1.25)
  }

  func testSlowCountingCanBeDisabledAndNewBaselineExcludesBackgroundGap() throws {
    let sampling: NativeDiagnosticsSampling = NativeDiagnosticsSampling(frames: true, intervalSeconds: 0.5, slowThresholdMS: 0)
    var window: NativeDiagnosticsWindow = NativeDiagnosticsWindow(sampling: sampling)
    XCTAssertNil(window.record(1))
    window = NativeDiagnosticsWindow(sampling: sampling)
    XCTAssertNil(window.record(100))
    let frames: NativeDiagnosticsFrames = try XCTUnwrap(window.record(100.5))
    XCTAssertEqual(frames.longestMS, 500)
    XCTAssertNil(frames.slow)
  }

  func testCPUCountsAllCoresAndRejectsInvalidBaselines() {
    let old: NativeDiagnosticsCPU = NativeDiagnosticsCPU(wallSeconds: 5, processSeconds: 2)
    let new: NativeDiagnosticsCPU = NativeDiagnosticsCPU(wallSeconds: 7, processSeconds: 5)
    XCTAssertEqual(new.percent(since: old), 150)
    XCTAssertNil(new.percent(since: nil))
    XCTAssertNil(old.percent(since: old))
    XCTAssertNil(old.percent(since: new))
    XCTAssertNil(new.percent(since: NativeDiagnosticsCPU(wallSeconds: 6, processSeconds: 6)))
  }

  func testOptInSamplingWithoutFrames() throws {
    let initial: NativeDiagnosticsSampling = NativeDiagnosticsSampling()
    XCTAssertTrue(initial.isEmpty)
    XCTAssertEqual(initial.slowThresholdMS, 0)
    XCTAssertTrue(NativeDiagnosticsMetric.available(initial).isEmpty)
    let sampling: NativeDiagnosticsSampling = NativeDiagnosticsSampling(battery: true)
    XCTAssertEqual(NativeDiagnosticsMetric.available(sampling), [.battery])
    var history: NativeDiagnosticsHistory = NativeDiagnosticsHistory(sampling: sampling)
    history.append(nil, timerSeconds: 1.1, cpu: nil, footprint: nil, thermal: nil, lowPower: nil, battery: 63)
    let point: NativeDiagnosticsHistory.Point = try XCTUnwrap(history.points.first)
    XCTAssertEqual(point.batteryPercent, 63)
    XCTAssertEqual(point.elapsedSeconds, 1.1)
    XCTAssertNil(point.fps)
    XCTAssertNil(point.longestMS)
    XCTAssertNil(point.lowPower)
    XCTAssertNil(history.totalIntervals)
    XCTAssertNil(history.totalSlow)
    XCTAssertNil(history.memoryWarnings)
    let report: String = try history.export()
    XCTAssertFalse(report.contains("\"totalIntervals\""))
    XCTAssertFalse(report.contains("\"memoryWarnings\""))
  }

  func testChartUsesOnlyEnabledMetricsAndRestoresPreferredMetric() {
    let selected: NativeDiagnosticsMetric = .latency
    var sampling: NativeDiagnosticsSampling = NativeDiagnosticsSampling(frames: true, cpu: true, memory: true, battery: true)
    XCTAssertEqual(NativeDiagnosticsMetric.available(sampling), [.fps, .cpu, .memory, .latency, .battery])
    XCTAssertEqual(selected.resolved(for: sampling), selected)
    sampling.frames = false
    XCTAssertEqual(selected.resolved(for: sampling), .cpu)
    sampling.frames = true
    XCTAssertEqual(selected.resolved(for: sampling), selected)
    XCTAssertTrue(NativeDiagnosticsMetric.available(NativeDiagnosticsSampling(thermal: true, lowPower: true)).isEmpty)
    XCTAssertEqual(NativeDiagnosticsMetric.allCases.map(\.unit), ["FPS", "%", "MiB", "ms", "%"])
  }

  func testChartSeparatesMissingSamplesAndDelayedUpdatesAndDoesNotReviveLastReading() {
    var history: NativeDiagnosticsHistory = NativeDiagnosticsHistory(sampling: NativeDiagnosticsSampling(cpu: true))
    let values: [Double?] = [32, 144, nil, 0, 173.5, -1, Double.infinity, Double.nan, nil]
    for (index, value) in values.enumerated() {
      history.append(nil, timerSeconds: index == 4 ? 4 : 1, cpu: value, footprint: nil, thermal: nil, lowPower: nil, battery: nil)
    }
    let snapshot: NativeDiagnosticsCurveSnapshot = NativeDiagnosticsCurveSnapshot(history: history, metric: .cpu, seconds: 15)
    XCTAssertEqual(snapshot.segments.map { $0.map(\.value) }, [[32, 144], [0], [173.5]])
    XCTAssertEqual(snapshot.sampleCount, 4)
    XCTAssertEqual(snapshot.endSeconds, 12)
    XCTAssertNil(snapshot.latestValue)
    XCTAssertEqual(snapshot.minimum, 0)
    XCTAssertEqual(snapshot.maximum, 173.5)
    XCTAssertGreaterThanOrEqual(snapshot.upperBound, 173.5)
    XCTAssertEqual(snapshot.ticks.first, 0)
    XCTAssertEqual(snapshot.ticks.last, snapshot.upperBound)
    XCTAssertEqual(NativeDiagnosticsMetric.cpu.reading(history.points.last), "—")
  }

  func testChartWindowIncludesBoundaryAndUsesElapsedTimeNotIndices() {
    let sampling: NativeDiagnosticsSampling = NativeDiagnosticsSampling(memory: true, intervalSeconds: 5)
    var history: NativeDiagnosticsHistory = NativeDiagnosticsHistory(sampling: sampling)
    for value: Double in [500, 6.5, 5, 7.25, 4] {
      history.append(nil, timerSeconds: 5, cpu: nil, footprint: value, thermal: nil, lowPower: nil, battery: nil)
    }
    let recent: NativeDiagnosticsCurveSnapshot = NativeDiagnosticsCurveSnapshot(history: history, metric: .memory, seconds: 15)
    XCTAssertEqual(recent.segments.first?.map(\.elapsedSeconds), [10, 15, 20, 25])
    XCTAssertEqual(recent.maximum, 7.25)
    XCTAssertEqual(recent.minimum, 4)
    XCTAssertEqual(recent.latestValue, 4)
    XCTAssertEqual(NativeDiagnosticsCurveSnapshot(history: history, metric: .memory, seconds: 30).maximum, 500)
    XCTAssertEqual(NativeDiagnosticsCurveSnapshot(history: history, metric: .memory, seconds: 600).seconds, 120)
  }

  func testEmptySingleAndUnavailableBatterySamples() {
    var history: NativeDiagnosticsHistory = NativeDiagnosticsHistory(sampling: NativeDiagnosticsSampling(battery: true))
    let empty: NativeDiagnosticsCurveSnapshot = NativeDiagnosticsCurveSnapshot(history: history, metric: .battery, seconds: .nan)
    XCTAssertEqual(empty.seconds, 30)
    XCTAssertTrue(empty.segments.isEmpty)
    XCTAssertEqual(empty.sampleCount, 0)
    XCTAssertNil(empty.latestValue)
    XCTAssertNil(empty.minimum)
    XCTAssertNil(empty.maximum)
    for battery: Int in [-1, 101, 66] {
      history.append(nil, timerSeconds: 1, cpu: nil, footprint: nil, thermal: nil, lowPower: nil, battery: battery)
    }
    let single: NativeDiagnosticsCurveSnapshot = NativeDiagnosticsCurveSnapshot(history: history, metric: .battery, seconds: 30)
    XCTAssertEqual(single.ticks, [0, 25, 50, 75, 100])
    XCTAssertEqual(single.segments, [[.init(elapsedSeconds: 3, value: 66)]])
    XCTAssertEqual(single.latestValue, 66)
    XCTAssertEqual(single.sampleCount, 1)
  }

  func testExportContainsOnlyBoundedReadingsAndSessionTotals() throws {
    let sampling: NativeDiagnosticsSampling = NativeDiagnosticsSampling(
      frames: true, cpu: true, memory: true, thermal: true, lowPower: true, battery: true,
      intervalSeconds: 0.5, slowThresholdMS: 50
    )
    var history: NativeDiagnosticsHistory = NativeDiagnosticsHistory(sampling: sampling)
    let frames: NativeDiagnosticsFrames = NativeDiagnosticsFrames(seconds: 0.5, count: 28, slow: 1, longestMS: 55)
    for _ in 0..<500 {
      history.append(frames, cpu: 125, footprint: 90, thermal: .nominal, lowPower: false, battery: 92)
    }
    XCTAssertEqual(history.points.count, 241)
    XCTAssertEqual(history.points.first?.elapsedSeconds, 130)
    XCTAssertEqual(history.points.last?.fps, 56)
    XCTAssertEqual(history.totalIntervals, 14_000)
    XCTAssertEqual(history.totalSlow, 500)
    let json: Any = try JSONSerialization.jsonObject(with: Data(history.export().utf8))
    let report: [String: Any] = try XCTUnwrap(json as? [String: Any])
    XCTAssertEqual(Set(report.keys), ["sampling", "points", "totalIntervals", "totalSlow", "longestMS", "memoryWarnings"])
    let samples: [[String: Any]] = try XCTUnwrap(report["points"] as? [[String: Any]])
    let point: [String: Any] = try XCTUnwrap(samples.first)
    XCTAssertEqual(Set(point.keys), ["elapsedSeconds", "fps", "cpuPercent", "footprintMiB", "slowIntervals", "longestMS", "thermal", "lowPower", "batteryPercent"])
    history.append(NativeDiagnosticsFrames(seconds: 121, count: 1, slow: 1, longestMS: 121_000), cpu: nil, footprint: nil, thermal: .nominal, lowPower: true, battery: nil)
    XCTAssertEqual(history.points.count, 1)
    XCTAssertNil(history.points.last?.cpuPercent)
  }
}
