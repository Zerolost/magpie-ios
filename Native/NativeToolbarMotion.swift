import Combine
import SwiftUI

enum NativeToolbarPage: String, Hashable {
  case home
  case plugins
  case connections
  case settings

  static func tab(_ value: Int) -> Self {
    switch value {
    case 1: return .connections
    case 2: return .settings
    case 3: return .plugins
    default: return .home
    }
  }
}

enum NativeToolbarPair: String, CaseIterable, Hashable {
  case principalTitle = "principal.title"
  case principalPluginMode = "principal.pluginMode"
  case leadingInstance = "leading.instance"
  case leadingPluginHelp = "leading.pluginHelp"
  case trailingReload = "trailing.reload"
  case trailingPluginImport = "trailing.pluginImport"
  case trailingConnectionAdd = "trailing.connectionAdd"
}

enum NativeToolbarMotion {
  static let pairingDurationNanoseconds: UInt64 = 280_000_000

  static func animation(reduced: Bool, style: NativeMotionStyle = .balanced) -> Animation? {
    style.animation(reducedMotion: reduced)
  }

  static func pairingDuration(reduced: Bool, style: NativeMotionStyle) -> UInt64 {
    guard !reduced else { return 0 }
    switch style {
    case .balanced: return pairingDurationNanoseconds
    case .gentle: return 380_000_000
    case .lively: return 600_000_000
    case .off: return 0
    }
  }
}

@MainActor
final class NativeToolbarMotionRegistry: ObservableObject {
  struct Transition: Equatable {
    let id: UUID
    let from: NativeToolbarPage
    let to: NativeToolbarPage
  }

  struct Registration: Equatable {
    let token: UUID
    let pair: NativeToolbarPair
    let page: NativeToolbarPage
    let order: UInt64
  }

  @Published private(set) var activePage: NativeToolbarPage = .home
  @Published private(set) var transition: Transition?
  @Published private(set) var registrations: [UUID: Registration] = [:]
  private var clearTask: Task<Void, Never>?
  private var registrationOrder: UInt64 = 0

  deinit {
    clearTask?.cancel()
  }

  func activate(_ page: NativeToolbarPage, durationNanoseconds: UInt64 = NativeToolbarMotion.pairingDurationNanoseconds) {
    guard page != activePage else { return }
    let previousPage: NativeToolbarPage = activePage
    settle()
    activePage = page
    guard durationNanoseconds > 0 else { return }
    let next: Transition = Transition(id: UUID(), from: previousPage, to: page)
    transition = next
    let transitionID: UUID = next.id
    clearTask = Task { @MainActor [weak self] in
      try? await Task.sleep(nanoseconds: durationNanoseconds)
      guard !Task.isCancelled else { return }
      self?.finish(transitionID)
    }
  }

  func settle() {
    clearTask?.cancel()
    clearTask = nil
    if transition != nil { transition = nil }
  }

  @discardableResult
  func register(pair: NativeToolbarPair, page: NativeToolbarPage, token: UUID = UUID()) -> UUID {
    if let existing: Registration = registrations[token], existing.pair == pair, existing.page == page {
      return token
    }
    registrationOrder += 1
    registrations[token] = Registration(token: token, pair: pair, page: page, order: registrationOrder)
    return token
  }

  func unregister(_ token: UUID) {
    registrations.removeValue(forKey: token)
  }

  func isSource(_ page: NativeToolbarPage) -> Bool {
    transition?.from == page || (transition == nil && activePage == page)
  }

  func isSource(_ token: UUID) -> Bool {
    guard let registration: Registration = registrations[token], participates(registration.page) else { return false }
    let sourcePage: NativeToolbarPage
    if let transition, hasRegistration(pair: registration.pair, page: transition.from) {
      sourcePage = transition.from
    } else {
      sourcePage = activePage
    }
    guard registration.page == sourcePage else { return false }
    return isPrimary(token)
  }

  func participates(_ page: NativeToolbarPage) -> Bool {
    activePage == page || transition?.from == page
  }

  func isPaired(_ pair: NativeToolbarPair, page: NativeToolbarPage) -> Bool {
    guard participates(page), hasRegistration(pair: pair, page: page) else { return false }
    guard let transition else { return true }
    let otherPage: NativeToolbarPage = transition.from == page ? transition.to : transition.from
    return hasRegistration(pair: pair, page: otherPage)
  }

  func isPaired(_ pair: NativeToolbarPair, token: UUID) -> Bool {
    guard let registration: Registration = registrations[token],
          registration.pair == pair,
          participates(registration.page),
          isPrimary(token) else { return false }
    guard let transition else { return true }
    let otherPage: NativeToolbarPage = transition.from == registration.page ? transition.to : transition.from
    return hasRegistration(pair: pair, page: otherPage)
  }

  private func isPrimary(_ token: UUID) -> Bool {
    guard let registration: Registration = registrations[token] else { return false }
    return !registrations.values.contains {
      $0.pair == registration.pair && $0.page == registration.page && $0.order < registration.order
    }
  }

  func hasRegistration(pair: NativeToolbarPair, page: NativeToolbarPage) -> Bool {
    registrations.values.contains { $0.pair == pair && $0.page == page }
  }

  private func finish(_ transitionID: UUID) {
    guard transition?.id == transitionID else { return }
    transition = nil
    clearTask = nil
  }
}

private struct NativeToolbarMotionNamespaceKey: EnvironmentKey {
  static let defaultValue: Namespace.ID? = nil
}

extension EnvironmentValues {
  var nativeToolbarMotionNamespace: Namespace.ID? {
    get { self[NativeToolbarMotionNamespaceKey.self] }
    set { self[NativeToolbarMotionNamespaceKey.self] = newValue }
  }
}

private struct NativeToolbarEntrance: ViewModifier {
  @Environment(\.accessibilityReduceMotion) private var reduced: Bool
  @AppStorage(NativeInterfacePreferences.motionKey) private var motion: NativeMotionStyle = .balanced
  @State private var appeared: Bool = false

  private var animationsDisabled: Bool {
    reduced || motion == .off
  }

  func body(content: Content) -> some View {
    let settled: Bool = appeared || animationsDisabled
    content
      .opacity(settled ? 1 : 0.52)
      .scaleEffect(settled ? 1 : 0.96)
      .offset(y: settled ? 0 : 5)
      .onAppear {
        withAnimation(NativeToolbarMotion.animation(reduced: reduced, style: motion)) { appeared = true }
      }
      .onDisappear {
        var transaction: Transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction) { appeared = false }
      }
  }
}

private struct NativeToolbarPairModifier: ViewModifier {
  @Environment(\.accessibilityReduceMotion) private var reduced: Bool
  @Environment(\.nativeToolbarMotionNamespace) private var namespace
  @EnvironmentObject private var registry: NativeToolbarMotionRegistry
  @AppStorage(NativeInterfacePreferences.motionKey) private var motion: NativeMotionStyle = .balanced
  let pair: NativeToolbarPair
  let page: NativeToolbarPage
  @State private var registration: UUID = UUID()

  private var animationsDisabled: Bool {
    reduced || motion == .off
  }

  func body(content: Content) -> some View {
    Group {
      if let namespace, !animationsDisabled, registry.isPaired(pair, token: registration) {
        content
          .matchedGeometryEffect(
            id: pair,
            in: namespace,
            properties: .frame,
            anchor: .center,
            isSource: registry.isSource(registration)
          )
          .animation(NativeToolbarMotion.animation(reduced: reduced, style: motion), value: registry.transition?.id)
      } else {
        content
      }
    }
    .onAppear {
      registry.register(pair: pair, page: page, token: registration)
    }
    .onDisappear {
      registry.unregister(registration)
    }
  }
}

extension View {
  func magpieToolbarMotionNamespace(_ namespace: Namespace.ID) -> some View {
    environment(\.nativeToolbarMotionNamespace, namespace)
  }

  func magpieToolbarEntrance() -> some View {
    modifier(NativeToolbarEntrance())
  }

  func magpieToolbarEntrance(pair: NativeToolbarPair, page: NativeToolbarPage) -> some View {
    modifier(NativeToolbarEntrance())
      .modifier(NativeToolbarPairModifier(pair: pair, page: page))
  }

  func magpieToolbarPair(pair: NativeToolbarPair, page: NativeToolbarPage) -> some View {
    modifier(NativeToolbarPairModifier(pair: pair, page: page))
  }
}

struct NativeToolbarTitle: View {
  let title: String
  @Environment(\.accessibilityReduceMotion) private var reduced: Bool
  @AppStorage(NativeInterfacePreferences.motionKey) private var motion: NativeMotionStyle = .balanced

  private var animationsDisabled: Bool {
    reduced || motion == .off
  }

  var body: some View {
    ZStack {
      Text(title)
        .font(.headline)
        .lineLimit(1)
        .minimumScaleFactor(0.8)
        .accessibilityIdentifier("magpie.web.pageTitle")
        .accessibilityAddTraits(.isHeader)
        .id(title)
        .transition(animationsDisabled ? .identity : .push(from: .bottom))
    }
    .clipped()
    .animation(NativeToolbarMotion.animation(reduced: reduced, style: motion), value: title)
  }
}
