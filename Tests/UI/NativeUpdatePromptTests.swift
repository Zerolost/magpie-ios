import XCTest

final class NativeUpdatePromptTests: XCTestCase {
  private func launchFixture(
    _ scenario: String,
    release: String = "stable",
    preserve: Bool = false,
    suite: UUID = UUID()
  ) -> XCUIApplication {
    continueAfterFailure = false
    let app: XCUIApplication = XCUIApplication()
    app.launchEnvironment["MAGPIE_UI_TEST"] = "1"
    app.launchArguments += [
      "--magpie-update-fixture", scenario,
      "--magpie-update-suite", suite.uuidString,
      "--magpie-update-release", release,
      "--magpie-update-preserve", preserve ? "1" : "0"
    ]
    app.launch()
    return app
  }

  private func waitForPrompt(_ app: XCUIApplication, tag: String = "v2.0.17") {
    XCTAssertTrue(app.navigationBars["发现新版本"].waitForExistence(timeout: 20))
    XCTAssertTrue(app.staticTexts[tag].waitForExistence(timeout: 8))
    let notes: XCUIElement = app.staticTexts["magpie.updates.notes"]
    XCTAssertTrue(notes.waitForExistence(timeout: 8))
    XCTAssertTrue(notes.label.contains("完整更新说明结尾。"))
  }

  private func openUpdateSettings(_ app: XCUIApplication) {
    let settings: XCUIElement = app.tabBars.buttons["设置"].firstMatch
    XCTAssertTrue(settings.wait(for: \.isHittable, toEqual: true, timeout: 15))
    settings.tap()
    let search: XCUIElement = app.searchFields.firstMatch
    XCTAssertTrue(search.wait(for: \.isHittable, toEqual: true, timeout: 8))
    search.tap()
    search.typeText("自动检查更新")
    if app.keyboards.firstMatch.exists {
      let submit: XCUIElement = app.keyboards.buttons.matching(NSPredicate(format: "label IN %@", ["搜索", "Search", "return", "换行", "完成"])).firstMatch
      if submit.exists { submit.tap() }
    }
    let entry: XCUIElement = app.descendants(matching: .any)["magpie.settings.updates"].firstMatch
    XCTAssertTrue(entry.waitForExistence(timeout: 8))
    for _ in 0..<5 {
      if entry.isHittable { break }
      app.swipeUp()
    }
    XCTAssertTrue(entry.wait(for: \.isHittable, toEqual: true, timeout: 8))
    entry.tap()
    XCTAssertTrue(app.navigationBars["版本更新"].waitForExistence(timeout: 8))
  }

  private func scrollToPromptButton(_ button: XCUIElement, in app: XCUIApplication) {
    for _ in 0..<5 {
      if button.exists && button.isHittable { return }
      app.swipeUp()
    }
  }

  func testRootAutomaticallyDiscoversOfflineReleaseAndReachesRealDetails() {
    let app: XCUIApplication = launchFixture("root")
    defer { app.terminate() }
    waitForPrompt(app)
    for identifier in ["magpie.updates.lcsign", "magpie.updates.ignoreOnce", "magpie.updates.ignoreFuture"] {
      let button: XCUIElement = app.buttons[identifier].firstMatch
      scrollToPromptButton(button, in: app)
      XCTAssertTrue(button.exists, identifier)
      XCTAssertTrue(button.isHittable, identifier)
    }
  }

  func testForegroundAutomaticallyDiscoversAfterAttemptAndSuccessCooldownsExpire() {
    let app: XCUIApplication = launchFixture("foreground")
    defer { app.terminate() }
    XCTAssertTrue(app.tabBars.buttons["设置"].wait(for: \.isHittable, toEqual: true, timeout: 30))
    XCTAssertFalse(app.navigationBars["发现新版本"].exists)
    XCUIDevice.shared.press(.home)
    app.activate()
    waitForPrompt(app)
  }

  func testActiveMagpieAlertBlocksPromptUntilTheExistingAlertIsDismissed() {
    let app: XCUIApplication = launchFixture("notice")
    defer { app.terminate() }
    let notice: XCUIElement = app.alerts["Magpie"]
    XCTAssertTrue(notice.waitForExistence(timeout: 15))
    XCTAssertTrue(notice.staticTexts["离线更新阻塞提示"].exists)
    XCTAssertFalse(app.navigationBars["发现新版本"].exists)
    let acknowledge: XCUIElement = notice.buttons["知道了"]
    XCTAssertTrue(acknowledge.isHittable)
    acknowledge.tap()
    XCTAssertTrue(notice.waitForNonExistence(timeout: 8))
    waitForPrompt(app)
  }

  func testClosingPromptDismissesWithoutDisablingAutomaticChecks() {
    let app: XCUIApplication = launchFixture("root")
    defer { app.terminate() }
    waitForPrompt(app)
    let close: XCUIElement = app.buttons["magpie.updates.dismiss"].firstMatch
    XCTAssertTrue(close.isHittable)
    close.tap()
    XCTAssertTrue(app.navigationBars["发现新版本"].waitForNonExistence(timeout: 10))
    openUpdateSettings(app)
    let automatic: XCUIElement = app.switches["magpie.updates.automatic"].firstMatch
    XCTAssertEqual(automatic.value as? String, "1")
  }

  func testIgnoringCurrentVersionAllowsTheNextAutomaticReleaseOnTheNextLaunch() {
    let suite: UUID = UUID()
    let app: XCUIApplication = launchFixture("root", suite: suite)
    waitForPrompt(app)
    let ignore: XCUIElement = app.buttons["magpie.updates.ignoreOnce"].firstMatch
    scrollToPromptButton(ignore, in: app)
    XCTAssertTrue(ignore.isHittable)
    ignore.tap()
    XCTAssertTrue(app.navigationBars["发现新版本"].waitForNonExistence(timeout: 10))
    app.terminate()

    let next: XCUIApplication = launchFixture("root", release: "newer", preserve: true, suite: suite)
    defer { next.terminate() }
    waitForPrompt(next, tag: "v2.0.18")
  }

  func testIgnoringFutureDisablesAutomaticButKeepsManualCheckAvailable() {
    let suite: UUID = UUID()
    let app: XCUIApplication = launchFixture("root", suite: suite)
    waitForPrompt(app)
    let ignore: XCUIElement = app.buttons["magpie.updates.ignoreFuture"].firstMatch
    scrollToPromptButton(ignore, in: app)
    XCTAssertTrue(ignore.isHittable)
    ignore.tap()
    XCTAssertTrue(app.navigationBars["发现新版本"].waitForNonExistence(timeout: 10))
    app.terminate()

    let next: XCUIApplication = launchFixture("root", preserve: true, suite: suite)
    defer { next.terminate() }
    XCTAssertTrue(next.tabBars.buttons["设置"].wait(for: \.isHittable, toEqual: true, timeout: 30))
    XCTAssertFalse(next.navigationBars["发现新版本"].exists)
    openUpdateSettings(next)
    let automatic: XCUIElement = next.switches["magpie.updates.automatic"].firstMatch
    XCTAssertEqual(automatic.value as? String, "0")
    let check: XCUIElement = next.buttons["magpie.updates.check"].firstMatch
    XCTAssertTrue(check.isEnabled)
    check.tap()
    waitForPrompt(next)
  }
}
