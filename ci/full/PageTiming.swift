import XCTest

final class PageTiming: XCTestCase {
  func testPageTiming() {
    continueAfterFailure = false
    let app: XCUIApplication = XCUIApplication()
    app.launchEnvironment["MAGPIE_UI_TEST"] = "1"
    let now: () -> Double = { ProcessInfo.processInfo.systemUptime }
    let start: Double = now()
    app.launch()
    let reload: XCUIElement = app.buttons["magpie.web.refresh"].firstMatch
    let heading: XCUIElement = app.staticTexts["magpie.web.pageTitle"].firstMatch
    XCTAssertTrue(reload.wait(for: \.isEnabled, toEqual: true, timeout: 90))
    XCTAssertTrue(heading.wait(for: \.label, toEqual: "供应商", timeout: 20))
    let tabs: XCUIElement = app.tabBars.firstMatch
    let menu: XCUIElement = app.buttons["magpie.web.instanceMenu"].firstMatch
    let document: XCTNSPredicateExpectation = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value BEGINSWITH %@ AND value CONTAINS %@", "供应商，", "，已加载，文档:"), object: menu)
    XCTAssertEqual(XCTWaiter.wait(for: [document], timeout: 30), .completed)
    XCTAssertTrue(tabs.buttons["Magpie"].wait(for: \.isSelected, toEqual: true, timeout: 20))
    let modern: Bool = tabs.buttons["插件"].exists
    XCTAssertTrue(modern)
    let ready: Double = now() - start
    let plugins: XCUIElement = tabs.buttons["插件"].firstMatch
    let home: XCUIElement = tabs.buttons["Magpie"].firstMatch
    var open: [Double] = []
    var close: [Double] = []
    for round in 1...4 {
      let begin: Double = now()
      if modern {
        XCTAssertTrue(plugins.wait(for: \.isHittable, toEqual: true, timeout: 20))
        plugins.tap()
        XCTAssertTrue(plugins.wait(for: \.isSelected, toEqual: true, timeout: 15), "第 \(round) 次切换未选中插件")
      } else {
        menu.tap()
        let item: XCUIElement = app.buttons["插件管理与运行"].firstMatch
        if !item.waitForExistence(timeout: 4), menu.isHittable { menu.tap() }
        item.tap()
      }
      let pluginWeb: XCUIElement = app.webViews.containing(.switch, identifier: "发现").firstMatch
      let discover: XCUIElement = pluginWeb.switches["发现"].firstMatch
      XCTAssertTrue(discover.wait(for: \.isHittable, toEqual: true, timeout: 40), "第 \(round) 次打开插件时发现按钮不可操作")
      let loaded: Double = now()
      open.append(loaded - begin)
      if modern { home.tap() }
      else { app.buttons["magpie.plugins.dismiss"].firstMatch.tap() }
      if modern {
        XCTAssertTrue(tabs.buttons["Magpie"].wait(for: \.isSelected, toEqual: true, timeout: 60))
      } else {
        XCTAssertTrue(app.buttons["magpie.plugins.dismiss"].firstMatch.waitForNonExistence(timeout: 60))
      }
      XCTAssertTrue(heading.wait(for: \.label, toEqual: "供应商", timeout: 20))
      XCTAssertTrue(reload.wait(for: \.isEnabled, toEqual: true, timeout: 60))
      let onScreen: NSPredicate = NSPredicate { _, _ in
        guard reload.exists, heading.exists else { return false }
        let frame: CGRect = reload.frame
        return !frame.isEmpty && app.frame.contains(frame) && app.frame.intersects(heading.frame)
      }
      let visible: XCTNSPredicateExpectation = XCTNSPredicateExpectation(predicate: onScreen, object: reload)
      XCTAssertEqual(XCTWaiter.wait(for: [visible], timeout: 60), .completed)
      XCTAssertTrue(reload.wait(for: \.isHittable, toEqual: true, timeout: 60))
      close.append(now() - loaded)
    }
    print("MAGPIE_TIMING {\"independent\":\(modern),\"launch\":\(ready),\"open\":\(open),\"return\":\(close)}")
    app.terminate()
  }
}
