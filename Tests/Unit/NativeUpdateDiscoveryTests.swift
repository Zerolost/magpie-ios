import Foundation
import XCTest
@testable import Magpie

private final class NativeUpdateDiscoveryCounter: @unchecked Sendable {
  private let lock: NSLock = NSLock()
  private var value: Int = 0

  @discardableResult
  func increment() -> Int {
    lock.lock()
    defer { lock.unlock() }
    value += 1
    return value
  }

  var count: Int {
    lock.lock()
    defer { lock.unlock() }
    return value
  }
}

private enum NativeUpdateDiscoveryFixture {
  static let preference: String = "magpie.updates.automatic"
  static let lastAttempt: String = "magpie.updates.lastAttempt"
  static let lastSuccess: String = "magpie.updates.lastSuccess"
  static let checksum: String = String(repeating: "a", count: 64)

  static func record(
    _ id: Int,
    tag: String,
    prerelease: Bool = false,
    assetName: String? = nil
  ) -> String {
    let assets: String
    if let assetName {
      let download: String = "https://github.com/Zerolost/magpie-ios/releases/download/\(tag)/\(assetName)"
      assets = """
      [{"name":"\(assetName)","state":"uploaded","size":1024,"browser_download_url":"\(download)","digest":"sha256:\(checksum)"}]
      """
    } else {
      assets = "[]"
    }
    return """
    {"id":\(id),"tag_name":"\(tag)","draft":false,"prerelease":\(prerelease),"published_at":"2026-12-01T00:00:00Z","name":"Release \(tag)","body":"Update notes for \(tag)","assets":\(assets)}
    """
  }

  static func response(_ request: URLRequest, json: String) throws -> (Data, URLResponse) {
    guard let url: URL = request.url,
          let response: HTTPURLResponse = HTTPURLResponse(url: url, statusCode: 200, httpVersion: nil, headerFields: nil) else {
      throw NativeUpdateError.invalidResponse
    }
    return (Data(json.utf8), response)
  }

  static func client(_ json: String, counter: NativeUpdateDiscoveryCounter) -> NativeUpdateClient {
    NativeUpdateClient { request in
      counter.increment()
      return try response(request, json: json)
    }
  }

  static func preferences() throws -> (String, UserDefaults) {
    let name: String = "magpie.updates.discovery.\(UUID().uuidString)"
    guard let defaults: UserDefaults = UserDefaults(suiteName: name) else {
      throw NativeUpdateError.invalidResponse
    }
    return (name, defaults)
  }

  static func clearThrottle(in defaults: UserDefaults) {
    defaults.removeObject(forKey: lastAttempt)
    defaults.removeObject(forKey: lastSuccess)
  }
}

final class NativeUpdateDiscoveryTests: XCTestCase {
  @MainActor
  func testLegacyInstallDiscoversLatestStableReleaseAndKeepsPromptMatchedToItsAsset() async throws {
    let (suite, defaults): (String, UserDefaults) = try NativeUpdateDiscoveryFixture.preferences()
    defer { defaults.removePersistentDomain(forName: suite) }
    let counter: NativeUpdateDiscoveryCounter = NativeUpdateDiscoveryCounter()
    let body: String = "[\(NativeUpdateDiscoveryFixture.record(18, tag: "v2.0.18-rc.1", prerelease: true)),\(NativeUpdateDiscoveryFixture.record(17, tag: "v2.0.17", assetName: "MagpieFull-unsigned.ipa")),\(NativeUpdateDiscoveryFixture.record(16, tag: "v2.0.16"))]"
    let client: NativeUpdateClient = NativeUpdateDiscoveryFixture.client(body, counter: counter)
    let center: NativeUpdateCenter = NativeUpdateCenter(currentVersion: "2.0.16", isUITest: false, defaults: defaults, client: client)

    XCTAssertNil(defaults.object(forKey: NativeUpdateDiscoveryFixture.preference))
    XCTAssertTrue(center.automatic)
    center.checkIfNeeded()
    XCTAssertEqual(center.status, .checking)
    await center.checkTask?.value

    XCTAssertEqual(counter.count, 1)
    XCTAssertEqual(center.status, .checked)
    XCTAssertEqual(center.releases.map(\.id), [18, 17])
    let prompt: NativeUpdateCenter.Prompt = try XCTUnwrap(center.prompt)
    XCTAssertTrue(prompt.automatic)
    XCTAssertEqual(prompt.release.id, 17)
    XCTAssertEqual(prompt.release.tag, "v2.0.17")
    XCTAssertEqual(prompt.release.version, try XCTUnwrap(NativeUpdateVersion("2.0.17")))
    XCTAssertFalse(prompt.release.isPrerelease)
    XCTAssertNil(defaults.object(forKey: NativeUpdateDiscoveryFixture.preference))

    let listed: NativeUpdateRelease = try XCTUnwrap(center.releases.first { $0.id == prompt.release.id })
    let package: NativeUpdatePackage = try XCTUnwrap(prompt.release.package)
    XCTAssertEqual(listed.tag, prompt.release.tag)
    XCTAssertEqual(listed.package?.name, package.name)
    XCTAssertEqual(package.name, "MagpieFull-unsigned.ipa")
    XCTAssertEqual(package.download.absoluteString, "https://github.com/Zerolost/magpie-ios/releases/download/v2.0.17/MagpieFull-unsigned.ipa")
    XCTAssertEqual(package.sha256, NativeUpdateDiscoveryFixture.checksum)
    let importLink: URLComponents = try XCTUnwrap(URLComponents(url: package.importURL, resolvingAgainstBaseURL: false))
    XCTAssertEqual(importLink.scheme, "loadcontroller")
    XCTAssertEqual(importLink.host, "import")
    XCTAssertEqual(importLink.queryItems?.first { $0.name == "url" }?.value, package.download.absoluteString)
    XCTAssertEqual(importLink.queryItems?.first { $0.name == "name" }?.value, package.name)
  }

  @MainActor
  func testExplicitlySavedOptOutStillBlocksAutomaticDiscovery() async throws {
    let (suite, defaults): (String, UserDefaults) = try NativeUpdateDiscoveryFixture.preferences()
    defer { defaults.removePersistentDomain(forName: suite) }
    defaults.set(false, forKey: NativeUpdateDiscoveryFixture.preference)
    let counter: NativeUpdateDiscoveryCounter = NativeUpdateDiscoveryCounter()
    let client: NativeUpdateClient = NativeUpdateDiscoveryFixture.client(
      "[\(NativeUpdateDiscoveryFixture.record(17, tag: "v2.0.17", assetName: "MagpieFull-unsigned.ipa"))]",
      counter: counter
    )
    let center: NativeUpdateCenter = NativeUpdateCenter(currentVersion: "2.0.16", isUITest: false, defaults: defaults, client: client)

    XCTAssertFalse(center.automatic)
    center.checkIfNeeded()
    await center.checkTask?.value
    XCTAssertNil(center.checkTask)
    XCTAssertEqual(center.status, .idle)
    XCTAssertNil(center.prompt)
    XCTAssertEqual(counter.count, 0)
  }

  @MainActor
  func testSkippingOneVersionDoesNotHideTheNextGitHubRelease() async throws {
    let (suite, defaults): (String, UserDefaults) = try NativeUpdateDiscoveryFixture.preferences()
    defer { defaults.removePersistentDomain(forName: suite) }
    let counter: NativeUpdateDiscoveryCounter = NativeUpdateDiscoveryCounter()
    let skipped: String = NativeUpdateDiscoveryFixture.record(17, tag: "v2.0.17", assetName: "MagpieFull-unsigned.ipa")
    let initial: NativeUpdateCenter = NativeUpdateCenter(
      currentVersion: "2.0.16", isUITest: false, defaults: defaults,
      client: NativeUpdateDiscoveryFixture.client("[\(skipped)]", counter: counter)
    )
    initial.checkIfNeeded()
    await initial.checkTask?.value
    let firstPrompt: NativeUpdateCenter.Prompt = try XCTUnwrap(initial.prompt)
    initial.dismiss(firstPrompt, choice: .skipVersion)
    XCTAssertNil(initial.prompt)
    XCTAssertTrue(initial.automatic)

    NativeUpdateDiscoveryFixture.clearThrottle(in: defaults)
    let sameVersion: NativeUpdateCenter = NativeUpdateCenter(
      currentVersion: "2.0.16", isUITest: false, defaults: defaults,
      client: NativeUpdateDiscoveryFixture.client("[\(skipped)]", counter: counter)
    )
    sameVersion.checkIfNeeded()
    await sameVersion.checkTask?.value
    XCTAssertEqual(sameVersion.status, .checked)
    XCTAssertNil(sameVersion.prompt)
    XCTAssertTrue(sameVersion.automatic)

    NativeUpdateDiscoveryFixture.clearThrottle(in: defaults)
    let newer: String = NativeUpdateDiscoveryFixture.record(18, tag: "v2.0.18", assetName: "MagpieFull-unsigned.ipa")
    let nextVersion: NativeUpdateCenter = NativeUpdateCenter(
      currentVersion: "2.0.16", isUITest: false, defaults: defaults,
      client: NativeUpdateDiscoveryFixture.client("[\(skipped),\(newer)]", counter: counter)
    )
    nextVersion.checkIfNeeded()
    await nextVersion.checkTask?.value
    let nextPrompt: NativeUpdateCenter.Prompt = try XCTUnwrap(nextVersion.prompt)
    XCTAssertEqual(nextPrompt.release.id, 18)
    XCTAssertEqual(nextPrompt.release.tag, "v2.0.18")
    XCTAssertTrue(nextPrompt.automatic)
    XCTAssertEqual(counter.count, 3)
  }

  @MainActor
  func testAutomaticDiscoveryHonorsAttemptAndSuccessCooldowns() async throws {
    let (suite, defaults): (String, UserDefaults) = try NativeUpdateDiscoveryFixture.preferences()
    defer { defaults.removePersistentDomain(forName: suite) }
    let counter: NativeUpdateDiscoveryCounter = NativeUpdateDiscoveryCounter()
    let center: NativeUpdateCenter = NativeUpdateCenter(
      currentVersion: "2.0.16", isUITest: false, defaults: defaults,
      client: NativeUpdateDiscoveryFixture.client("[]", counter: counter)
    )

    defaults.set(Date(), forKey: NativeUpdateDiscoveryFixture.lastAttempt)
    defaults.set(Date(timeIntervalSinceNow: -7 * 60 * 60), forKey: NativeUpdateDiscoveryFixture.lastSuccess)
    center.checkIfNeeded()
    XCTAssertNil(center.checkTask)
    XCTAssertEqual(counter.count, 0)

    defaults.set(Date(timeIntervalSinceNow: -16 * 60), forKey: NativeUpdateDiscoveryFixture.lastAttempt)
    defaults.set(Date(timeIntervalSinceNow: -5 * 60 * 60 - 59 * 60), forKey: NativeUpdateDiscoveryFixture.lastSuccess)
    center.checkIfNeeded()
    XCTAssertNil(center.checkTask)
    XCTAssertEqual(counter.count, 0)

    defaults.set(Date(timeIntervalSinceNow: -6 * 60 * 60 - 60), forKey: NativeUpdateDiscoveryFixture.lastSuccess)
    center.checkIfNeeded()
    await center.checkTask?.value
    XCTAssertEqual(center.status, .checked)
    XCTAssertEqual(counter.count, 1)

    center.checkIfNeeded()
    XCTAssertNil(center.checkTask)
    XCTAssertEqual(counter.count, 1)
  }

  @MainActor
  func testManualRetryRecoversAfterFailedAutomaticGitHubRequest() async throws {
    let (suite, defaults): (String, UserDefaults) = try NativeUpdateDiscoveryFixture.preferences()
    defer { defaults.removePersistentDomain(forName: suite) }
    let counter: NativeUpdateDiscoveryCounter = NativeUpdateDiscoveryCounter()
    let client: NativeUpdateClient = NativeUpdateClient { request in
      if counter.increment() == 1 { throw URLError(.notConnectedToInternet) }
      return try NativeUpdateDiscoveryFixture.response(
        request,
        json: "[\(NativeUpdateDiscoveryFixture.record(17, tag: "v2.0.17", assetName: "MagpieFull-unsigned.ipa"))]"
      )
    }
    let center: NativeUpdateCenter = NativeUpdateCenter(currentVersion: "2.0.16", isUITest: false, defaults: defaults, client: client)

    center.checkIfNeeded()
    await center.checkTask?.value
    XCTAssertEqual(center.status, .failed("网络不可用，请联网后重试。"))
    XCTAssertNil(center.prompt)
    XCTAssertNil(defaults.object(forKey: NativeUpdateDiscoveryFixture.lastSuccess))
    XCTAssertEqual(counter.count, 1)

    center.checkIfNeeded()
    XCTAssertNil(center.checkTask)
    XCTAssertEqual(counter.count, 1)
    center.checkManually()
    await center.checkTask?.value
    XCTAssertEqual(center.status, .checked)
    let prompt: NativeUpdateCenter.Prompt = try XCTUnwrap(center.prompt)
    XCTAssertEqual(prompt.release.tag, "v2.0.17")
    XCTAssertEqual(prompt.release.package?.name, "MagpieFull-unsigned.ipa")
    XCTAssertEqual(counter.count, 2)
  }
}
