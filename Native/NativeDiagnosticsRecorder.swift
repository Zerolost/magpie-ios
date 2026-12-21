import Combine
import Darwin
import QuartzCore
import UIKit

@MainActor
final class NativeDiagnosticsRecorder: NSObject, ObservableObject {
  @Published private(set) var history: NativeDiagnosticsHistory = NativeDiagnosticsHistory(sampling: NativeDiagnosticsSampling())
  private weak var link: CADisplayLink?
  private var window: NativeDiagnosticsWindow = NativeDiagnosticsWindow(sampling: NativeDiagnosticsSampling())
  private var cpu: NativeDiagnosticsCPU?
  private weak var timer: Timer?
  private var lastTime: Double = 0
  private var ownsBatteryMonitor: Bool = false

  func update(running: Bool, sampling: NativeDiagnosticsSampling, reset: Bool = false) {
    let clear: Bool = reset || sampling != history.sampling
    if !running || clear {
      link?.invalidate()
      link = nil
      timer?.invalidate()
      timer = nil
      NotificationCenter.default.removeObserver(self, name: UIApplication.didReceiveMemoryWarningNotification, object: nil)
      if ownsBatteryMonitor {
        UIDevice.current.isBatteryMonitoringEnabled = false
        ownsBatteryMonitor = false
      }
      window = NativeDiagnosticsWindow(sampling: sampling)
      cpu = nil
      if clear { history = NativeDiagnosticsHistory(sampling: sampling) }
    }
    guard running, !sampling.isEmpty, link == nil, timer == nil else { return }
    if sampling.cpu { cpu = processTime() }
    if sampling.memory {
      NotificationCenter.default.addObserver(self, selector: #selector(memoryWarning(_:)), name: UIApplication.didReceiveMemoryWarningNotification, object: nil)
    }
    if sampling.battery && !UIDevice.current.isBatteryMonitoringEnabled {
      UIDevice.current.isBatteryMonitoringEnabled = true
      ownsBatteryMonitor = true
    }
    if sampling.frames {
      let display: CADisplayLink = CADisplayLink(target: self, selector: #selector(tick(_:)))
      if sampling.preferredFPS > 0 {
        let preferred: Float = Float(sampling.preferredFPS)
        display.preferredFrameRateRange = CAFrameRateRange(minimum: 10, maximum: preferred, preferred: preferred)
      }
      link = display
      display.add(to: .main, forMode: .common)
    } else {
      let interval: Double = sampling.intervalSeconds
      let pulse: Timer = Timer(timeInterval: interval, target: self, selector: #selector(poll(_:)), userInfo: nil, repeats: true)
      pulse.tolerance = interval * 0.1
      lastTime = CACurrentMediaTime()
      timer = pulse
      RunLoop.main.add(pulse, forMode: .common)
    }
  }

  @objc private func memoryWarning(_ notification: Notification) {
    if link != nil || timer != nil { history.memoryWarnings? += 1 }
  }

  @objc private func tick(_ display: CADisplayLink) {
    guard display === link, let frames = window.record(display.timestamp) else { return }
    sample(frames)
  }

  @objc private func poll(_ pulse: Timer) {
    guard pulse === timer else { return }
    let now: Double = CACurrentMediaTime()
    let seconds: Double = now - lastTime
    lastTime = now
    sample(nil, timerSeconds: seconds)
  }

  private func sample(_ frames: NativeDiagnosticsFrames?, timerSeconds: Double = 0) {
    let sampling: NativeDiagnosticsSampling = history.sampling
    let current: NativeDiagnosticsCPU? = sampling.cpu ? processTime() : nil
    let percent: Double? = current?.percent(since: cpu)
    cpu = current
    history.append(
      frames, timerSeconds: timerSeconds, cpu: percent, footprint: sampling.memory ? footprint() : nil,
      thermal: sampling.thermal ? thermal : nil, lowPower: sampling.lowPower ? ProcessInfo.processInfo.isLowPowerModeEnabled : nil,
      battery: sampling.battery ? batteryPercent : nil
    )
  }

  private var batteryPercent: Int? {
    let level: Float = UIDevice.current.batteryLevel
    guard level >= 0, level <= 1 else { return nil }
    return Int((level * 100).rounded())
  }

  private func processTime() -> NativeDiagnosticsCPU? {
    var time: timespec = timespec()
    guard clock_gettime(CLOCK_PROCESS_CPUTIME_ID, &time) == 0 else { return nil }
    let seconds: Double = Double(time.tv_sec) + Double(time.tv_nsec) / 1_000_000_000
    return NativeDiagnosticsCPU(wallSeconds: CACurrentMediaTime(), processSeconds: seconds)
  }

  private func footprint() -> Double? {
    var info: task_vm_info_data_t = task_vm_info_data_t()
    let capacity: Int = MemoryLayout<task_vm_info_data_t>.size / MemoryLayout<integer_t>.size
    var count: mach_msg_type_number_t = mach_msg_type_number_t(capacity)
    let result: kern_return_t = withUnsafeMutablePointer(to: &info) { pointer in
      pointer.withMemoryRebound(to: integer_t.self, capacity: capacity) { buffer in
        task_info(mach_task_self_, task_flavor_t(TASK_VM_INFO), buffer, &count)
      }
    }
    guard result == KERN_SUCCESS else { return nil }
    return Double(info.phys_footprint) / 1_048_576
  }

  private var thermal: NativeDiagnosticsThermal {
    switch ProcessInfo.processInfo.thermalState {
    case .nominal: return .nominal
    case .fair: return .fair
    case .serious: return .serious
    case .critical: return .critical
    @unknown default: return .unknown
    }
  }
}
