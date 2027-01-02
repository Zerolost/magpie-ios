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
  func testToolbarMotionRegistryPairsAcrossTabs() {
    let registry: NativeToolbarMotionRegistry = NativeToolbarMotionRegistry()
    XCTAssertEqual(registry.activePage, .home)
    let homeToken: UUID = registry.register(pair: .principalTitle, page: .home)
    let settingsToken: UUID = registry.register(pair: .principalTitle, page: .settings)
    XCTAssertTrue(registry.hasRegistration(pair: .principalTitle, page: .home))
    XCTAssertTrue(registry.hasRegistration(pair: .principalTitle, page: .settings))
    XCTAssertTrue(registry.isPaired(.principalTitle, page: .home))
    XCTAssertTrue(registry.isSource(.home))
    XCTAssertFalse(registry.participates(.settings))

    registry.activate(.settings)
    XCTAssertEqual(registry.transition?.from, .home)
    XCTAssertEqual(registry.transition?.to, .settings)
    XCTAssertTrue(registry.isSource(.home))
    XCTAssertFalse(registry.isSource(.settings))
    XCTAssertTrue(registry.participates(.settings))
    XCTAssertTrue(registry.participates(.home))

    registry.unregister(homeToken)
    XCTAssertFalse(registry.isPaired(.principalTitle, page: .home))
    registry.unregister(settingsToken)
    XCTAssertFalse(registry.hasRegistration(pair: .principalTitle, page: .home))
    XCTAssertFalse(registry.hasRegistration(pair: .principalTitle, page: .settings))
  }

  @MainActor
  func testToolbarRegistryKeepsOnePrimaryRegistrationPerPair() {
    let registry: NativeToolbarMotionRegistry = NativeToolbarMotionRegistry()
    let first: UUID = registry.register(pair: .principalTitle, page: .home)
    let second: UUID = registry.register(pair: .principalTitle, page: .home)
    XCTAssertTrue(registry.isPaired(.principalTitle, token: first))
    XCTAssertFalse(registry.isPaired(.principalTitle, token: second))
    XCTAssertTrue(registry.isSource(first))
    XCTAssertFalse(registry.isSource(second))

    let reused: UUID = registry.register(pair: .principalTitle, page: .home, token: first)
    XCTAssertEqual(reused, first)
    XCTAssertEqual(registry.registrations.count, 2)
    XCTAssertTrue(registry.isSource(first))
    XCTAssertFalse(registry.isPaired(.trailingReload, token: first))

    registry.unregister(first)
    XCTAssertFalse(registry.isSource(first))
    XCTAssertTrue(registry.isSource(second))
    XCTAssertTrue(registry.isPaired(.principalTitle, token: second))
    registry.unregister(first)
    XCTAssertEqual(registry.registrations.count, 1)
    registry.unregister(second)
    XCTAssertTrue(registry.registrations.isEmpty)
    XCTAssertFalse(registry.isSource(second))
    XCTAssertFalse(registry.isPaired(.principalTitle, token: second))
  }

  @MainActor
  func testToolbarRapidSwitchExcludesOlderPagesAndKeepsLatestTransition() throws {
    let registry: NativeToolbarMotionRegistry = NativeToolbarMotionRegistry()
    let home: UUID = registry.register(pair: .principalTitle, page: .home)
    let settings: UUID = registry.register(pair: .principalTitle, page: .settings)
    let connections: UUID = registry.register(pair: .principalTitle, page: .connections)
    registry.activate(.settings)
    let firstTransition: UUID = try XCTUnwrap(registry.transition?.id)
    registry.activate(.connections)
    let latestTransition: UUID = try XCTUnwrap(registry.transition?.id)
    XCTAssertNotEqual(firstTransition, latestTransition)
    XCTAssertEqual(registry.transition?.from, .settings)
    XCTAssertEqual(registry.transition?.to, .connections)
    XCTAssertFalse(registry.participates(.home))
    XCTAssertFalse(registry.isSource(home))
    XCTAssertFalse(registry.isPaired(.principalTitle, token: home))
    XCTAssertTrue(registry.isSource(settings))
    XCTAssertFalse(registry.isSource(connections))
    XCTAssertTrue(registry.isPaired(.principalTitle, token: connections))

    registry.activate(.connections)
    XCTAssertEqual(registry.transition?.id, latestTransition)
    registry.settle()
    XCTAssertNil(registry.transition)
    XCTAssertFalse(registry.isSource(settings))
    XCTAssertTrue(registry.isSource(connections))
  }

  @MainActor
  func testToolbarUnregisterLeavesNoSourceOrPairResidue() {
    let registry: NativeToolbarMotionRegistry = NativeToolbarMotionRegistry()
    let home: UUID = registry.register(pair: .principalTitle, page: .home)
    let settings: UUID = registry.register(pair: .principalTitle, page: .settings)
    registry.activate(.settings)
    registry.unregister(home)
    XCTAssertFalse(registry.hasRegistration(pair: .principalTitle, page: .home))
    XCTAssertFalse(registry.isSource(home))
    XCTAssertFalse(registry.isPaired(.principalTitle, token: home))
    XCTAssertFalse(registry.isPaired(.principalTitle, token: settings))
    registry.unregister(settings)
    registry.settle()
    XCTAssertTrue(registry.registrations.isEmpty)
    XCTAssertNil(registry.transition)
    XCTAssertFalse(registry.isSource(settings))
    XCTAssertFalse(registry.isPaired(.principalTitle, page: .settings))
  }

  @MainActor
  func testToolbarRegistrySettlesImmediateTransitions() {
    let registry: NativeToolbarMotionRegistry = NativeToolbarMotionRegistry()
    registry.activate(.settings, durationNanoseconds: 0)
    XCTAssertEqual(registry.activePage, .settings)
    XCTAssertNil(registry.transition)
    XCTAssertEqual(NativeToolbarMotion.pairingDuration(reduced: true, style: .lively), 0)
    XCTAssertEqual(NativeToolbarMotion.pairingDuration(reduced: false, style: .off), 0)
    XCTAssertGreaterThan(NativeToolbarMotion.pairingDuration(reduced: false, style: .gentle), NativeToolbarMotion.pairingDurationNanoseconds)
  }
  @MainActor
  func testUnchangedWebInputsSkipRepresentableUpdate() {
    let model: NativeHostModel = NativeHostModel(isolated: true)
    let page: NativePageSession = model.home
    let input: NativeMagpieWebView = NativeMagpieWebView(model: model, session: page, bottom: 24)
    XCTAssertEqual(input, NativeMagpieWebView(model: model, session: page, bottom: 24))
    XCTAssertNotEqual(input, NativeMagpieWebView(model: model, session: page, bottom: 25))
    XCTAssertNotEqual(input, NativeMagpieWebView(model: model, session: model.plugins, bottom: 24))
    XCTAssertNotEqual(input, NativeMagpieWebView(model: model, session: page, bottom: 24, appearance: .dark))
    let pink: NativeMagpieWebView = NativeMagpieWebView(model: model, session: page, bottom: 24, accent: .pink)
    XCTAssertNotEqual(input, pink)
    XCTAssertEqual(pink, NativeMagpieWebView(model: model, session: page, bottom: 24, accent: .pink))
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
