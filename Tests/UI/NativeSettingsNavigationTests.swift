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

  func testFilePickerRemainsIsolatedAndMissingQueryShowsEmptyState() {
    let app: XCUIApplication = openSettings()
    let files: XCUIElement = app.descendants(matching: .any)["magpie.settings.files"].firstMatch
    XCTAssertTrue(files.wait(for: \.isHittable, toEqual: true, timeout: 8))
    files.tap()
    let bar: XCUIElement = app.navigationBars["文件分享"].firstMatch
    XCTAssertTrue(bar.waitForExistence(timeout: 8))
    let picker: XCUIElement = app.buttons["magpie.settings.files.choose"].firstMatch
    XCTAssertTrue(picker.waitForExistence(timeout: 8))
    XCTAssertFalse(picker.isEnabled)
    bar.buttons.firstMatch.tap()
    let search: XCUIElement = app.searchFields.firstMatch
    XCTAssertTrue(search.wait(for: \.isHittable, toEqual: true, timeout: 8))
    search.tap()
    search.typeText("zzzzzz")
    XCTAssertTrue(app.descendants(matching: .any)["magpie.settings.empty"].firstMatch.waitForExistence(timeout: 5))
    XCTAssertFalse(files.exists)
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
