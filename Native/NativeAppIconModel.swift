import Combine
import UIKit

enum NativeAppIcon: String, CaseIterable {
  case primary
  case classic

  static let fruitName: String = "AppIconFruit"
  static let classicName: String = "AppIconClassic"

  static func declarations(in info: [String: Any], isPad: Bool) -> Set<String> {
    let key: String = isPad && info["CFBundleIcons~ipad"] != nil ? "CFBundleIcons~ipad" : "CFBundleIcons"
    guard let icons: [String: Any] = info[key] as? [String: Any],
          let alternates: [String: Any] = icons["CFBundleAlternateIcons"] as? [String: Any] else { return [] }
    return Set([classicName, fruitName].filter { (name: String) in
      guard let entry: [String: Any] = alternates[name] as? [String: Any] else { return false }
      let files: [String] = entry["CFBundleIconFiles"] as? [String] ?? []
      return entry["CFBundleIconName"] as? String == name || files.contains { !$0.isEmpty }
    })
  }

  static func resolve(_ name: String?) -> Self? {
    if name == fruitName || name == "AppIcon" { return .primary }
    return allCases.first { $0.alternateName == name }
  }

  var alternateName: String? {
    switch self {
    case .primary: return nil
    case .classic: return Self.classicName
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
    declarations: NativeAppIcon.declarations(in: Bundle.main.infoDictionary ?? [:], isPad: UIDevice.current.userInterfaceIdiom == .pad),
    read: { (UIApplication.shared.supportsAlternateIcons, UIApplication.shared.alternateIconName) },
    isActive: { UIApplication.shared.applicationState == .active },
    write: { (name: String?) in try await UIApplication.shared.setAlternateIconName(name) }
  )

  @Published private(set) var current: NativeAppIcon?
  @Published private(set) var supported: Bool = false
  @Published private(set) var phase: Phase = .idle
  @Published private(set) var writeError: NSError?
  var writeFailed: Bool { writeError != nil }
  let isUITest: Bool
  let declarations: Set<String>
  var hasClassic: Bool { declarations.contains(NativeAppIcon.classicName) }
  var hasFruit: Bool { declarations.contains(NativeAppIcon.fruitName) }
  private let read: @MainActor () -> Status
  private let isActive: @MainActor () -> Bool
  private let wait: @MainActor (Duration) async throws -> Void
  private let write: @MainActor (String?) async throws -> Void
  private var awaitingActivation: Bool = false
  private static let pendingKey: String = "magpie.interface.unconfirmedIcon"
  private let preferences: UserDefaults?
  private static let confirmedKey: String = "magpie.interface.confirmedIcon"
  @Published private(set) var reportedName: String?
  private(set) var requestedName: String?
  private var confirmed: NativeAppIcon?
  private var needsTransition: Bool = false
  @Published private(set) var unverified: NativeAppIcon?

  var selection: NativeAppIcon? { unverified == nil ? current : nil }

  private var matchesRequest: Bool {
    reportedName == requestedName || (requestedName == nil && reportedName == "AppIcon")
  }

  init(
    isUITest: Bool,
    preferences: UserDefaults? = nil,
    declarations: Set<String> = [NativeAppIcon.classicName, NativeAppIcon.fruitName],
    read: @escaping @MainActor () -> Status,
    isActive: @escaping @MainActor () -> Bool = { true },
    wait: @escaping @MainActor (Duration) async throws -> Void = { (delay: Duration) in
      try await Task.sleep(for: delay)
    },
    write: @escaping @MainActor (String?) async throws -> Void
  ) {
    self.isUITest = isUITest
    self.preferences = preferences
    self.declarations = declarations
    self.read = read
    self.isActive = isActive
    self.wait = wait
    self.write = write
    let pending: String? = preferences?.string(forKey: Self.pendingKey)
    if let saved: String = pending ?? preferences?.string(forKey: Self.confirmedKey) {
      needsTransition = saved.hasPrefix("?")
      let name: String = needsTransition ? String(saved.dropFirst()) : saved
      requestedName = name.isEmpty ? nil : name
      if let target: NativeAppIcon = NativeAppIcon.resolve(requestedName) {
        if pending == nil {
          confirmed = target
        } else {
          unverified = target
          phase = .failed
        }
      }
    }
    refresh()
  }

  var canChange: Bool {
    if case .changing = phase { return false }
    return supported && !isUITest
  }

  func refresh() {
    let status: Status = read()
    if reportedName != status.name { reportedName = status.name }
    let icon: NativeAppIcon? = NativeAppIcon.resolve(status.name)
    if supported != status.supported { supported = status.supported }
    if current != icon { current = icon }
    if !matchesRequest { needsTransition = false }
    if phase == .idle, confirmed == nil, let icon, let name: String = status.name, name != "AppIcon" {
      requestedName = name
      confirmed = icon
      preferences?.set(name, forKey: Self.confirmedKey)
    }
    if phase == .idle, let confirmed, !matchesRequest {
      unverified = confirmed
      phase = .failed
    } else if phase == .failed, let unverified, matchesRequest && !needsTransition {
      finish(unverified)
    }
  }

  private func finish(_ icon: NativeAppIcon) {
    confirmed = icon
    preferences?.set(requestedName ?? "", forKey: Self.confirmedKey)
    preferences?.removeObject(forKey: Self.pendingKey)
    unverified = nil
    writeError = nil
    phase = .idle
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

  func restoreDefault() async {
    await select(.primary, reapply: true, restore: true)
  }

  func select(_ icon: NativeAppIcon, reapply: Bool = false, restore: Bool = false) async {
    guard !Task.isCancelled, isActive() else { return }
    refresh()
    guard canChange, current != icon || (reapply && icon == .primary) || unverified != nil else { return }
    switch icon {
    case .classic:
      guard hasClassic else { return }
      requestedName = NativeAppIcon.classicName
    case .primary:
      let retry: Bool = unverified == .primary
      let defaultReported: Bool = current == .primary && reportedName != NativeAppIcon.fruitName
      let useFruit: Bool = retry ? requestedName == nil : defaultReported && confirmed != .classic
      requestedName = hasFruit && useFruit && !restore ? NativeAppIcon.fruitName : nil
    }
    needsTransition = matchesRequest
    writeError = nil
    phase = .changing(icon)
    do {
      try await write(requestedName)
      let marker: String = needsTransition ? "?" : ""
      preferences?.set(marker + (requestedName ?? ""), forKey: Self.pendingKey)
    } catch {
      writeError = error as NSError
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
    if matchesRequest && !needsTransition {
      finish(icon)
    } else if !isActive() {
      awaitingActivation = true
    } else {
      unverified = icon
      phase = .failed
    }
  }
}
