import XCTest
@testable import Magpie

final class NativeTailscaleTests: XCTestCase {
  func testFriendsUseOnlyTheLocalGatewayPage() throws {
    let base: URL = try XCTUnwrap(URL(string: "http://127.0.0.1:5500/?view=providers&k=fixture&tab=other#ignored"))
    let page: URL = try XCTUnwrap(NativeLocalWeb.friendKeysURL(base: base, ready: true))
    XCTAssertEqual(page.absoluteString, "http://127.0.0.1:5500/?view=gateway&friends=1&locale=zh")
    XCTAssertTrue(NativeLocalWeb.isFriendKeysPage(page))
    XCTAssertFalse(NativeLocalWeb.isFriendKeysPage(base))
    XCTAssertEqual(NativeLocalWeb.friendKeysURL(base: base, ready: false), NativeLocalWeb.authenticatedURL(base: base, target: page))
    XCTAssertNil(NativeLocalWeb.friendKeysURL(base: page, ready: false))
    for raw in ["https://example.invalid/", "http://localhost:5500/admin", "http://example.invalid:5500/"] {
      let url: URL = try XCTUnwrap(URL(string: raw))
      XCTAssertNil(NativeLocalWeb.friendKeysURL(base: url, ready: true))
      XCTAssertNil(NativeLocalWeb.friendKeysURL(base: url, ready: false))
    }
    for query in ["好友密钥", "好友 网关 限额", "好友 供应商", "朋友 密钥"] {
      XCTAssertEqual(NativeSettingsGroup.matching(query).flatMap(\.entries).map(\.action), [.push(.tailscale)])
    }
  }

  func testValidationRejectsUnsafeURLsAndInvalidNamesOrPorts() {
    for raw in ["http://example.org", "https:///", "https://user:pw@example.org", "javascript:alert(1)", "https://example.org:99999", "https://a b.org", "https://a\\@b.org"] {
      XCTAssertNil(NativeTailscaleProfile.httpsURL(raw), raw)
    }
    XCTAssertNotNil(NativeTailscaleProfile.httpsURL("https://example.org/auth?k=1"))
    var profile: NativeTailscaleProfile = NativeTailscaleProfile()
    XCTAssertNil(profile.validationError(port: 0))
    profile.controlURL = "https://example.org:8443/path"
    for port in [1024, 65535] { XCTAssertNil(profile.validationError(port: port)) }
    for port in [-1, 1, 1023, 65536] { XCTAssertNotNil(profile.validationError(port: port)) }
    profile.controlURL += "?key=1"
    XCTAssertNotNil(profile.validationError(port: 0))
    profile.controlURL = ""
    for name in ["", "-host", "a-", "a.b", "a b", String(repeating: "a", count: 64)] {
      profile.hostname = name
      XCTAssertNotNil(profile.validationError(port: 0))
    }
  }

  @MainActor
  func testRestoreRequiresUserConnectionAndVerifiedRunningAndNeverRestoresSharing() async throws {
    let suite: String = UUID().uuidString
    let store: UserDefaults = try XCTUnwrap(UserDefaults(suiteName: suite))
    defer { store.removePersistentDomain(forName: suite) }
    let bridge: TailTestBridge = TailTestBridge()
    let model: NativeTailscaleModel = bridge.model(store)
    model.setAutomatic(true)
    bridge.response = #"{"state":"Running"}"#
    await model.refresh()
    let passive: NativeTailscaleModel = bridge.model(store)
    passive.restore()
    XCTAssertNil(passive.operation)
    bridge.response = #"{"state":"NeedsLogin","authURL":"https://example.org/login"}"#
    model.draft.hostname = "my-phone"
    model.draft.acceptRoutes = true
    model.connect()
    await model.operation?.value
    XCTAssertEqual(model.loginURL?.host, "example.org")
    XCTAssertFalse(model.running)
    let waiting: NativeTailscaleModel = bridge.model(store)
    waiting.restore()
    XCTAssertNil(waiting.operation)
    bridge.response = #"{"state":"NeedsLogin"}"#
    await model.refresh()
    XCTAssertNotNil(model.loginURL)
    bridge.response = #"{"state":"Running","ips":["100.80.1.2","fd7a::1"]}"#
    await model.refresh()
    XCTAssertNil(model.loginURL)
    XCTAssertTrue(model.running)
    model.share(port: 3425, gatewayReady: false)
    XCTAssertNil(model.operation)
    model.share(port: 80, gatewayReady: true)
    XCTAssertNil(model.operation)
    bridge.response = #"{"sharePort":3425}"#
    model.share(port: 3425, gatewayReady: true)
    await model.operation?.value
    XCTAssertEqual(model.apiAddress, "https://100.80.1.2:3425/v1")
    bridge.response = #"{"state":"Running"}"#
    let resumed: NativeTailscaleModel = bridge.model(store)
    resumed.restore()
    resumed.restore()
    await resumed.operation?.value
    XCTAssertEqual(bridge.requests.compactMap { $0["op"] as? String }.filter { $0 == "connect" }.count, 2)
    let request: [String: Any] = try XCTUnwrap(bridge.requests.last)
    XCTAssertEqual(request["op"] as? String, "connect")
    XCTAssertEqual(request["hostname"] as? String, "my-phone")
    XCTAssertEqual(request["controlURL"] as? String, "")
    XCTAssertEqual(request["acceptRoutes"] as? Bool, true)
    XCTAssertEqual(request["sharePort"] as? Int, 0)
    XCTAssertEqual(request["exitNode"] as? String, "")
    XCTAssertNil(request["authKey"])
    bridge.response = #"{"state":"Stopped"}"#
    resumed.disconnect()
    await resumed.operation?.value
    let stopped: NativeTailscaleModel = bridge.model(store)
    stopped.restore()
    XCTAssertNil(stopped.operation)
    bridge.response = "{}"
    stopped.draft.controlURL = "https://other.example.org"
    XCTAssertTrue(stopped.needsLogoutSession)
    stopped.logout()
    await stopped.operation?.value
    let session: [String: Any] = try XCTUnwrap(bridge.requests.dropLast().last)
    XCTAssertEqual(session["op"] as? String, "connect")
    XCTAssertEqual(session["controlURL"] as? String, "")
    XCTAssertEqual(session["acceptRoutes"] as? Bool, false)
    XCTAssertEqual(session["sharePort"] as? Int, 0)
    XCTAssertEqual(session["exitNode"] as? String, "")
    XCTAssertNil(session["authKey"])
    XCTAssertEqual(bridge.requests.last?["op"] as? String, "logout")
    XCTAssertEqual(bridge.requests.last?["hostname"] as? String, "my-phone")
    XCTAssertEqual(bridge.requests.last?["controlURL"] as? String, "")
    XCTAssertEqual(bridge.requests.last?["sharePort"] as? Int, 0)
    XCTAssertNil(bridge.requests.last?["authKey"])
    XCTAssertFalse(stopped.automatic)
  }

  @MainActor
  func testStatusCannotOverrideNewerLoginOrClearErrorsOrDraft() async throws {
    let suite: String = UUID().uuidString
    let store: UserDefaults = try XCTUnwrap(UserDefaults(suiteName: suite))
    defer { store.removePersistentDomain(forName: suite) }
    let bridge: TailTestBridge = TailTestBridge()
    let model: NativeTailscaleModel = bridge.model(store)
    bridge.response = #"{"state":"NeedsLogin","authURL":"http://example.org"}"#
    bridge.onStatus = {
      model.connect()
      model.connect()
    }
    await model.refresh()
    bridge.onStatus = nil
    await model.operation?.value
    XCTAssertEqual(bridge.requests.count, 2)
    XCTAssertNil(model.loginURL)
    XCTAssertNotNil(model.message)
    bridge.response = #"{"state":"Running","peers":[{}, {"id":"n1","online":true,"exit":true,"name":"same"},{"id":"n1"},{"id":"n2","name":"same"}]}"#
    await model.refresh()
    XCTAssertEqual(model.peers.map(\.id), ["n1", "n2"])
    model.draft.exitNode = "n1"
    bridge.response = #"{"state":"Running","exitNode":""}"#
    await model.refresh()
    XCTAssertEqual(model.draft.exitNode, "n1")
    bridge.response = #"{"error":"denied","state":"Off","peers":[]}"#
    model.configure()
    await model.operation?.value
    XCTAssertEqual(bridge.requests.last?["exitNode"] as? String, "n1")
    XCTAssertEqual(bridge.requests.last?["op"] as? String, "configure")
    XCTAssertTrue(model.running)
    XCTAssertEqual(model.peers.count, 2)
    XCTAssertTrue(model.message?.contains("denied") == true)
    bridge.response = #"{"state":"Running"}"#
    await model.refresh()
    XCTAssertNotNil(model.message)
    bridge.response = #"{"ping":"23 ms"}"#
    model.ping("n1")
    await model.operation?.value
    XCTAssertEqual(bridge.requests.last?["peer"] as? String, "n1")
    XCTAssertEqual(model.latencies["n1"], "23 ms")
    bridge.response = #"{"state":"Running","peers":null,"ips":null}"#
    await model.refresh()
    XCTAssertTrue(model.running)
    XCTAssertTrue(model.peers.isEmpty)
    XCTAssertTrue(model.latencies.isEmpty)
    bridge.response = #"{"state":"Stopped"}"#
    await model.refresh()
    XCTAssertTrue(model.peers.isEmpty)
    XCTAssertTrue(model.latencies.isEmpty)
  }

  @MainActor
  func testExpiredExitCanBeClearedWithoutClaimingConnectivity() async throws {
    let suite: String = UUID().uuidString
    let store: UserDefaults = try XCTUnwrap(UserDefaults(suiteName: suite))
    defer { store.removePersistentDomain(forName: suite) }
    let bridge: TailTestBridge = TailTestBridge()
    let model: NativeTailscaleModel = bridge.model(store)
    model.draft.exitNode = "expired"
    bridge.response = #"{"state":"Starting"}"#
    model.connect()
    await model.operation?.value
    XCTAssertEqual(model.refreshInterval, 2)
    bridge.response = #"{"state":"Running","error":"所选退出节点已不可用"}"#
    await model.refresh()
    XCTAssertTrue(model.enabled)
    XCTAssertTrue(model.canConfigure)
    XCTAssertFalse(model.running)
    XCTAssertEqual(model.status.state, "Starting")
    XCTAssertEqual(model.draft.exitNode, "expired")
    model.draft.exitNode = ""
    bridge.response = #"{"state":"Running","peers":[{"id":"new","exit":true}]}"#
    model.configure()
    await model.operation?.value
    XCTAssertTrue(model.running)
    XCTAssertNil(model.message)
    XCTAssertEqual(model.refreshInterval, 25)
    XCTAssertEqual(model.peers.first?.id, "new")
    XCTAssertEqual(bridge.requests.last?["exitNode"] as? String, "")
    bridge.response = #"{"state":"Off"}"#
    model.disconnect()
    await model.operation?.value
    XCTAssertFalse(model.enabled)
    bridge.response = #"{"state":"Running","error":"节点设置失效"}"#
    model.connect()
    await model.operation?.value
    XCTAssertTrue(model.enabled)
    XCTAssertFalse(model.running)
    bridge.response = #"{"state":"Off"}"#
    model.disconnect()
    await model.operation?.value
    XCTAssertFalse(model.enabled)
  }

  @MainActor
  func testIsolationIgnoresCredentialsAndReconnectPreferences() async throws {
    let suite: String = UUID().uuidString
    let store: UserDefaults = try XCTUnwrap(UserDefaults(suiteName: suite))
    defer { store.removePersistentDomain(forName: suite) }
    let bridge: TailTestBridge = TailTestBridge()
    let actual: NativeTailscaleModel = bridge.model(store)
    bridge.response = #"{"state":"Running"}"#
    actual.setAutomatic(true)
    actual.connect()
    await actual.operation?.value
    let isolated: NativeTailscaleModel = NativeTailscaleModel(defaults: store, isUITest: true) { _ in
      XCTFail("测试模式不应访问 Tailscale 桥。")
      return "{}"
    }
    isolated.restore()
    isolated.connect()
    isolated.setAutomatic(false)
    isolated.share(port: 3425, gatewayReady: true)
    isolated.logout()
    await isolated.refresh()
    await isolated.operation?.value
    XCTAssertNil(isolated.operation)
    XCTAssertFalse(isolated.automatic)
    XCTAssertFalse(isolated.enabled)
    XCTAssertTrue(bridge.model(store).automatic)
  }

  @MainActor
  func testAuthKeyIsTransientAndErrorDoesNotLeakIt() async throws {
    let suite: String = UUID().uuidString
    let store: UserDefaults = try XCTUnwrap(UserDefaults(suiteName: suite))
    defer { store.removePersistentDomain(forName: suite) }
    let bridge: TailTestBridge = TailTestBridge()
    let model: NativeTailscaleModel = bridge.model(store)
    let sample: String = UUID().uuidString
    bridge.response = "{\"error\":\"invalid \(sample)\",\"state\":\"Running\"}"
    model.connect(authKey: sample)
    await model.operation?.value
    XCTAssertEqual(bridge.requests.last?["authKey"] as? String, sample)
    XCTAssertFalse(model.running)
    XCTAssertFalse(try XCTUnwrap(model.message).contains(sample))
    bridge.response = #"{"state":"Running"}"#
    model.connect(authKey: sample)
    await model.operation?.value
    await model.refresh()
    XCTAssertNil(bridge.requests.last?["authKey"])
    let data: Data = try PropertyListSerialization.data(fromPropertyList: store.persistentDomain(forName: suite) ?? [:], format: .binary, options: 0)
    XCTAssertNil(data.range(of: Data(sample.utf8)))
  }
}

@MainActor
private final class TailTestBridge {
  var requests: [[String: Any]] = []
  var response: String = "{}"
  var onStatus: (() -> Void)?

  func model(_ store: UserDefaults) -> NativeTailscaleModel {
    NativeTailscaleModel(defaults: store, isUITest: false) { command in
      let request: [String: Any] = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(command.utf8)) as? [String: Any])
      self.requests.append(request)
      if request["op"] as? String == "status", let callback: () -> Void = self.onStatus {
        callback()
        return #"{"state":"Running","authURL":"https://old.example.org"}"#
      }
      return self.response
    }
  }
}
