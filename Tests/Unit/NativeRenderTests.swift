import Combine
import XCTest
import SwiftUI
@testable import Magpie

final class NativeRenderTests: XCTestCase {
  func testToolbarRespectsReduceMotion() {
    XCTAssertNil(NativeToolbarMotion.animation(reduced: true))
    XCTAssertNotNil(NativeToolbarMotion.animation(reduced: false))
  }

  @MainActor
  func testUnchangedWebInputsSkipRepresentableUpdate() {
    let model: NativeHostModel = NativeHostModel(isolated: true)
    let page: NativePageSession = model.home
    let input: NativeMagpieWebView = NativeMagpieWebView(model: model, session: page, bottom: 24)
    XCTAssertEqual(input, NativeMagpieWebView(model: model, session: page, bottom: 24))
    XCTAssertNotEqual(input, NativeMagpieWebView(model: model, session: page, bottom: 25))
    XCTAssertNotEqual(input, NativeMagpieWebView(model: model, session: model.plugins, bottom: 24))
    let url: URL = URL(string: "https://example.test/")!
    page.begin(url, message: "加载")
    let changed: NativeMagpieWebView = NativeMagpieWebView(model: model, session: page, bottom: 24)
    XCTAssertNotEqual(input, changed)
    page.begin(url, message: "重新加载")
    XCTAssertNotEqual(changed, NativeMagpieWebView(model: model, session: page, bottom: 24))
  }

  @MainActor
  func testWebShareSuppressesDuplicatePublication() {
    let model: NativeWebShareModel = NativeWebShareModel()
    var info: NativeWebShareInfo = NativeWebShareInfo()
    info.enabled = true
    info.webKey = "example"
    model.apply(info, reveal: false)
    var changes: Int = 0
    let token = model.objectWillChange.sink { changes += 1 }
    model.apply(info, reveal: false)
    model.hideKey()
    XCTAssertEqual(changes, 0)
    model.apply(info, reveal: true)
    XCTAssertEqual(changes, 1)
    XCTAssertEqual(model.info.webKey, "")
    model.hideKey()
    XCTAssertNil(model.revealedWebKey)
    XCTAssertEqual(changes, 2)
    token.cancel()
  }
}
