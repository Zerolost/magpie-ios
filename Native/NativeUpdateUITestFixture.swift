import Foundation

extension NativeUpdateCenter {
  static func forApplication() -> NativeUpdateCenter {
    #if DEBUG && targetEnvironment(simulator)
    if let fixture: NativeUpdateUITestFixture = NativeUpdateUITestFixture.current {
      return fixture.makeCenter()
    }
    #endif
    return NativeUpdateCenter()
  }
}

#if DEBUG && targetEnvironment(simulator)
import SwiftUI

@MainActor
final class NativeUpdateUITestFixture {
  struct Configuration {
    enum Scenario: String, Equatable, Sendable {
      case root, foreground, notice
    }

    enum Release: String, Equatable, Sendable {
      case stable, newer

      var tag: String { self == .stable ? "v2.0.17" : "v2.0.18" }
      var id: Int64 { self == .stable ? 17 : 18 }
    }

    let scenario: Scenario
    let suiteID: UUID
    let release: Release
    let preserve: Bool

    init?(environment: [String: String], arguments: [String]) {
      guard environment["MAGPIE_UI_TEST"] == "1" else { return nil }
      func value(_ flag: String) -> String? {
        let indices: [Int] = arguments.indices.filter { arguments[$0] == flag }
        guard indices.count == 1, let index: Int = indices.first,
              arguments.indices.contains(index + 1) else { return nil }
        return arguments[index + 1]
      }
      guard let scenarioValue: String = value("--magpie-update-fixture"),
            let scenario: Scenario = Scenario(rawValue: scenarioValue),
            let suiteValue: String = value("--magpie-update-suite"),
            let suiteID: UUID = UUID(uuidString: suiteValue),
            let releaseValue: String = value("--magpie-update-release"),
            let release: Release = Release(rawValue: releaseValue),
            let preserveValue: String = value("--magpie-update-preserve"),
            ["0", "1"].contains(preserveValue) else { return nil }
      self.scenario = scenario
      self.suiteID = suiteID
      self.release = release
      preserve = preserveValue == "1"
    }
  }

  static let current: NativeUpdateUITestFixture? = Configuration(
    environment: ProcessInfo.processInfo.environment,
    arguments: ProcessInfo.processInfo.arguments
  ).map { NativeUpdateUITestFixture(configuration: $0) }

  let configuration: Configuration
  let defaults: UserDefaults
  private let clockKey: String = "magpie.updates.uitest.clock"
  private var date: Date
  private var noticeSeeded: Bool = false

  init(configuration: Configuration) {
    self.configuration = configuration
    let suite: String = "magpie.updates.uitest.\(configuration.suiteID.uuidString)"
    guard let defaults: UserDefaults = UserDefaults(suiteName: suite) else {
      preconditionFailure("无法创建更新测试偏好")
    }
    self.defaults = defaults
    if !configuration.preserve { defaults.removePersistentDomain(forName: suite) }
    let initial: Date = Date(timeIntervalSince1970: 1_800_000_000)
    let saved: Date = defaults.object(forKey: clockKey) as? Date ?? initial
    date = configuration.preserve ? saved.addingTimeInterval(7 * 60 * 60) : initial
    defaults.set(date, forKey: clockKey)
    if !configuration.preserve && configuration.scenario == .foreground {
      defaults.set(date, forKey: "magpie.updates.lastAttempt")
      defaults.set(date, forKey: "magpie.updates.lastSuccess")
    }
    defaults.synchronize()
  }

  func makeCenter() -> NativeUpdateCenter {
    let transport: NativeUpdateUITestTransport = NativeUpdateUITestTransport(
      releaseTag: configuration.release.tag, releaseID: configuration.release.id
    )
    return NativeUpdateCenter(
      currentVersion: "2.0.16", isUITest: false, defaults: defaults,
      client: NativeUpdateClient { request in try transport.response(request) },
      now: { self.date }
    )
  }

  func sceneChanged(_ phase: ScenePhase, model: NativeHostModel) {
    if phase == .active && configuration.scenario == .notice && !noticeSeeded {
      noticeSeeded = true
      model.setNotice("离线更新阻塞提示")
    }
    if phase == .background { advanceClock() }
  }

  func advanceClock() {
    date = date.addingTimeInterval(7 * 60 * 60)
    defaults.set(date, forKey: clockKey)
    defaults.synchronize()
  }
}

private final class NativeUpdateUITestTransport: @unchecked Sendable {
  let releaseTag: String
  let releaseID: Int64
  private let lock: NSLock = NSLock()
  private var count: Int = 0

  init(releaseTag: String, releaseID: Int64) {
    self.releaseTag = releaseTag
    self.releaseID = releaseID
  }

  func response(_ request: URLRequest) throws -> (Data, URLResponse) {
    guard let url: URL = request.url,
          url.absoluteString == "https://api.github.com/repos/Zerolost/magpie-ios/releases?per_page=100&page=1",
          let response: HTTPURLResponse = HTTPURLResponse(url: url, statusCode: 200, httpVersion: nil, headerFields: nil) else {
      throw NativeUpdateError.invalidResponse
    }
    lock.lock()
    count += 1
    let check: Int = count
    lock.unlock()
    let tag: String = releaseTag
    let package: String = "MagpieFull-unsigned.ipa"
    let notes: String = "离线更新说明 \(tag)\n检查序号：\(check)\n完整更新说明结尾。"
    let record: [String: Any] = [
      "id": releaseID,
      "tag_name": tag,
      "draft": false,
      "prerelease": false,
      "published_at": "2026-12-01T00:00:00Z",
      "body": notes,
      "assets": [[
        "name": package,
        "state": "uploaded",
        "size": 1024,
        "browser_download_url": "https://github.com/Zerolost/magpie-ios/releases/download/\(tag)/\(package)"
      ]]
    ]
    return (try JSONSerialization.data(withJSONObject: [record]), response)
  }
}
#endif
