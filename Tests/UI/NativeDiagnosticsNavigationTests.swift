import XCTest

final class NativeDiagnosticsNavigationTests: XCTestCase {
  func testOptionalOverlaySurvivesTabChangesAndStops() {
    continueAfterFailure = false
    let app: XCUIApplication = XCUIApplication()
    app.launchEnvironment["MAGPIE_UI_TEST"] = "1"
    app.launch()
    let settings: XCUIElement = app.tabBars.buttons["设置"].firstMatch
    XCTAssertTrue(settings.wait(for: \.isHittable, toEqual: true, timeout: 45))
    settings.tap()
    let entryLabel: XCUIElement = app.staticTexts["诊断模式"].firstMatch
    let tabs: XCUIElement = app.tabBars.firstMatch
    for _ in 0..<4 where !entryLabel.exists || entryLabel.frame.maxY > tabs.frame.minY { app.swipeUp() }
    XCTAssertTrue(entryLabel.exists)
    XCTAssertLessThanOrEqual(entryLabel.frame.maxY, tabs.frame.minY)
    entryLabel.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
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
      control.coordinate(withNormalizedOffset: CGVector(dx: 0.82, dy: 0.25)).tap()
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
    let logEntry = app.descendants(matching: .any)["magpie.diagnostics.log.open"].firstMatch
    for _ in 0..<6 where !logEntry.wait(for: \.isHittable, toEqual: true, timeout: 1) { app.swipeUp() }
    XCTAssertTrue(logEntry.isHittable)
    logEntry.tap()
    XCTAssertTrue(app.navigationBars["运行日志"].waitForExistence(timeout: 6))
    let clear = app.buttons["magpie.diagnostics.log.clear"].firstMatch
    XCTAssertTrue(clear.waitForExistence(timeout: 5))
    XCTAssertTrue(app.descendants(matching: .any)["magpie.diagnostics.log.export.menu"].firstMatch.exists)
    clear.tap()
    let confirmClear = app.buttons["清空日志"].firstMatch
    XCTAssertTrue(confirmClear.waitForExistence(timeout: 4))
    confirmClear.tap()
    XCTAssertTrue(app.descendants(matching: .any)["magpie.diagnostics.log.empty"].firstMatch.waitForExistence(timeout: 5))
  }
}
