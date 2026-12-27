import SwiftUI
import XCTest
@testable import Magpie

final class NativeInterfacePreferencesTests: XCTestCase {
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
