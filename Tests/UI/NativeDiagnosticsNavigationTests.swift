import XCTest

final class NativeDiagnosticsNavigationTests: XCTestCase {
  func testOptionalOverlaySurvivesTabChangesAndStops() {
    continueAfterFailure = false
    let app: XCUIApplication = XCUIApplication()
    app.launchEnvironment["MAGPIE_UI_TEST"] = "1"
    app.launch()
    let reload: XCUIElement = app.buttons["magpie.web.refresh"].firstMatch
    XCTAssertTrue(reload.wait(for: \.isEnabled, toEqual: true, timeout: 90))
    let menu: XCUIElement = app.buttons["magpie.web.instanceMenu"].firstMatch
    let loaded: XCTNSPredicateExpectation = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value BEGINSWITH %@ AND value CONTAINS %@", "供应商，", "，已加载，文档:"), object: menu)
    XCTAssertEqual(XCTWaiter.wait(for: [loaded], timeout: 30), .completed)
    XCTAssertTrue(app.descendants(matching: .any)["magpie.web.preparing"].firstMatch.waitForNonExistence(timeout: 20))
    let settings: XCUIElement = app.tabBars.firstMatch.buttons["设置"].firstMatch
    XCTAssertTrue(settings.wait(for: \.isHittable, toEqual: true, timeout: 45))
    settings.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
    XCTAssertTrue(settings.wait(for: \.isSelected, toEqual: true, timeout: 15))
    XCTAssertTrue(app.navigationBars["设置"].waitForExistence(timeout: 15))
    let entry: XCUIElement = app.descendants(matching: .any)["magpie.settings.diagnostics"].firstMatch
    for _ in 0..<3 where !entry.wait(for: \.isHittable, toEqual: true, timeout: 2) { app.swipeUp() }
    XCTAssertTrue(entry.isHittable)
    entry.tap()
    XCTAssertTrue(app.navigationBars["诊断模式"].waitForExistence(timeout: 8))
    let panel: XCUIElement = app.descendants(matching: .any)["magpie.diagnostics.readout"].firstMatch
    func toggle(_ name: String) {
      let control: XCUIElement = app.switches["magpie.diagnostics." + name].firstMatch
      let bar: XCUIElement = app.navigationBars["诊断模式"].firstMatch
      let tabs: XCUIElement = app.tabBars.firstMatch
      func exposed() -> Bool {
        guard control.exists, control.isHittable else { return false }
        let frame: CGRect = control.frame
        return frame.minY >= bar.frame.maxY && frame.maxY <= tabs.frame.minY - 4
      }
      for _ in 0..<6 {
        if exposed() { break }
        let above: Bool = control.exists ? control.frame.midY < app.frame.midY : name == "enabled"
        let start: XCUICoordinate = app.coordinate(withNormalizedOffset: CGVector(dx: 0.44, dy: 0.54))
        let finish: XCUICoordinate = start.withOffset(CGVector(dx: 0, dy: above ? 160 : -160))
        start.press(forDuration: 0.08, thenDragTo: finish, withVelocity: .slow, thenHoldForDuration: 0.35)
      }
      XCTAssertTrue(exposed(), name)
      let expected: String = control.value as? String == "1" ? "0" : "1"
      control.coordinate(withNormalizedOffset: CGVector(dx: 0.88, dy: 0.5)).tap()
      let changed: XCTNSPredicateExpectation = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == %@", expected), object: control)
      XCTAssertEqual(XCTWaiter.wait(for: [changed], timeout: 8), .completed, name)
    }
    XCTAssertFalse(panel.exists)
    toggle("enabled")
    toggle("frames")
    toggle("curve")
    toggle("overlay")
    XCTAssertTrue(panel.waitForExistence(timeout: 10))
    let fps: NSPredicate = NSPredicate(format: "label CONTAINS 'FPS'")
    let ready: XCTNSPredicateExpectation = XCTNSPredicateExpectation(predicate: fps, object: panel)
    XCTAssertEqual(XCTWaiter.wait(for: [ready], timeout: 12), .completed)
    let shot: XCTAttachment = XCTAttachment(screenshot: app.screenshot())
    shot.name = "Magpie-Diagnostics-Overlay"
    shot.lifetime = .keepAlways
    add(shot)
    app.swipeDown()
    let pause: XCUIElement = app.buttons["magpie.diagnostics.pause"].firstMatch
    XCTAssertTrue(pause.wait(for: \.isHittable, toEqual: true, timeout: 6))
    pause.tap()
    XCTAssertTrue(pause.wait(for: \.label, toEqual: "继续采样", timeout: 6))
    pause.tap()
    app.tabBars.buttons["连接"].firstMatch.tap()
    XCTAssertTrue(app.navigationBars["连接"].waitForExistence(timeout: 8))
    XCTAssertTrue(panel.exists)
    settings.tap()
    XCTAssertTrue(app.navigationBars["诊断模式"].waitForExistence(timeout: 8))
    toggle("enabled")
    XCTAssertTrue(panel.waitForNonExistence(timeout: 6))
    XCTAssertFalse(pause.exists)
  }
}
