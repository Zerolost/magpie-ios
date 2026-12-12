import XCTest

final class NativeSmokeTests: XCTestCase {
  override func setUpWithError() throws {
    continueAfterFailure = false
  }

  func testLocalCoreStartsAndRealWebUIResponds() {
    let app: XCUIApplication = XCUIApplication()
    app.launchEnvironment["MAGPIE_UI_TEST"] = "1"
    app.launch()
    let web: XCUIElement = app.webViews.firstMatch
    XCTAssertTrue(web.waitForExistence(timeout: 20))
    let reload: XCUIElement = app.buttons["刷新"]
    XCTAssertTrue(reload.waitForExistence(timeout: 10))
    let pageReady: XCTNSPredicateExpectation = XCTNSPredicateExpectation(predicate: NSPredicate(format: "isEnabled == true"), object: reload)
    XCTAssertEqual(XCTWaiter.wait(for: [pageReady], timeout: 90), .completed)
    let screenshot: XCTAttachment = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Magpie 本地核心与原版 Web 界面"
    screenshot.lifetime = .keepAlways
    add(screenshot)
    app.tabBars.buttons["插件"].tap()
    XCTAssertTrue(app.navigationBars["插件"].waitForExistence(timeout: 10))
    XCTAssertTrue(web.waitForExistence(timeout: 10))
    let pluginInfo: XCUIElement = app.buttons["插件运行说明"]
    XCTAssertTrue(pluginInfo.waitForExistence(timeout: 10))
    pluginInfo.tap()
    XCTAssertTrue(app.alerts.staticTexts["本机模式运行 Go 内置插件。OpenCode、pi、npm 与 Git 插件需要 Bun 子进程，请在实例菜单切换到远程 Magpie 运行。"].waitForExistence(timeout: 10))
    app.alerts.buttons["知道了"].tap()
    app.tabBars.buttons["连接"].tap()
    XCTAssertTrue(app.navigationBars["连接"].waitForExistence(timeout: 10))
    app.tabBars.buttons["设置"].tap()
    XCTAssertTrue(app.navigationBars["设置"].waitForExistence(timeout: 10))
    let status: XCUIElement = app.descendants(matching: .any)["magpie.status"]
    XCTAssertTrue(status.waitForExistence(timeout: 10))
    XCTAssertEqual(status.value as? String, "本地服务运行中")
  }
}
