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
    write: { (name: String?) in try await UIApplication.shared.setAlternateIconName(name) }
  )

  @Published private(set) var current: NativeAppIcon?
  @Published private(set) var supported: Bool = false
  @Published private(set) var phase: Phase = .idle
  let isUITest: Bool
  private let read: @MainActor () -> Status
  private let write: @MainActor (String?) async throws -> Void

  init(
    isUITest: Bool,
    read: @escaping @MainActor () -> Status,
    write: @escaping @MainActor (String?) async throws -> Void
  ) {
    self.isUITest = isUITest
    self.read = read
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
    if current != icon {
      current = icon
      if phase == .failed { phase = .idle }
    }
  }

  func select(_ icon: NativeAppIcon) async {
    refresh()
    guard canChange, current != icon else { return }
    phase = .changing(icon)
    do {
      try await write(icon.alternateName)
      refresh()
      phase = current == icon ? .idle : .failed
    } catch {
      refresh()
      phase = .failed
    }
  }
}
