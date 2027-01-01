import Combine
import UIKit

enum NativeAppIcon: String, CaseIterable {
  case primary
  case classic

  static let fruitName: String = "AppIconFruit"

  static func resolve(_ name: String?) -> Self? {
    if name == fruitName || name == "AppIcon" { return .primary }
    return allCases.first { $0.alternateName == name }
  }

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
    preferences: ProcessInfo.processInfo.environment["MAGPIE_UI_TEST"] == nil ? .standard : nil,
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
  private static let pendingKey: String = "magpie.interface.unconfirmedIcon"
  private let preferences: UserDefaults?
  private var reportedName: String?
  private var requestedName: String?
  private var failedTarget: NativeAppIcon?
  @Published private(set) var unverified: NativeAppIcon?

  var selection: NativeAppIcon? { unverified == nil ? current : nil }

  private var matchesRequest: Bool {
    reportedName == requestedName || (requestedName == nil && reportedName == "AppIcon")
  }

  init(
    isUITest: Bool,
    preferences: UserDefaults? = nil,
    read: @escaping @MainActor () -> Status,
    isActive: @escaping @MainActor () -> Bool = { true },
    wait: @escaping @MainActor (Duration) async throws -> Void = { (delay: Duration) in
      try await Task.sleep(for: delay)
    },
    write: @escaping @MainActor (String?) async throws -> Void
  ) {
    self.isUITest = isUITest
    self.preferences = preferences
    self.read = read
    self.isActive = isActive
    self.wait = wait
    self.write = write
    if let saved: String = preferences?.string(forKey: Self.pendingKey),
       ["", NativeAppIcon.fruitName, "AppIconClassic"].contains(saved) {
      requestedName = saved.isEmpty ? nil : saved
      failedTarget = NativeAppIcon.resolve(requestedName)
      unverified = failedTarget
      phase = .failed
    }
    refresh()
  }

  var canChange: Bool {
    if case .changing = phase { return false }
    return supported && !isUITest
  }

  func refresh() {
    let status: Status = read()
    reportedName = status.name
    let icon: NativeAppIcon? = NativeAppIcon.resolve(status.name)
    if supported != status.supported { supported = status.supported }
    if current != icon { current = icon }
    if let failedTarget, icon == failedTarget && matchesRequest {
      unverified = nil
      preferences?.removeObject(forKey: Self.pendingKey)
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

  func selectFromSettings(_ icon: NativeAppIcon) async {
    await select(icon, reapply: true)
  }

  func select(_ icon: NativeAppIcon, reapply: Bool = false) async {
    guard !Task.isCancelled, isActive() else { return }
    refresh()
    guard canChange, current != icon || (reapply && icon == .primary) || unverified != nil else { return }
    requestedName = icon == .primary && current == .primary && reportedName != NativeAppIcon.fruitName ? NativeAppIcon.fruitName : icon.alternateName
    failedTarget = nil
    writeFailed = false
    phase = .changing(icon)
    do {
      try await write(requestedName)
      preferences?.set(requestedName ?? "", forKey: Self.pendingKey)
    } catch {
      writeFailed = true
    }
    await confirm(icon)
  }

  private func confirm(_ icon: NativeAppIcon) async {
    let delays: [Duration] = [.milliseconds(100), .milliseconds(200), .milliseconds(400), .milliseconds(800), .seconds(1)]
    refresh()
    for delay: Duration in delays {
      guard !matchesRequest, isActive(), !Task.isCancelled else { break }
      do {
        try await wait(delay)
      } catch {
        refresh()
        break
      }
      refresh()
    }
    if matchesRequest {
      unverified = nil
      preferences?.removeObject(forKey: Self.pendingKey)
      writeFailed = false
      phase = .idle
    } else if !isActive() {
      awaitingActivation = true
    } else {
      if !writeFailed { unverified = icon }
      failedTarget = icon
      phase = .failed
    }
  }
}
