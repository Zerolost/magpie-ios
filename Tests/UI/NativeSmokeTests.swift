import XCTest

final class NativeSmokeTests: XCTestCase {
  override func setUpWithError() throws {
    continueAfterFailure = false
  }

  func testLocalCoreStartsAndRealWebUIResponds() {
    let app: XCUIApplication = XCUIApplication()
    app.launchEnvironment["MAGPIE_UI_TEST"] = "1"
    app.launch()
    let loaded: XCUIElement = app.staticTexts["Local Magpie interface loaded."]
    XCTAssertTrue(loaded.waitForExistence(timeout: 90), "Real local web interface must finish loading")
    let web: XCUIElement = app.webViews.firstMatch
    XCTAssertTrue(web.waitForExistence(timeout: 20))
    let screenshot: XCTAttachment = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Magpie local core and upstream Web UI"
    screenshot.lifetime = .keepAlways
    add(screenshot)
    app.tabBars.buttons["Connections"].tap()
    XCTAssertTrue(app.navigationBars["Connections"].waitForExistence(timeout: 10))
    app.tabBars.buttons["Settings"].tap()
    XCTAssertTrue(app.navigationBars["Settings"].waitForExistence(timeout: 10))
    let status: XCUIElement = app.descendants(matching: .any)["magpie.status"]
    XCTAssertTrue(status.waitForExistence(timeout: 10))
    XCTAssertEqual(status.value as? String, "Local service running")
  }
}
