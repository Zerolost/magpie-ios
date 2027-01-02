import SwiftUI
import UIKit

struct NativeMotionPolicy: Equatable {
  let style: NativeMotionStyle
  let reduced: Bool

  @MainActor static var current: Self {
    Self(style: NativeInterfacePreferences.motionStyle, reduced: UIAccessibility.isReduceMotionEnabled)
  }

  var enabled: Bool { !reduced && style != .off }
  var animation: Animation? { style.animation(reducedMotion: reduced) }
  var pairingDuration: UInt64 { NativeToolbarMotion.pairingDuration(reduced: reduced, style: style) }
  var toolbarPairingDuration: UInt64 { style == .lively ? pairingDuration : 0 }

  var revealDuration: TimeInterval {
    guard enabled else { return 0 }
    switch style {
    case .balanced: return 0.24
    case .gentle: return 0.34
    case .lively: return 0.38
    case .off: return 0
    }
  }

  func apply(to transaction: inout Transaction) {
    if !enabled || transaction.disablesAnimations {
      transaction.animation = nil
      transaction.disablesAnimations = true
    } else if style != .balanced && !transaction.isContinuous && transaction.animation != nil {
      transaction.animation = animation
    }
  }

  func perform(in original: Transaction = Transaction(), _ change: () -> Void) {
    var transaction: Transaction = original
    if !transaction.isContinuous && transaction.animation == nil { transaction.animation = animation }
    apply(to: &transaction)
    withTransaction(transaction, change)
  }
}

private struct NativeMotionKey: EnvironmentKey {
  static let defaultValue = NativeMotionPolicy(style: .balanced, reduced: false)
}

extension EnvironmentValues {
  var nativeMotion: NativeMotionPolicy {
    get { self[NativeMotionKey.self] }
    set { self[NativeMotionKey.self] = newValue }
  }
}

private struct NativeMotionScope: ViewModifier {
  @AppStorage(NativeInterfacePreferences.motionKey) private var rawStyle = NativeMotionStyle.balanced.rawValue
  @Environment(\.accessibilityReduceMotion) private var reduced
  @Environment(\.scenePhase) private var scenePhase
  @Namespace private var namespace
  @StateObject private var registry: NativeToolbarMotionRegistry

  init(initialPage: NativeToolbarPage) {
    _registry = StateObject(wrappedValue: NativeToolbarMotionRegistry(initialPage: initialPage))
  }

  func body(content: Content) -> some View {
    let motion = NativeMotionPolicy(style: NativeInterfacePreferences.motionStyle(for: rawStyle), reduced: reduced)
    content
      .environment(\.nativeMotion, motion)
      .environmentObject(registry)
      .magpieToolbarMotionNamespace(namespace)
      .transaction { transaction in
        if !motion.enabled { motion.apply(to: &transaction) }
      }
      .magpieOnChange(of: motion) { _, _ in registry.motionChanged() }
      .magpieOnChange(of: scenePhase) { _, phase in
        if phase != .active { registry.settle() }
      }
      .onDisappear { registry.settle() }
  }
}

private struct NativeMotionChange<Value: Equatable>: ViewModifier {
  @Environment(\.nativeMotion) private var motion
  let value: Value

  func body(content: Content) -> some View {
    content
      .transaction { transaction in
        if !motion.enabled { motion.apply(to: &transaction) }
      }
      .animation(motion.animation, value: value)
  }
}

extension View {
  func magpieMotionScope(initialPage: NativeToolbarPage) -> some View {
    modifier(NativeMotionScope(initialPage: initialPage))
  }

  func magpieSheet<Sheet: View>(isPresented: Binding<Bool>, onDismiss: (() -> Void)? = nil,
                                 @ViewBuilder content: @escaping () -> Sheet) -> some View {
    sheet(isPresented: isPresented, onDismiss: onDismiss) {
      content().magpieMotionScope(initialPage: .sheet).modifier(NativeAccentScope())
    }
  }

  func magpieSheet<Item: Identifiable, Sheet: View>(item: Binding<Item?>, onDismiss: (() -> Void)? = nil,
                                                    @ViewBuilder content: @escaping (Item) -> Sheet) -> some View {
    sheet(item: item, onDismiss: onDismiss) { selected in
      content(selected).magpieMotionScope(initialPage: .sheet).modifier(NativeAccentScope())
    }
  }

  func magpieMotion<Value: Equatable>(value: Value) -> some View {
    modifier(NativeMotionChange(value: value))
  }
}
