import SwiftUI
import XCTest
@testable import Magpie

final class NativeMotionTests: XCTestCase {
  func testMotionPolicyPreservesNonAnimatedAndInteractiveTransactions() {
    let policy = NativeMotionPolicy(style: .gentle, reduced: false)
    var idle = Transaction()
    policy.apply(to: &idle)
    XCTAssertNil(idle.animation)
    XCTAssertFalse(idle.disablesAnimations)
    var interactive = Transaction(animation: .linear)
    interactive.isContinuous = true
    policy.apply(to: &interactive)
    XCTAssertEqual(interactive.animation, .linear)
    var blocked = Transaction()
    blocked.disablesAnimations = true
    policy.apply(to: &blocked)
    XCTAssertNil(blocked.animation)
    XCTAssertTrue(blocked.disablesAnimations)
    var animated = Transaction(animation: .linear)
    policy.apply(to: &animated)
    XCTAssertEqual(animated.animation, NativeMotionStyle.gentle.animation(reducedMotion: false))
  }

  func testToolbarGlyphsStayWithinTheirOwnBarItems() {
    for pair in NativeToolbarPair.allCases {
      if pair.slot == .principal {
        XCTAssertTrue(pair.geometry.contains(.position))
      } else {
        XCTAssertTrue(pair.geometry.contains(.size))
        XCTAssertFalse(pair.geometry.contains(.position))
      }
    }
  }

  func testAllSurfacesFollowMotionPreferences() {
    for style in NativeMotionStyle.allCases {
      for reduced in [false, true] {
        let policy = NativeMotionPolicy(style: style, reduced: reduced)
        let enabled = !reduced && style != .off
        var transaction = Transaction(animation: .default)
        policy.apply(to: &transaction)
        XCTAssertEqual(transaction.animation, style.animation(reducedMotion: reduced))
        XCTAssertEqual(transaction.disablesAnimations, !enabled)
        XCTAssertEqual(policy.pairingDuration > 0, enabled)
        XCTAssertEqual(policy.revealDuration > 0, enabled)
        XCTAssertEqual(policy.enabled, enabled)
      }
    }
  }

  @MainActor
  func testRegistrationAndGeometryUpdatesCannotReplayAnEntrance() {
    let registry = NativeToolbarMotionRegistry()
    let first = registry.register(pair: .principalTitle, page: .home)
    XCTAssertTrue(registry.enter(first))
    XCTAssertFalse(registry.enter(first))
    registry.unregister(first)
    let replacement = registry.register(pair: .principalTitle, page: .home)
    registry.unregister(first)
    XCTAssertFalse(registry.enter(replacement))
    XCTAssertTrue(registry.isSource(replacement))
    registry.activate(.settings)
    XCTAssertFalse(registry.enter(replacement))
    registry.activate(.home)
    XCTAssertTrue(registry.enter(replacement))
    registry.settle()
    XCTAssertFalse(registry.enter(replacement))
  }

  @MainActor
  func testCrossPageSlotsKeepSecondaryToolsIndependent() {
    let registry = NativeToolbarMotionRegistry()
    let title = registry.register(pair: .principalTitle, page: .home)
    let menu = registry.register(pair: .leadingInstance, page: .home)
    let reload = registry.register(pair: .trailingReload, page: .home)
    let mode = registry.register(pair: .principalPluginMode, page: .plugins)
    let help = registry.register(pair: .leadingPluginHelp, page: .plugins)
    let otherMenu = registry.register(pair: .leadingInstance, page: .plugins)
    let importer = registry.register(pair: .trailingPluginImport, page: .plugins)
    registry.activate(.plugins)
    XCTAssertTrue(registry.isSource(title))
    XCTAssertTrue(registry.isPaired(.principalPluginMode, token: mode))
    XCTAssertFalse(registry.isSource(mode))
    XCTAssertTrue(registry.isSource(menu))
    XCTAssertTrue(registry.isPaired(.leadingInstance, token: otherMenu))
    XCTAssertFalse(registry.isPaired(.leadingPluginHelp, token: help))
    XCTAssertTrue(registry.isSource(reload))
    XCTAssertTrue(registry.isPaired(.trailingPluginImport, token: importer))
    registry.unregister(reload)
    XCTAssertFalse(registry.isPaired(.trailingPluginImport, token: importer))
    XCTAssertTrue(registry.isSource(importer))
  }

  @MainActor
  func testSameSlotRebindingAndStaleCompletion() throws {
    let registry = NativeToolbarMotionRegistry()
    let reload = registry.register(pair: .trailingReload, page: .home)
    let duplicate = registry.register(pair: .trailingConnectionAdd, page: .home)
    XCTAssertTrue(registry.isSource(reload))
    XCTAssertFalse(registry.isSource(duplicate))
    registry.register(pair: .trailingConnectionAdd, page: .connections, token: reload)
    XCTAssertTrue(registry.isSource(duplicate))
    XCTAssertFalse(registry.hasRegistration(pair: .trailingReload, page: .home))
    registry.activate(.connections)
    let oldID = try XCTUnwrap(registry.transition?.id)
    registry.activate(.settings)
    let newID = try XCTUnwrap(registry.transition?.id)
    registry.finish(oldID)
    XCTAssertEqual(registry.transition?.id, newID)
    registry.activate(.settings, durationNanoseconds: 0)
    XCTAssertNil(registry.transition)
    registry.finish(newID)
    XCTAssertEqual(registry.activePage, .settings)
  }

  @MainActor
  func testSettingsPushAndPopKeepTitlePositionsIndependent() {
    let nested: [(NativeToolbarPage, NativeToolbarPage)] = [
      (.detail(.diagnostics), .runtimeLog),
      (.detail(.updates), .releaseNotes)
    ]
    let routes: [(NativeToolbarPage, NativeToolbarPage)] = NativeSettingsPage.allCases.map {
      (.settings, .detail($0))
    } + nested
    for (parent, child) in routes {
      let registry: NativeToolbarMotionRegistry = NativeToolbarMotionRegistry(initialPage: parent)
      let parentTitle: UUID = registry.register(pair: .principalTitle, page: parent)
      let childTitle: UUID = registry.register(pair: .principalTitle, page: child)
      for (page, token) in [(child, childTitle), (parent, parentTitle)] {
        let route: String = "\(registry.activePage) → \(page)"
        registry.activate(page)
        XCTAssertNotNil(registry.transition)
        XCTAssertFalse(registry.isPaired(.principalTitle, token: parentTitle), route)
        XCTAssertFalse(registry.isPaired(.principalTitle, token: childTitle), route)
        XCTAssertTrue(registry.enter(token))
        XCTAssertFalse(registry.enter(token))
      }
      registry.settle()
    }
  }

  @MainActor
  func testSettingsDetailStillPairsTitlesAcrossTabs() {
    let registry: NativeToolbarMotionRegistry = NativeToolbarMotionRegistry(initialPage: .detail(.files))
    let detail: UUID = registry.register(pair: .principalTitle, page: .detail(.files))
    let tab: UUID = registry.register(pair: .principalTitle, page: .connections)
    for (index, from, to) in [(1, detail, tab), (2, tab, detail)] {
      registry.activateTab(index, durationNanoseconds: NativeToolbarMotion.pairingDurationNanoseconds)
      XCTAssertTrue(registry.isPaired(.principalTitle, token: from))
      XCTAssertTrue(registry.isPaired(.principalTitle, token: to))
      XCTAssertTrue(registry.isSource(from))
      XCTAssertFalse(registry.isSource(to))
    }
    registry.settle()
  }

  @MainActor
  func testSettingsReentryKeepsVisibleDestinationAndHandlesCancelledPop() {
    let registry = NativeToolbarMotionRegistry()
    let list = UUID()
    let settings = UUID()
    let logs = UUID()
    registry.activateTab(2, durationNanoseconds: 0)
    registry.appear(.settings, owner: list, durationNanoseconds: 0)
    registry.appear(.detail(.diagnostics), owner: settings, durationNanoseconds: 0)
    registry.disappear(owner: list, durationNanoseconds: 0)
    registry.appear(.runtimeLog, owner: logs, durationNanoseconds: 0)
    registry.disappear(owner: settings, durationNanoseconds: 0)
    registry.appear(.detail(.diagnostics), owner: settings, durationNanoseconds: 0)
    registry.disappear(owner: settings, durationNanoseconds: 0)
    XCTAssertEqual(registry.activePage, .runtimeLog)
    registry.activateTab(3, durationNanoseconds: 0)
    registry.disappear(owner: logs, durationNanoseconds: 0)
    XCTAssertEqual(registry.activePage, .plugins)
    registry.activateTab(2, durationNanoseconds: 0)
    XCTAssertEqual(registry.activePage, .runtimeLog)
    registry.appear(.detail(.diagnostics), owner: settings, durationNanoseconds: 0)
    registry.disappear(owner: logs, durationNanoseconds: 0)
    XCTAssertEqual(registry.activePage, .detail(.diagnostics))
  }

  @MainActor
  func testSheetIsolationAndMotionChangeDuringTransition() {
    let root = NativeToolbarMotionRegistry()
    let sheet = NativeToolbarMotionRegistry(initialPage: .sheet)
    let done = sheet.register(pair: .trailingConfirm, page: .sheet)
    let title = root.register(pair: .principalTitle, page: .settings)
    root.activate(.settings)
    XCTAssertNotNil(root.transition)
    root.motionChanged()
    XCTAssertNil(root.transition)
    XCTAssertFalse(root.enter(title))
    XCTAssertFalse(root.isSource(done))
    XCTAssertTrue(sheet.isSource(done))
    XCTAssertTrue(sheet.enter(done))
    sheet.unregister(done)
    XCTAssertTrue(sheet.registrations.isEmpty)
    XCTAssertTrue(root.isSource(title))
  }
}
