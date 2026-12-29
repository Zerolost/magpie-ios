import Combine
import UIKit

enum NativeAppIcon: String, CaseIterable {
  case primary
  case classic

  var alternateName: String? {
    switch self {
    case .primary: return nil
    case .classic: return "AppIconClassic"
    }
  }
}

@MainActor
final class NativeAppIconModel: ObservableObject {
  enum Phase: Equatable {
    case idle
    case changing(NativeAppIcon)
    case failed
  }

  typealias Status = (supported: Bool, name: String?)

  static let shared: NativeAppIconModel = NativeAppIconModel(
    isUITest: ProcessInfo.processInfo.environment["MAGPIE_UI_TEST"] != nil,
    read: { (UIApplication.shared.supportsAlternateIcons, UIApplication.shared.alternateIconName) },
    isActive: { UIApplication.shared.applicationState == .active },
    write: { (name: String?) in try await UIApplication.shared.setAlternateIconName(name) }
  )

  @Published private(set) var current: NativeAppIcon?
  @Published private(set) var supported: Bool = false
  @Published private(set) var phase: Phase = .idle
  private(set) var writeFailed: Bool = false
  let isUITest: Bool
  private let read: @MainActor () -> Status
  private let isActive: @MainActor () -> Bool
  private let wait: @MainActor (Duration) async throws -> Void
  private let write: @MainActor (String?) async throws -> Void
  private var awaitingActivation: Bool = false
  private var failedTarget: NativeAppIcon?

  init(
    isUITest: Bool,
    read: @escaping @MainActor () -> Status,
    isActive: @escaping @MainActor () -> Bool = { true },
    wait: @escaping @MainActor (Duration) async throws -> Void = { (delay: Duration) in
      try await Task.sleep(for: delay)
    },
    write: @escaping @MainActor (String?) async throws -> Void
  ) {
    self.isUITest = isUITest
    self.read = read
    self.isActive = isActive
    self.wait = wait
    self.write = write
    refresh()
  }

  var canChange: Bool {
    if case .changing = phase { return false }
    return supported && !isUITest
  }

  func refresh() {
    let status: Status = read()
    let icon: NativeAppIcon? = NativeAppIcon.allCases.first { $0.alternateName == status.name }
    if supported != status.supported { supported = status.supported }
    if current != icon { current = icon }
    if let failedTarget: NativeAppIcon = failedTarget, icon == failedTarget {
      self.failedTarget = nil
      writeFailed = false
      phase = .idle
    }
  }

  func refreshOnActivation() async {
    guard awaitingActivation, case .changing(let icon) = phase, isActive() else {
      refresh()
      return
    }
    awaitingActivation = false
    await confirm(icon)
  }

  func select(_ icon: NativeAppIcon) async {
    guard !Task.isCancelled, isActive() else { return }
    refresh()
    guard canChange, current != icon else { return }
    failedTarget = nil
    writeFailed = false
    phase = .changing(icon)
    do {
      try await write(icon.alternateName)
    } catch {
      writeFailed = true
    }
    await confirm(icon)
  }

  private func confirm(_ icon: NativeAppIcon) async {
    let delays: [Duration] = [.milliseconds(100), .milliseconds(200), .milliseconds(400), .milliseconds(800), .seconds(1)]
    refresh()
    for delay: Duration in delays {
      guard current != icon, isActive(), !Task.isCancelled else { break }
      do {
        try await wait(delay)
      } catch {
        refresh()
        break
      }
      refresh()
    }
    if current == icon {
      writeFailed = false
      phase = .idle
    } else if !isActive() {
      awaitingActivation = true
    } else {
      failedTarget = icon
      phase = .failed
    }
  }
}
