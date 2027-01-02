import UIKit
import XCTest
@testable import Magpie

final class NativeAppIconTests: XCTestCase {
  @MainActor
  func testInstalledIconAndPreviewResources() throws {
    let info: [String: Any] = try XCTUnwrap(Bundle.main.infoDictionary)
    let name: String = try XCTUnwrap(NativeAppIcon.classic.alternateName)
    let declarations: [String] = info["CFBundleIcons~ipad"] == nil ? ["CFBundleIcons"] : ["CFBundleIcons", "CFBundleIcons~ipad"]
    for key: String in declarations {
      let icons: [String: Any] = try XCTUnwrap(info[key] as? [String: Any], key)
      let primary: [String: Any] = try XCTUnwrap(icons["CFBundlePrimaryIcon"] as? [String: Any], key)
      XCTAssertEqual(primary["CFBundleIconName"] as? String, "AppIcon", key)
      let alternatives: [String: Any] = try XCTUnwrap(icons["CFBundleAlternateIcons"] as? [String: Any], key)
      XCTAssertNotNil(alternatives[name], key)
      XCTAssertNotNil(alternatives[NativeAppIcon.fruitName], key)
      let installed: Set<String> = NativeAppIcon.declarations(in: info, isPad: key == "CFBundleIcons~ipad")
      XCTAssertEqual(installed, [name, NativeAppIcon.fruitName], key)
    }
    for preview: String in ["MagpieIconPreview", "MagpieClassicPreview"] {
      for style: UIUserInterfaceStyle in [.light, .dark] {
        let traits: UITraitCollection = UITraitCollection(userInterfaceStyle: style)
        let image: UIImage = try XCTUnwrap(UIImage(named: preview, in: .main, compatibleWith: traits), preview)
        XCTAssertEqual(image.size, CGSize(width: 72, height: 72), preview)
      }
    }
  }

  @MainActor
  func testRoundTripUsesSystemNameAndIgnoresRepeatTaps() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    XCTAssertEqual(icons.current, .primary)
    await icons.select(.primary)
    XCTAssertTrue(system.calls.isEmpty)
    system.duringWrite = { [weak icons] in
      guard let icons else { return XCTFail("图标模型已释放") }
      XCTAssertEqual(icons.phase, .changing(.classic))
      XCTAssertFalse(icons.canChange)
      XCTAssertEqual(icons.current, .primary)
      await icons.select(.classic)
    }
    await icons.select(.classic)
    XCTAssertEqual(icons.current, .classic)
    XCTAssertEqual(icons.phase, .idle)
    await icons.select(.classic)
    await icons.select(.primary)
    XCTAssertEqual(system.calls, ["AppIconClassic", nil])
    XCTAssertEqual(icons.current, .primary)
  }

  @MainActor
  func testRefreshAndSelectionReadCurrentSupportAndIcon() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.name = "AppIconClassic"
    await icons.select(.classic)
    XCTAssertEqual(icons.current, .classic)
    system.supported = false
    await icons.select(.primary)
    XCTAssertFalse(icons.canChange)
    system.supported = true
    system.name = "Unknown"
    icons.refresh()
    XCTAssertNil(icons.current)
    XCTAssertTrue(icons.canChange)
    let isolated: NativeAppIconModel = system.model(isUITest: true)
    XCTAssertFalse(isolated.canChange)
    await isolated.select(.classic)
    XCTAssertTrue(system.calls.isEmpty)
  }

  @MainActor
  func testConfirmedIconWinsOverWriteErrorAndStaysConfirmedAfterRefresh() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.duringWrite = {
      system.name = "AppIconClassic"
      throw IconSystem.WriteError.rejected
    }
    await icons.select(.classic)
    XCTAssertEqual(icons.current, .classic)
    XCTAssertEqual(icons.phase, .idle)
    icons.refresh()
    XCTAssertEqual(icons.phase, .idle)
    XCTAssertEqual(system.calls, ["AppIconClassic"])
    XCTAssertEqual(system.waits, 0)
  }

  @MainActor
  func testDelayedConfirmationInBothDirectionsDoesNotRepeatWrite() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.appliesChange = false
    system.duringWait = {
      XCTAssertEqual(icons.phase, .changing(.classic))
      XCTAssertEqual(icons.current, .primary)
      XCTAssertFalse(icons.canChange)
      await icons.select(.classic)
      system.name = "AppIconClassic"
      await icons.refreshOnActivation()
      XCTAssertEqual(icons.phase, .changing(.classic))
      await icons.select(.primary)
    }
    await icons.select(.classic)
    XCTAssertEqual(icons.current, .classic)
    XCTAssertEqual(icons.phase, .idle)
    system.duringWrite = { throw IconSystem.WriteError.rejected }
    system.duringWait = { system.name = nil }
    await icons.select(.primary)
    XCTAssertEqual(icons.current, .primary)
    XCTAssertEqual(icons.phase, .idle)
    XCTAssertEqual(system.calls, ["AppIconClassic", nil])
  }

  @MainActor
  func testInactiveConfirmationResumesOnceAndKeepsSelectionLocked() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.appliesChange = false
    system.duringWrite = { system.active = false }
    await icons.select(.classic)
    XCTAssertEqual(icons.phase, .changing(.classic))
    XCTAssertFalse(icons.canChange)
    XCTAssertEqual(system.waits, 0)
    system.active = true
    await icons.select(.classic)
    system.duringWait = {
      await icons.refreshOnActivation()
      XCTAssertEqual(icons.phase, .changing(.classic))
      system.name = "AppIconClassic"
    }
    await icons.refreshOnActivation()
    XCTAssertEqual(icons.phase, .idle)
    XCTAssertEqual(icons.current, .classic)
    XCTAssertEqual(system.waits, 1)
    XCTAssertEqual(system.calls, ["AppIconClassic"])
  }

  @MainActor
  func testRejectedChangeSurvivesInterruptionUntilTargetIsObserved() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.duringWrite = { throw IconSystem.WriteError.rejected }
    system.duringWait = { system.active = false }
    await icons.select(.classic)
    XCTAssertEqual(icons.phase, .changing(.classic))
    system.active = true
    await icons.refreshOnActivation()
    XCTAssertEqual(icons.phase, .failed)
    XCTAssertTrue(icons.writeFailed)
    XCTAssertTrue(icons.canChange)
    XCTAssertEqual(icons.current, .primary)
    system.name = "Unknown"
    icons.refresh()
    XCTAssertEqual(icons.phase, .failed)
    system.name = "AppIconClassic"
    await icons.refreshOnActivation()
    XCTAssertEqual(icons.phase, .idle)
    XCTAssertEqual(icons.current, .classic)
    XCTAssertEqual(system.calls, ["AppIconClassic"])
  }

  @MainActor
  func testCancelledWaitRechecksSystemAndReleasesSelection() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.appliesChange = false
    system.duringWait = {
      system.name = "AppIconClassic"
      throw CancellationError()
    }
    await icons.select(.classic)
    XCTAssertEqual(icons.current, .classic)
    XCTAssertEqual(icons.phase, .idle)
    XCTAssertTrue(icons.canChange)
    XCTAssertEqual(system.waits, 1)
    XCTAssertEqual(system.calls, ["AppIconClassic"])
  }

  @MainActor
  func testFailedAndUnconfirmedRequestsAllowRetryWithoutFalseSelection() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.duringWrite = { throw CancellationError() }
    await icons.select(.classic)
    XCTAssertEqual(icons.current, .primary)
    XCTAssertEqual(icons.phase, .failed)
    XCTAssertTrue(icons.writeFailed)
    system.appliesChange = false
    await icons.select(.classic)
    XCTAssertEqual(icons.current, .primary)
    XCTAssertEqual(icons.phase, .failed)
    XCTAssertFalse(icons.writeFailed)
    system.appliesChange = true
    await icons.select(.classic)
    XCTAssertEqual(system.calls.count, 3)
    XCTAssertEqual(icons.current, .classic)
    XCTAssertEqual(icons.phase, .idle)
  }

  @MainActor
  func testReapplyFruitEvenWhenSystemStillReportsDefault() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.appliesChange = false
    await icons.select(.classic)
    XCTAssertEqual(icons.phase, .failed)
    XCTAssertNil(icons.selection)
    XCTAssertEqual(icons.unverified, .classic)
    system.appliesChange = true
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, ["AppIconClassic", "AppIconFruit"])
    XCTAssertNil(icons.unverified)
    XCTAssertEqual(icons.selection, .primary)
    await icons.selectFromSettings(.classic)
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, ["AppIconClassic", "AppIconFruit", "AppIconClassic", nil])
    XCTAssertEqual(icons.selection, .primary)
  }

  @MainActor
  func testReapplyChecksExactNameAndRespectsIsolation() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.appliesChange = false
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(icons.phase, .failed)
    XCTAssertNil(icons.selection)
    icons.refresh()
    XCTAssertNil(icons.selection)
    system.name = NativeAppIcon.fruitName
    await icons.refreshOnActivation()
    XCTAssertEqual(icons.selection, .primary)
    XCTAssertEqual(icons.phase, .idle)
    let isolated: NativeAppIconModel = system.model(isUITest: true)
    await isolated.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, ["AppIconFruit"])
  }

  @MainActor
  func testClassicReadbackRevertsAndExplicitResetDoesNotClaimSuccess() async throws {
    let suite: String = "magpie.icon.\(UUID().uuidString)"
    let defaults: UserDefaults = try XCTUnwrap(UserDefaults(suiteName: suite))
    defer { defaults.removePersistentDomain(forName: suite) }
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model(preferences: defaults)
    await icons.selectFromSettings(.classic)
    XCTAssertEqual(icons.selection, .classic)
    system.name = nil
    await icons.refreshOnActivation()
    XCTAssertNil(icons.selection)
    XCTAssertEqual(icons.unverified, .classic)
    let restored: NativeAppIconModel = system.model(preferences: defaults)
    XCTAssertNil(restored.selection)
    XCTAssertEqual(restored.unverified, .classic)
    await restored.restoreDefault()
    XCTAssertEqual(system.calls, ["AppIconClassic", nil])
    XCTAssertNil(restored.selection)
    XCTAssertEqual(restored.phase, .failed)
    await restored.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, ["AppIconClassic", nil, "AppIconFruit"])
    XCTAssertEqual(restored.selection, .primary)
    XCTAssertEqual(restored.phase, .idle)
  }

  @MainActor
  func testUpgradeObservesClassicBeforeReadbackReverts() async {
    let system: IconSystem = IconSystem()
    system.name = "AppIconClassic"
    let icons: NativeAppIconModel = system.model()
    XCTAssertEqual(icons.selection, .classic)
    system.name = nil
    await icons.refreshOnActivation()
    XCTAssertEqual(icons.unverified, .classic)
    XCTAssertNil(icons.selection)
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, [nil])
    XCTAssertNil(icons.selection)
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, [nil, "AppIconFruit"])
    XCTAssertEqual(icons.selection, .primary)
  }

  @MainActor
  func testSameNameResetCannotBeConfirmedByRestartOrForeground() async throws {
    let suite: String = "magpie.icon.\(UUID().uuidString)"
    let defaults: UserDefaults = try XCTUnwrap(UserDefaults(suiteName: suite))
    defer { defaults.removePersistentDomain(forName: suite) }
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model(preferences: defaults)
    await icons.restoreDefault()
    XCTAssertEqual(system.calls, [nil])
    XCTAssertNil(icons.selection)
    let restored: NativeAppIconModel = system.model(preferences: defaults)
    await restored.refreshOnActivation()
    XCTAssertEqual(restored.unverified, .primary)
    XCTAssertNil(restored.selection)
    await restored.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, [nil, "AppIconFruit"])
    XCTAssertEqual(restored.selection, .primary)
    system.name = nil
    restored.refresh()
    XCTAssertNil(restored.selection)
    XCTAssertEqual(restored.unverified, .primary)
    system.name = "AppIconFruit"
    restored.refresh()
    XCTAssertEqual(restored.selection, .primary)
  }

  @MainActor
  func testFruitRetryUsesOtherPublicRequestOnlyOnNewTap() async {
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model()
    system.appliesChange = false
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, ["AppIconFruit"])
    system.duringWrite = { throw NSError(domain: "IconTest", code: 77, userInfo: [NSLocalizedDescriptionKey: "切换受限"]) }
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, ["AppIconFruit", nil])
    await icons.refreshOnActivation()
    XCTAssertTrue(icons.writeFailed)
    XCTAssertEqual(icons.writeError?.domain, "IconTest")
    XCTAssertEqual(icons.writeError?.code, 77)
    XCTAssertEqual(icons.writeError?.localizedDescription, "切换受限")
    XCTAssertEqual(icons.phase, .failed)
    XCTAssertNil(icons.selection)
    system.appliesChange = true
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, ["AppIconFruit", nil, "AppIconFruit"])
    XCTAssertEqual(icons.selection, .primary)
    XCTAssertNil(icons.writeError)
  }

  @MainActor
  func testClassicToDefaultRetryUsesNamedFruitAfterStaleClassic() async {
    let system: IconSystem = IconSystem()
    system.name = "AppIconClassic"
    let icons: NativeAppIconModel = system.model()
    system.appliesChange = false
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, [nil])
    XCTAssertNil(icons.selection)
    system.appliesChange = true
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, [nil, "AppIconFruit"])
    XCTAssertEqual(icons.selection, .primary)
  }

  @MainActor
  func testResignedBundleWithPartialDeclarationsUsesDeviceKeys() async {
    let info: [String: Any] = [
      "CFBundleIcons": ["CFBundleAlternateIcons": ["AppIconFruit": ["CFBundleIconName": "AppIconFruit"]]],
      "CFBundleIcons~ipad": ["CFBundleAlternateIcons": ["AppIconClassic": ["CFBundleIconFiles": ["Legacy"]]]]
    ]
    let phone: Set<String> = NativeAppIcon.declarations(in: info, isPad: false)
    let pad: Set<String> = NativeAppIcon.declarations(in: info, isPad: true)
    XCTAssertEqual(phone, ["AppIconFruit"])
    XCTAssertEqual(pad, ["AppIconClassic"])
    let system: IconSystem = IconSystem()
    let icons: NativeAppIconModel = system.model(declarations: pad)
    await icons.selectFromSettings(.primary)
    XCTAssertEqual(system.calls, [nil])
    XCTAssertNil(icons.selection)
    let restricted: NativeAppIconModel = system.model(declarations: phone)
    await restricted.selectFromSettings(.classic)
    XCTAssertEqual(system.calls, [nil])
    system.supported = false
    await restricted.restoreDefault()
    XCTAssertEqual(system.calls, [nil])
    system.supported = true
    await system.model(isUITest: true).restoreDefault()
    XCTAssertEqual(system.calls, [nil])
  }

  func testIconSearchOnlyOpensAppearance() {
    for query: String in ["图标", "主屏幕图标", "App Icon", "切换图标", "衔果", "原版", "经典"] {
      let entries: [NativeSettingsEntry] = NativeSettingsGroup.matching(query).flatMap(\.entries)
      XCTAssertEqual(entries.map(\.action), [.push(.appearance)], query)
    }
  }
}

@MainActor
private final class IconSystem {
  enum WriteError: Error { case rejected }

  var name: String?
  var supported: Bool = true
  var active: Bool = true
  var appliesChange: Bool = true
  var calls: [String?] = []
  var waits: Int = 0
  var duringWrite: (@MainActor () async throws -> Void)?
  var duringWait: (@MainActor () async throws -> Void)?

  func model(
    isUITest: Bool = false,
    preferences: UserDefaults? = nil,
    declarations: Set<String> = ["AppIconClassic", "AppIconFruit"]
  ) -> NativeAppIconModel {
    NativeAppIconModel(
      isUITest: isUITest,
      preferences: preferences,
      declarations: declarations,
      read: { (self.supported, self.name) },
      isActive: { self.active },
      wait: { (_: Duration) in
        self.waits += 1
        let callback: (@MainActor () async throws -> Void)? = self.duringWait
        self.duringWait = nil
        try await callback?()
      }
    ) { (name: String?) in
      self.calls.append(name)
      let callback: (@MainActor () async throws -> Void)? = self.duringWrite
      self.duringWrite = nil
      try await callback?()
      if self.appliesChange { self.name = name }
    }
  }
}
