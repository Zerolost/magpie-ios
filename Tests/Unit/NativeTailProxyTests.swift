import Foundation
import Network
import WebKit
import XCTest
@testable import Magpie

@MainActor
final class NativeTailProxyTests: XCTestCase {
  private let off: String = #"{"state":"Off"}"#

  private func status(_ port: Int, state: String = "Running") -> String {
    let username: String = String(repeating: "a", count: 64)
    let password: String = String(repeating: "b", count: 64)
    return #"{"state":"\#(state)","proxy":{"port":\#(port),"username":"\#(username)","password":"\#(password)"}}"#
  }

  func testExistingAndNewRemoteStoresFollowConnectionOnly() throws {
    NativeTailProxy.update(off)
    defer { NativeTailProxy.update(off) }
    let stores: NativePageDataStores = NativePageDataStores(persistentRemote: false)
    let first: UUID = UUID()
    let remote: WKWebsiteDataStore = stores.store(for: first)
    let local: WKWebsiteDataStore = stores.store(for: nil)
    guard #available(iOS 17.0, *) else {
      NativeTailProxy.update(status(54000))
      XCTAssertTrue(stores.store(for: first) === remote)
      XCTAssertTrue(stores.store(for: nil) === local)
      return
    }
    let original: [ObjectIdentifier] = local.proxyConfigurations.map { ObjectIdentifier($0._nw) }
    let unrelated: WKWebsiteDataStore = .nonPersistent()
    let config: WKWebViewConfiguration = WKWebViewConfiguration()
    config.websiteDataStore = remote
    let web: WKWebView = WKWebView(frame: .zero, configuration: config)
    NativeTailProxy.update(status(54000))
    let initial: ProxyConfiguration = try XCTUnwrap(web.configuration.websiteDataStore.proxyConfigurations.first)
    XCTAssertFalse(initial.allowFailover)
    let other: WKWebsiteDataStore = stores.store(for: UUID())
    XCTAssertEqual(other.proxyConfigurations.count, 1)
    XCTAssertTrue(stores.store(for: first) === remote)
    NativeTailProxy.update(status(54000))
    XCTAssertTrue(remote.proxyConfigurations.first?._nw === initial._nw)
    NativeTailProxy.update(status(54001))
    XCTAssertEqual(remote.proxyConfigurations.count, 1)
    XCTAssertFalse(remote.proxyConfigurations.first?._nw === initial._nw)
    XCTAssertTrue(unrelated.proxyConfigurations.isEmpty)
    XCTAssertEqual(local.proxyConfigurations.map { ObjectIdentifier($0._nw) }, original)
    stores.removeTemporaryStore(for: first)
    XCTAssertTrue(remote.proxyConfigurations.isEmpty)
    NativeTailProxy.update(off)
    XCTAssertTrue(other.proxyConfigurations.isEmpty)
    NativeTailProxy.update(status(54002))
    XCTAssertTrue(remote.proxyConfigurations.isEmpty)
    XCTAssertEqual(stores.store(for: first).proxyConfigurations.count, 1)
    XCTAssertEqual(other.proxyConfigurations.count, 1)
  }

  func testPersistentStoreKeepsOtherConfigurationsOnDisconnect() throws {
    guard #available(iOS 17.0, *) else { throw XCTSkip("需要 iOS 17 的 WebKit 代理接口") }
    NativeTailProxy.update(off)
    let id: UUID = UUID()
    defer {
      NativeTailProxy.update(off)
      WKWebsiteDataStore.remove(forIdentifier: id) { _ in }
    }
    let stores: NativePageDataStores = NativePageDataStores()
    let remote: WKWebsiteDataStore = stores.store(for: id)
    let existing: ProxyConfiguration = ProxyConfiguration(socksv5Proxy: .hostPort(host: .ipv4(.loopback), port: 55001))
    let added: ProxyConfiguration = ProxyConfiguration(socksv5Proxy: .hostPort(host: .ipv4(.loopback), port: 55002))
    remote.proxyConfigurations = [existing]
    NativeTailProxy.update(status(54000))
    XCTAssertEqual(remote.proxyConfigurations.count, 2)
    remote.proxyConfigurations.append(added)
    NativeTailProxy.update(status(54001))
    NativeTailProxy.update(status(54001, state: "Stopped"))
    XCTAssertEqual(remote.proxyConfigurations.map { ObjectIdentifier($0._nw) }, [ObjectIdentifier(existing._nw), ObjectIdentifier(added._nw)])
    NativeTailProxy.update(status(54000))
    remote.proxyConfigurations = [added]
    NativeTailProxy.update(off)
    XCTAssertEqual(remote.proxyConfigurations.count, 1)
    XCTAssertTrue(remote.proxyConfigurations.first?._nw === added._nw)
    NativeTailProxy.update(status(54003))
    XCTAssertEqual(remote.proxyConfigurations.count, 2)
    stores.removeTemporaryStore(for: id)
    NativeTailProxy.update(status(54004))
    XCTAssertEqual(remote.proxyConfigurations.count, 1)
    XCTAssertTrue(remote.proxyConfigurations.first?._nw === added._nw)
  }

  func testInvalidEndpointAndInactiveNodeNeverInstall() throws {
    guard #available(iOS 17.0, *) else { throw XCTSkip("需要 iOS 17 的 WebKit 代理接口") }
    NativeTailProxy.update(off)
    defer { NativeTailProxy.update(off) }
    let remote: WKWebsiteDataStore = NativePageDataStores().store(for: UUID())
    for raw: String in [status(0), status(80), status(65536), status(54000, state: "NeedsLogin"), "{",
                       #"{"state":"Running","proxy":{"port":54000,"username":"x","password":"y"}}"#] {
      NativeTailProxy.update(raw)
      XCTAssertTrue(remote.proxyConfigurations.isEmpty)
    }
  }
}
