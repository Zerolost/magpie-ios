import SwiftUI
import UIKit
import XCTest
@testable import Magpie

private struct NativeAccentProbe: UIViewRepresentable {
  @Environment(\.magpieAccent) private var accent: Color
  let observe: (UIView, Color) -> Void

  func makeUIView(context: Context) -> UIView { UIView() }

  func updateUIView(_ view: UIView, context: Context) {
    observe(view, accent)
  }
}

final class NativeInterfacePreferencesTests: XCTestCase {
  @MainActor
  func testAccentRepaintsExistingHostAndItsWindow() async throws {
    let suite: String = "magpie.accent.test.\(UUID().uuidString)"
    let defaults: UserDefaults = try XCTUnwrap(UserDefaults(suiteName: suite))
    defer { defaults.removePersistentDomain(forName: suite) }
    let scene: UIWindowScene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
    let window: UIWindow = UIWindow(windowScene: scene)
    var sampled: Color?
    weak var probe: UIView?
    let content: NativeAccentProbe = NativeAccentProbe { view, color in
      sampled = color
      probe = view
    }
    window.rootViewController = UIHostingController(rootView: content
      .modifier(NativeAccentScope(updatesWindow: true))
      .environment(\.colorScheme, .light)
      .defaultAppStorage(defaults))
    window.isHidden = false
    defer { window.isHidden = true }
    var original: UIView?
    for choice: NativeAccentChoice in [.teal, .pink, .indigo] {
      defaults.set(choice.rawValue, forKey: NativeInterfacePreferences.accentKey)
      let expected: Color = choice.readable(dark: false)
      for _ in 0..<80 where sampled != expected || window.tintColor != UIColor(expected) {
        try await Task.sleep(nanoseconds: 25_000_000)
      }
      XCTAssertEqual(sampled, expected)
      XCTAssertEqual(window.tintColor, UIColor(expected))
      if original == nil { original = try XCTUnwrap(probe) }
      XCTAssertTrue(original === probe)
    }
  }

  func testBalancedPreservesSystemTransaction() {
    let motion: NativeMotionPolicy = .init(style: .balanced, reduced: false)
    XCTAssertEqual(motion.animation, .default)
    for style: NativeMotionStyle in NativeMotionStyle.allCases {
      let active: NativeMotionPolicy = .init(style: style, reduced: false)
      let reduced: NativeMotionPolicy = .init(style: style, reduced: true)
      XCTAssertEqual(active.toolbarPairingDuration > 0, style == .lively)
      XCTAssertEqual(reduced.toolbarPairingDuration, 0)
    }
    var system: Transaction = Transaction(animation: .linear)
    motion.apply(to: &system)
    XCTAssertEqual(system.animation, .linear)
  }

  func testStoredAppearanceAndAccentValuesRemainStable() {
    XCTAssertEqual(NativeInterfaceAppearance.allCases.map(\.rawValue), ["system", "light", "dark"])
    XCTAssertNil(NativeInterfaceAppearance.system.scheme)
    XCTAssertEqual(NativeInterfaceAppearance.light.scheme, .light)
    XCTAssertEqual(NativeInterfaceAppearance.dark.scheme, .dark)
    XCTAssertEqual(NativeAccentChoice.allCases.map(\.rawValue), ["indigo", "blue", "teal", "green", "orange", "pink"])
    XCTAssertEqual(NativeAccentChoice.allCases.map(\.color), [.indigo, .blue, .teal, .green, .orange, .pink])
    XCTAssertEqual(NativeMotionStyle.allCases.map(\.rawValue), ["balanced", "gentle", "lively", "off"])
    let keys: [String] = [
      NativeInterfacePreferences.appearanceKey,
      NativeInterfacePreferences.accentKey,
      NativeInterfacePreferences.motionKey
    ]
    XCTAssertEqual(keys, ["magpie.interface.appearance", "magpie.interface.accent", "magpie.interface.motion"])
    XCTAssertEqual(Set(keys).count, keys.count)
  }

  func testTypedMotionPreferenceReadsStringStorage() throws {
    let name: String = "magpie.interface.test.\(UUID().uuidString)"
    let defaults: UserDefaults = try XCTUnwrap(UserDefaults(suiteName: name))
    defer { defaults.removePersistentDomain(forName: name) }
    let missing: AppStorage<NativeMotionStyle> = AppStorage(
      wrappedValue: .balanced, NativeInterfacePreferences.motionKey, store: defaults
    )
    XCTAssertEqual(missing.wrappedValue, .balanced)
    for style: NativeMotionStyle in NativeMotionStyle.allCases {
      defaults.set(style.rawValue, forKey: NativeInterfacePreferences.motionKey)
      let preference: AppStorage<NativeMotionStyle> = AppStorage(
        wrappedValue: .balanced, NativeInterfacePreferences.motionKey, store: defaults
      )
      XCTAssertEqual(preference.wrappedValue, style)
    }
    defaults.set("unknown", forKey: NativeInterfacePreferences.motionKey)
    let fallback: AppStorage<NativeMotionStyle> = AppStorage(
      wrappedValue: .balanced, NativeInterfacePreferences.motionKey, store: defaults
    )
    XCTAssertEqual(fallback.wrappedValue, .balanced)
  }

  func testUnknownMotionRawValueUsesBalancedEverywhere() {
    let style: NativeMotionStyle = NativeInterfacePreferences.motionStyle(for: "unknown")
    XCTAssertEqual(style, .balanced)
    XCTAssertNotNil(style.animation(reducedMotion: false))
    XCTAssertNotNil(NativeToolbarMotion.animation(reduced: false, style: style))
    XCTAssertEqual(
      NativeToolbarMotion.pairingDuration(reduced: false, style: style),
      NativeToolbarMotion.pairingDurationNanoseconds
    )
    XCTAssertNil(style.animation(reducedMotion: true))
    XCTAssertEqual(NativeToolbarMotion.pairingDuration(reduced: true, style: style), 0)
  }

  func testAppearanceMapsSystemToUnspecifiedAndKeepsForcedStylesExplicit() {
    XCTAssertEqual(NativeInterfaceAppearance.system.interfaceStyle, .unspecified)
    XCTAssertEqual(NativeInterfaceAppearance.light.interfaceStyle, .light)
    XCTAssertEqual(NativeInterfaceAppearance.dark.interfaceStyle, .dark)
    XCTAssertNil(NativeInterfaceAppearance.system.scheme)
    XCTAssertEqual(NativeInterfaceAppearance.light.scheme, .light)
    XCTAssertEqual(NativeInterfaceAppearance.dark.scheme, .dark)
  }

  func testEveryMotionStyleRespectsReduceMotionAndOff() {
    for style: NativeMotionStyle in NativeMotionStyle.allCases {
      XCTAssertNil(style.animation(reducedMotion: true), style.rawValue)
      XCTAssertNil(NativeToolbarMotion.animation(reduced: true, style: style), style.rawValue)
      XCTAssertEqual(NativeToolbarMotion.pairingDuration(reduced: true, style: style), 0, style.rawValue)
      if style == .off {
        XCTAssertNil(style.animation(reducedMotion: false))
        XCTAssertNil(NativeToolbarMotion.animation(reduced: false, style: style))
        XCTAssertEqual(NativeToolbarMotion.pairingDuration(reduced: false, style: style), 0)
      } else {
        XCTAssertNotNil(style.animation(reducedMotion: false), style.rawValue)
        XCTAssertNotNil(NativeToolbarMotion.animation(reduced: false, style: style), style.rawValue)
        XCTAssertGreaterThan(NativeToolbarMotion.pairingDuration(reduced: false, style: style), 0, style.rawValue)
      }
    }
  }
}
