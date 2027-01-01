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
        guard frame.minY >= bar.frame.maxY, frame.maxY <= tabs.frame.minY - 4 else { return false }
        if name == "curve" && panel.exists && panel.frame.intersects(frame) { return false }
        return true
      }
      for _ in 0..<6 {
        if exposed() { break }
        let above: Bool = control.exists ? control.frame.midY < app.frame.midY : name == "enabled"
        let start: XCUICoordinate = app.coordinate(withNormalizedOffset: CGVector(dx: 0.44, dy: 0.54))
        let finish: XCUICoordinate = start.withOffset(CGVector(dx: 0, dy: above ? 160 : -160))
        start.press(forDuration: 0.08, thenDragTo: finish, withVelocity: .slow, thenHoldForDuration: 0.35)
      }
      XCTAssertTrue(exposed(), name)
      let initial: String? = control.value as? String
      XCTAssertTrue(initial == "0" || initial == "1", name)
      let expected: String = initial == "1" ? "0" : "1"
      XCTAssertTrue(control.isEnabled, name)
      let child: XCUIElement = control.descendants(matching: .switch).firstMatch
      if child.exists && child.isHittable && child.frame.width <= 82 {
        child.tap()
      } else {
        let bounds: CGRect = control.frame
        let inset: CGFloat = bounds.width <= 82 ? bounds.width / 2 : 40
        let point: CGVector = CGVector(dx: bounds.maxX - inset, dy: bounds.midY)
        app.coordinate(withNormalizedOffset: .zero).withOffset(point).tap()
      }
      let updated: XCUIElement = app.switches.matching(NSPredicate(format: "identifier == %@ AND value == %@", "magpie.diagnostics." + name, expected)).firstMatch
      XCTAssertTrue(updated.waitForExistence(timeout: 15), name)
      XCTAssertEqual(app.switches["magpie.diagnostics." + name].firstMatch.value as? String, expected, name)
    }
    let chart: XCUIElement = app.descendants(matching: .any)["magpie.diagnostics.chart"].firstMatch
    XCTAssertFalse(panel.exists)
    XCTAssertFalse(chart.exists)
    toggle("enabled")
    XCTAssertFalse(panel.exists)
    toggle("frames")
    toggle("curve")
    let bar: XCUIElement = app.navigationBars["诊断模式"].firstMatch
    func chartVisible() -> Bool {
      guard chart.exists else { return false }
      return chart.frame.minY >= bar.frame.maxY && chart.frame.maxY < tabs.frame.minY
    }
    for _ in 0..<6 where !chartVisible() {
      let start: XCUICoordinate = app.coordinate(withNormalizedOffset: CGVector(dx: 0.42, dy: 0.63))
      let finish: XCUICoordinate = start.withOffset(CGVector(dx: 0, dy: -160))
      start.press(forDuration: 0.08, thenDragTo: finish, withVelocity: .slow, thenHoldForDuration: 0.35)
    }
    XCTAssertTrue(chartVisible())
    XCTAssertTrue(chart.label.contains("帧率曲线"))
    XCTAssertTrue(chart.label.contains("30"))
    let measured: NSPredicate = NSPredicate(format: "value CONTAINS 'FPS' AND value CONTAINS '最低' AND value CONTAINS '最高'")
    let samples: XCTNSPredicateExpectation = XCTNSPredicateExpectation(predicate: measured, object: chart)
    XCTAssertEqual(XCTWaiter.wait(for: [samples], timeout: 12), .completed)
    XCTAssertFalse(panel.exists)
    let embedded: XCTAttachment = XCTAttachment(screenshot: app.screenshot())
    embedded.name = "Magpie-Diagnostics-Embedded"
    embedded.lifetime = .keepAlways
    add(embedded)
    app.swipeDown()
    toggle("overlay")
    XCTAssertTrue(panel.waitForExistence(timeout: 10))
    let fps: NSPredicate = NSPredicate(format: "label CONTAINS 'FPS'")
    let ready: XCTNSPredicateExpectation = XCTNSPredicateExpectation(predicate: fps, object: panel)
    XCTAssertEqual(XCTWaiter.wait(for: [ready], timeout: 12), .completed)
    toggle("overlay.curve")
    toggle("curve")
    XCTAssertTrue(chart.waitForNonExistence(timeout: 6))
    XCTAssertTrue(panel.exists)
    XCTAssertEqual(app.switches["magpie.diagnostics.overlay.curve"].firstMatch.value as? String, "1")
    toggle("curve")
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
    XCTAssertFalse(chart.exists)
    toggle("enabled")
    XCTAssertTrue(panel.waitForExistence(timeout: 10))
    XCTAssertTrue(pause.wait(for: \.label, toEqual: "暂停采样", timeout: 6))
    toggle("enabled")
    XCTAssertTrue(panel.waitForNonExistence(timeout: 6))
    XCTAssertFalse(pause.exists)
    let logEntry: XCUIElement = app.descendants(matching: .any)["magpie.diagnostics.log.open"].firstMatch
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
    let logShot: XCTAttachment = XCTAttachment(screenshot: app.screenshot())
    logShot.name = "Magpie-RuntimeLog-Cards"
    logShot.lifetime = .keepAlways
    add(logShot)
  }
}
