import Combine
import SwiftUI

enum NativeToolbarPage: Hashable {
  case home
  case plugins
  case connections
  case settings
  case detail(NativeSettingsPage)
  case runtimeLog
  case releaseNotes
  case sheet

  var isSettings: Bool {
    switch self {
    case .settings, .detail, .runtimeLog, .releaseNotes: return true
    case .home, .plugins, .connections, .sheet: return false
    }
  }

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
  case leadingCancel = "leading.cancel"
  case trailingConfirm = "trailing.confirm"
  case trailingExport = "trailing.export"
  case trailingClear = "trailing.clear"

  enum Slot: Hashable {
    case principal, leading, leadingHelp, trailing, trailingClear
  }

  var geometry: MatchedGeometryProperties {
    slot == .principal ? .position : .size
  }

  var slot: Slot {
    switch self {
    case .principalTitle, .principalPluginMode: return .principal
    case .leadingInstance, .leadingCancel: return .leading
    case .leadingPluginHelp: return .leadingHelp
    case .trailingReload, .trailingPluginImport, .trailingConnectionAdd, .trailingConfirm, .trailingExport: return .trailing
    case .trailingClear: return .trailingClear
    }
  }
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

  @Published private(set) var activePage: NativeToolbarPage
  @Published private(set) var transition: Transition?
  @Published private(set) var registrations: [UUID: Registration] = [:]
  @Published private(set) var entered: Set<NativeToolbarPair.Slot> = []
  private(set) var visitID = UUID()
  private var settingsPage: NativeToolbarPage = .settings
  private var visibleSettings: [(owner: UUID, page: NativeToolbarPage)] = []
  private var clearTask: Task<Void, Never>?
  private var registrationOrder: UInt64 = 0

  init(initialPage: NativeToolbarPage = .home) {
    activePage = initialPage
    if initialPage.isSettings { settingsPage = initialPage }
  }

  deinit {
    clearTask?.cancel()
  }

  func activateTab(_ tab: Int, durationNanoseconds: UInt64) {
    let root = NativeToolbarPage.tab(tab)
    activate(root == .settings ? settingsPage : root, durationNanoseconds: durationNanoseconds)
  }

  func appear(_ page: NativeToolbarPage, owner: UUID, durationNanoseconds: UInt64) {
    guard page.isSettings, activePage.isSettings else { return }
    guard visibleSettings.last?.owner != owner || visibleSettings.last?.page != page else { return }
    visibleSettings.removeAll { $0.owner == owner }
    visibleSettings.append((owner, page))
    activate(page, durationNanoseconds: durationNanoseconds)
  }

  func disappear(owner: UUID, durationNanoseconds: UInt64) {
    let wasTop = visibleSettings.last?.owner == owner
    visibleSettings.removeAll { $0.owner == owner }
    guard wasTop, activePage.isSettings, let top = visibleSettings.last else { return }
    activate(top.page, durationNanoseconds: durationNanoseconds)
  }

  func activate(_ page: NativeToolbarPage, durationNanoseconds: UInt64 = NativeToolbarMotion.pairingDurationNanoseconds) {
    guard page != activePage else {
      if durationNanoseconds == 0 { settle() }
      return
    }
    let previousPage: NativeToolbarPage = activePage
    settle()
    if page.isSettings { settingsPage = page }
    visitID = UUID()
    entered = []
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
    guard registrations[token] != nil else { return }
    registrations.removeValue(forKey: token)
  }

  @discardableResult
  func enter(_ token: UUID) -> Bool {
    guard let item = registrations[token], item.page == activePage, isPrimary(token),
          !entered.contains(item.pair.slot) else { return false }
    entered.insert(item.pair.slot)
    return true
  }

  func motionChanged() {
    settle()
    let slots = registrations.values.filter { $0.page == activePage }.map { $0.pair.slot }
    if !entered.isSuperset(of: slots) { entered.formUnion(slots) }
  }

  func isSource(_ page: NativeToolbarPage) -> Bool {
    transition?.from == page || (transition == nil && activePage == page)
  }

  func isSource(_ token: UUID) -> Bool {
    guard let registration: Registration = registrations[token], participates(registration.page) else { return false }
    let sourcePage: NativeToolbarPage
    if let transition, hasSlot(registration.pair.slot, page: transition.from) {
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
    registrations.values.contains {
      $0.page == page && isPaired(pair, token: $0.token)
    }
  }

  func isPaired(_ pair: NativeToolbarPair, token: UUID) -> Bool {
    guard let registration: Registration = registrations[token],
          registration.pair == pair,
          participates(registration.page),
          isPrimary(token) else { return false }
    guard let transition else { return true }
    if pair.slot == .principal && transition.from.isSettings && transition.to.isSettings { return false }
    let otherPage: NativeToolbarPage = transition.from == registration.page ? transition.to : transition.from
    return hasSlot(pair.slot, page: otherPage)
  }

  private func hasSlot(_ slot: NativeToolbarPair.Slot, page: NativeToolbarPage) -> Bool {
    registrations.values.contains { $0.pair.slot == slot && $0.page == page }
  }

  private func isPrimary(_ token: UUID) -> Bool {
    guard let registration: Registration = registrations[token] else { return false }
    return !registrations.values.contains {
      $0.pair.slot == registration.pair.slot && $0.page == registration.page && $0.order < registration.order
    }
  }

  func hasRegistration(pair: NativeToolbarPair, page: NativeToolbarPage) -> Bool {
    registrations.values.contains { $0.pair == pair && $0.page == page }
  }

  func finish(_ transitionID: UUID) {
    guard transition?.id == transitionID else { return }
    settle()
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

private struct NativeToolbarPairModifier: ViewModifier {
  private enum GeometryID: Hashable {
    case slot(NativeToolbarPair.Slot)
    case isolated(UUID)
  }

  private struct Item: Equatable {
    let page: NativeToolbarPage
    let pair: NativeToolbarPair
  }

  @Environment(\.nativeMotion) private var motion
  @Environment(\.nativeToolbarMotionNamespace) private var namespace
  @EnvironmentObject private var registry: NativeToolbarMotionRegistry
  @Namespace private var localNamespace
  @State private var registration = UUID()
  let pair: NativeToolbarPair
  let page: NativeToolbarPage

  func body(content: Content) -> some View {
    let paired = namespace != nil && motion.enabled && registry.isPaired(pair, token: registration)
    let geometry: GeometryID = paired ? .slot(pair.slot) : .isolated(registration)
    let pending = motion.enabled && registry.activePage == page && !registry.entered.contains(pair.slot)
    content
      .opacity(pending ? 0.52 : 1)
      .scaleEffect(pending ? 0.96 : 1)
      .offset(y: pending ? 5 : 0)
      .transaction { transaction in
        if pending { transaction.animation = nil }
      }
      .matchedGeometryEffect(
        id: geometry,
        in: namespace ?? localNamespace,
        properties: pair.geometry,
        anchor: .center,
        isSource: !paired || registry.isSource(registration)
      )
      .onAppear { register() }
      .magpieOnChange(of: Item(page: page, pair: pair)) { _, _ in
        if registry.registrations[registration] != nil { register() }
      }
      .magpieOnChange(of: registry.visitID) { _, _ in enter() }
      .onDisappear { registry.unregister(registration) }
  }

  private func register() {
    registry.register(pair: pair, page: page, token: registration)
    enter()
  }

  private func enter() {
    motion.perform { registry.enter(registration) }
  }
}

private struct NativePageToolbar: ViewModifier {
  @Environment(\.nativeMotion) private var motion
  @EnvironmentObject private var registry: NativeToolbarMotionRegistry
  @State private var owner = UUID()
  let title: String
  let page: NativeToolbarPage

  func body(content: Content) -> some View {
    content
      .toolbar {
        ToolbarItem(placement: .principal) {
          Text(title)
            .font(.headline)
            .lineLimit(1)
            .minimumScaleFactor(0.8)
            .accessibilityAddTraits(.isHeader)
            .magpieToolbarEntrance(pair: .principalTitle, page: page)
        }
      }
      .onAppear { appear() }
      .magpieOnChange(of: page) { _, _ in appear() }
      .onDisappear {
        registry.disappear(owner: owner, durationNanoseconds: motion.pairingDuration)
      }
  }

  private func appear() {
    motion.perform {
      registry.appear(page, owner: owner, durationNanoseconds: motion.pairingDuration)
    }
  }
}

extension View {
  func magpieToolbarMotionNamespace(_ namespace: Namespace.ID) -> some View {
    environment(\.nativeToolbarMotionNamespace, namespace)
  }

  func magpieToolbarEntrance(pair: NativeToolbarPair, page: NativeToolbarPage) -> some View {
    modifier(NativeToolbarPairModifier(pair: pair, page: page))
  }

  func magpieToolbarTitle(_ title: String, page: NativeToolbarPage) -> some View {
    modifier(NativePageToolbar(title: title, page: page))
  }
}

struct NativeToolbarTitle: View {
  let title: String
  @Environment(\.nativeMotion) private var motion

  var body: some View {
    ZStack {
      Text(title)
        .font(.headline)
        .lineLimit(1)
        .minimumScaleFactor(0.8)
        .accessibilityIdentifier("magpie.web.pageTitle")
        .accessibilityAddTraits(.isHeader)
        .id(title)
        .transition(motion.enabled ? .push(from: .bottom) : .identity)
    }
    .clipped()
    .magpieMotion(value: title)
  }
}
