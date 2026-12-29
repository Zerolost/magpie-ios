import XCTest

final class NativeSettingsNavigationTests: XCTestCase {
  private func openSettings() -> XCUIApplication {
    continueAfterFailure = false
    let app: XCUIApplication = XCUIApplication()
    app.launchEnvironment["MAGPIE_UI_TEST"] = "1"
    app.launch()
    let tab: XCUIElement = app.tabBars.buttons["设置"].firstMatch
    XCTAssertTrue(tab.wait(for: \.isHittable, toEqual: true, timeout: 30))
    tab.tap()
    XCTAssertTrue(app.navigationBars["设置"].waitForExistence(timeout: 10))
    return app
  }

  func testSearchFiltersNestedSettingsAndOpensGateway() {
    let app: XCUIApplication = openSettings()
    let search: XCUIElement = app.searchFields.firstMatch
    XCTAssertTrue(search.wait(for: \.isHittable, toEqual: true, timeout: 10))
    search.tap()
    search.typeText("api")
    let items: XCUIElementQuery = app.descendants(matching: .any)
    XCTAssertTrue(items["magpie.settings.service"].firstMatch.waitForNonExistence(timeout: 5))
    let gateway: XCUIElement = items["magpie.settings.gateway"].firstMatch
    XCTAssertTrue(gateway.wait(for: \.isHittable, toEqual: true, timeout: 5))
    gateway.tap()
    let bar: XCUIElement = app.navigationBars["本机代理与局域网"].firstMatch
    XCTAssertTrue(bar.waitForExistence(timeout: 8))
    XCTAssertTrue(app.buttons["magpie.settings.localGateway.reveal"].firstMatch.waitForExistence(timeout: 5))
    XCTAssertFalse(app.staticTexts["magpie.settings.localGateway.apiKey"].exists)
    bar.buttons.firstMatch.tap()
    XCTAssertTrue(app.navigationBars["设置"].waitForExistence(timeout: 8))
  }

  func testTailscaleSearchOpensPanelWithNetworkDisabledInTestingMode() {
    let app: XCUIApplication = openSettings()
    let search: XCUIElement = app.searchFields.firstMatch
    XCTAssertTrue(search.wait(for: \.isHittable, toEqual: true, timeout: 8))
    search.tap()
    search.typeText("magicdns")
    let entry: XCUIElement = app.descendants(matching: .any)["magpie.settings.tailscale"].firstMatch
    XCTAssertTrue(entry.wait(for: \.isHittable, toEqual: true, timeout: 8))
    entry.tap()
    let bar: XCUIElement = app.navigationBars["Tailscale"].firstMatch
    XCTAssertTrue(bar.waitForExistence(timeout: 8))
    for key in ["enabled", "automatic"] {
      let toggle: XCUIElement = app.switches["magpie.tailscale." + key].firstMatch
      XCTAssertTrue(toggle.waitForExistence(timeout: 5))
      XCTAssertFalse(toggle.isEnabled)
      XCTAssertEqual(toggle.value as? String, "0")
    }
    XCTAssertFalse(app.buttons["magpie.tailscale.login"].exists)
    let friends: XCUIElement = app.buttons["magpie.tailscale.friendKeys"].firstMatch
    for _ in 0..<4 where !friends.exists { app.swipeUp() }
    XCTAssertTrue(friends.waitForExistence(timeout: 5))
    XCTAssertFalse(friends.isEnabled)
    XCTAssertFalse(app.staticTexts["magpie.settings.localGateway.apiKey"].exists)
    bar.buttons.firstMatch.tap()
    XCTAssertTrue(app.navigationBars["设置"].waitForExistence(timeout: 8))
  }

  func testFilePickerRemainsIsolatedAndMissingQueryShowsEmptyState() {
    let app: XCUIApplication = openSettings()
    let files: XCUIElement = app.descendants(matching: .any)["magpie.settings.files"].firstMatch
    let tabs: XCUIElement = app.tabBars.firstMatch
    XCTAssertTrue(files.waitForExistence(timeout: 10))
    if files.frame.maxY >= tabs.frame.minY {
      let start: XCUICoordinate = app.coordinate(withNormalizedOffset: CGVector(dx: 0.42, dy: 0.72))
      start.press(forDuration: 0.08, thenDragTo: start.withOffset(CGVector(dx: 0, dy: -190)), withVelocity: .slow, thenHoldForDuration: 0.35)
    }
    XCTAssertTrue(files.wait(for: \.isHittable, toEqual: true, timeout: 8))
    XCTAssertLessThan(files.frame.maxY, tabs.frame.minY)
    files.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
    let bar: XCUIElement = app.navigationBars["文件分享"].firstMatch
    XCTAssertTrue(bar.waitForExistence(timeout: 8))
    let title: XCUIElement = bar.staticTexts["文件分享"].firstMatch
    let back: XCUIElement = bar.buttons.firstMatch
    XCTAssertTrue(title.waitForExistence(timeout: 8))
    XCTAssertTrue(back.wait(for: \.isHittable, toEqual: true, timeout: 8))
    XCTAssertFalse(title.frame.intersects(back.frame))
    XCTAssertTrue(title.frame.contains(CGPoint(x: bar.frame.midX, y: title.frame.midY)))
    let picker: XCUIElement = app.buttons["magpie.settings.files.choose"].firstMatch
    XCTAssertTrue(picker.waitForExistence(timeout: 8))
    XCTAssertFalse(picker.isEnabled)
    back.tap()
    let search: XCUIElement = app.searchFields.firstMatch
    XCTAssertTrue(search.wait(for: \.isHittable, toEqual: true, timeout: 8))
    search.tap()
    search.typeText("zzzzzz")
    XCTAssertTrue(app.descendants(matching: .any)["magpie.settings.empty"].firstMatch.waitForExistence(timeout: 5))
    XCTAssertFalse(files.exists)
  }

  func testAppearanceSettingsKeepsControlsReachable() {
    let app: XCUIApplication = openSettings()
    let search: XCUIElement = app.searchFields.firstMatch
    XCTAssertTrue(search.wait(for: \.isHittable, toEqual: true, timeout: 8))
    search.tap()
    search.typeText("外观")
    let appearance: XCUIElement = app.buttons["magpie.settings.appearance"].firstMatch
    let visible: NSPredicate = NSPredicate { _, _ in
      guard search.value as? String == "外观", appearance.exists else { return false }
      let frame: CGRect = appearance.frame
      let keyboard: XCUIElement = app.keyboards.firstMatch
      let bottom: CGFloat = keyboard.exists ? keyboard.frame.minY : app.frame.maxY
      return frame.width > 44 && frame.height > 20 && frame.minY >= search.frame.maxY && frame.maxY <= bottom
    }
    let ready: XCTNSPredicateExpectation = XCTNSPredicateExpectation(predicate: visible, object: appearance)
    guard XCTWaiter.wait(for: [ready], timeout: 15) == .completed else { return XCTFail("外观搜索结果未完整显示") }
    XCTAssertTrue(appearance.wait(for: \.isHittable, toEqual: true, timeout: 8))
    appearance.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
    XCTAssertTrue(app.navigationBars["外观与动画"].waitForExistence(timeout: 8))
    XCTAssertTrue(app.descendants(matching: .any)["magpie.appearance.scheme"].firstMatch.waitForExistence(timeout: 5))
    XCTAssertTrue(app.descendants(matching: .any)["magpie.appearance.accentOptions"].firstMatch.waitForExistence(timeout: 5))
    let preview: XCUIElement = app.buttons["magpie.appearance.preview"].firstMatch
    for _ in 0..<5 where !preview.isHittable { app.swipeUp() }
    XCTAssertTrue(preview.wait(for: \.isHittable, toEqual: true, timeout: 5))
    if preview.isEnabled { preview.tap() }
    for icon: String in ["primary", "classic"] {
      let option: XCUIElement = app.buttons["magpie.appearance.icon." + icon].firstMatch
      for _ in 0..<3 where !option.exists { app.swipeUp() }
      XCTAssertTrue(option.waitForExistence(timeout: 5))
      XCTAssertFalse(option.isEnabled)
    }
    let connections: XCUIElement = app.tabBars.buttons["连接"].firstMatch
    for _ in 0..<3 where !connections.isHittable { app.swipeDown() }
    XCTAssertTrue(connections.wait(for: \.isHittable, toEqual: true, timeout: 8))
    connections.tap()
    XCTAssertTrue(app.navigationBars["连接"].waitForExistence(timeout: 8))
    app.tabBars.buttons["设置"].firstMatch.tap()
    XCTAssertTrue(app.navigationBars["外观与动画"].waitForExistence(timeout: 8))
  }

  func testUpdatesSettingsKeepsNetworkDisabledInTestingMode() {
    let app: XCUIApplication = openSettings()
    let search: XCUIElement = app.searchFields.firstMatch
    XCTAssertTrue(search.wait(for: \.isHittable, toEqual: true, timeout: 8))
    search.tap()
    search.typeText("自动检查更新")
    let updates: XCUIElement = app.descendants(matching: .any)["magpie.settings.updates"].firstMatch
    XCTAssertTrue(updates.wait(for: \.isHittable, toEqual: true, timeout: 8))
    updates.tap()
    let bar: XCUIElement = app.navigationBars["版本更新"].firstMatch
    XCTAssertTrue(bar.waitForExistence(timeout: 8))
    let automatic: XCUIElement = app.switches["magpie.updates.automatic"].firstMatch
    XCTAssertTrue(automatic.waitForExistence(timeout: 5))
    XCTAssertFalse(automatic.isEnabled)
    XCTAssertEqual(automatic.value as? String, "0")
    let check: XCUIElement = app.buttons["magpie.updates.check"].firstMatch
    XCTAssertTrue(check.waitForExistence(timeout: 5))
    XCTAssertFalse(check.isEnabled)
    XCTAssertFalse(app.buttons["magpie.updates.cancel"].exists)
    bar.buttons.firstMatch.tap()
    XCTAssertTrue(app.navigationBars["设置"].waitForExistence(timeout: 8))
  }

  func testStorageSettingsSeparatesCacheFromPluginData() {
    let app: XCUIApplication = openSettings()
    let search: XCUIElement = app.searchFields.firstMatch
    XCTAssertTrue(search.wait(for: \.isHittable, toEqual: true, timeout: 8))
    search.tap()
    search.typeText("插件数据")
    let storage: XCUIElement = app.descendants(matching: .any)["magpie.settings.storage"].firstMatch
    XCTAssertTrue(storage.wait(for: \.isHittable, toEqual: true, timeout: 8))
    storage.tap()
    XCTAssertTrue(app.navigationBars["缓存与插件数据"].waitForExistence(timeout: 8))
  }
}
