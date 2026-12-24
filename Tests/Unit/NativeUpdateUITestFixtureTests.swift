import Foundation
import XCTest
@testable import Magpie

#if DEBUG && targetEnvironment(simulator)
private final class NativeUpdateUITestCounter: @unchecked Sendable {
  private let lock: NSLock = NSLock()
  private var value: Int = 0

  func increment() {
    lock.lock()
    value += 1
    lock.unlock()
  }

  var count: Int {
    lock.lock()
    defer { lock.unlock() }
    return value
  }
}

final class NativeUpdateUITestFixtureTests: XCTestCase {
  private func arguments(_ scenario: String = "root", suite: String = UUID().uuidString) -> [String] {
    [
      "--magpie-update-fixture", scenario,
      "--magpie-update-suite", suite,
      "--magpie-update-release", "stable",
      "--magpie-update-preserve", "0"
    ]
  }

  @MainActor
  func testFixtureRequiresTheExistingUIIsolationModeAndAllUniqueArguments() {
    let enabled: [String: String] = ["MAGPIE_UI_TEST": "1"]
    XCTAssertNil(NativeUpdateUITestFixture.Configuration(environment: [:], arguments: arguments()))
    XCTAssertNil(NativeUpdateUITestFixture.Configuration(environment: ["MAGPIE_UI_TEST": "true"], arguments: arguments()))
    XCTAssertNil(NativeUpdateUITestFixture.Configuration(environment: enabled, arguments: []))
    XCTAssertNil(NativeUpdateUITestFixture.Configuration(environment: enabled, arguments: arguments("live")))
    XCTAssertNil(NativeUpdateUITestFixture.Configuration(environment: enabled, arguments: arguments() + ["--magpie-update-fixture", "root"]))
  }

  @MainActor
  func testFixtureAcceptsOnlyKnownOfflineScenariosAndReleaseSelections() throws {
    let suite: String = UUID().uuidString
    let values: [String] = [
      "--magpie-update-fixture", "notice",
      "--magpie-update-suite", suite,
      "--magpie-update-release", "newer",
      "--magpie-update-preserve", "1"
    ]
    let fixture: NativeUpdateUITestFixture.Configuration? = NativeUpdateUITestFixture.Configuration(
      environment: ["MAGPIE_UI_TEST": "1"], arguments: values
    )
    let result: NativeUpdateUITestFixture.Configuration = try XCTUnwrap(fixture)
    XCTAssertEqual(result.scenario, .notice)
    let expectedSuite: UUID = try XCTUnwrap(UUID(uuidString: suite))
    XCTAssertEqual(result.suiteID, expectedSuite)
    XCTAssertEqual(result.release, .newer)
    XCTAssertTrue(result.preserve)
    let invalidRelease: [String] = values.enumerated().map { index, value in
      index == 5 ? "latest" : value
    }
    XCTAssertNil(NativeUpdateUITestFixture.Configuration(environment: ["MAGPIE_UI_TEST": "1"], arguments: invalidRelease))
  }

  @MainActor
  func testInjectedClockPreservesExistingAutomaticThrottleBoundaries() async throws {
    let suite: String = "magpie.updates.clock.\(UUID().uuidString)"
    guard let defaults: UserDefaults = UserDefaults(suiteName: suite) else {
      XCTFail("无法创建隔离偏好")
      return
    }
    defer { defaults.removePersistentDomain(forName: suite) }
    var clock: Date = Date(timeIntervalSince1970: 1_800_000_000)
    defaults.set(clock.addingTimeInterval(-899), forKey: "magpie.updates.lastAttempt")
    defaults.set(clock.addingTimeInterval(-21_599), forKey: "magpie.updates.lastSuccess")
    let counter: NativeUpdateUITestCounter = NativeUpdateUITestCounter()
    let client: NativeUpdateClient = NativeUpdateClient { request in
      counter.increment()
      guard let url: URL = request.url,
            let response: HTTPURLResponse = HTTPURLResponse(url: url, statusCode: 200, httpVersion: nil, headerFields: nil) else {
        throw NativeUpdateError.invalidResponse
      }
      return (Data("[]".utf8), response)
    }
    let center: NativeUpdateCenter = NativeUpdateCenter(
      currentVersion: "2.0.16", isUITest: false, defaults: defaults, client: client, now: { clock }
    )

    center.checkIfNeeded()
    XCTAssertNil(center.checkTask)
    XCTAssertEqual(counter.count, 0)
    clock = clock.addingTimeInterval(2)
    center.checkIfNeeded()
    await center.checkTask?.value
    XCTAssertEqual(center.status, .checked)
    XCTAssertEqual(counter.count, 1)
    XCTAssertEqual(defaults.object(forKey: "magpie.updates.lastAttempt") as? Date, clock)
    XCTAssertEqual(defaults.object(forKey: "magpie.updates.lastSuccess") as? Date, clock)
  }
}
#endif
