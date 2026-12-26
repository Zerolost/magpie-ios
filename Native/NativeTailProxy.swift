import CryptoKit
import Foundation
import Network
import WebKit

@MainActor
enum NativeTailProxy {
  static func update(_ response: String) {
    if #available(iOS 17.0, *) { Routes.update(response) }
  }

  static func attach(_ store: WKWebsiteDataStore) {
    if #available(iOS 17.0, *), !store.isPersistent || store.identifier != nil {
      Routes.attach(store)
    }
  }

  static func detach(_ store: WKWebsiteDataStore) {
    if #available(iOS 17.0, *) { Routes.detach(store) }
  }

  static func detach(identifier: UUID) {
    if #available(iOS 17.0, *) {
      for store: WKWebsiteDataStore in Routes.stores.allObjects where store.identifier == identifier {
        Routes.detach(store)
      }
    }
  }

  @available(iOS 17.0, *)
  @MainActor
  private enum Routes {
    private struct Reply: Decodable {
      let state: String
      let proxy: Endpoint?
      let error: String?
    }

    private struct Endpoint: Decodable {
      let port: UInt16
      let username: String
      let password: String

      var identity: SHA256.Digest? {
        guard port >= 1024, username != password, Self.valid(username), Self.valid(password) else { return nil }
        return SHA256.hash(data: Data("\(port):\(username):\(password)".utf8))
      }

      func configuration() -> ProxyConfiguration? {
        guard let port: NWEndpoint.Port = NWEndpoint.Port(rawValue: port) else { return nil }
        let address: NWEndpoint = .hostPort(host: .ipv4(.loopback), port: port)
        var proxy: ProxyConfiguration = ProxyConfiguration(socksv5Proxy: address)
        proxy.allowFailover = false
        proxy.applyCredential(username: username, password: password)
        return proxy
      }

      private static func valid(_ value: String) -> Bool {
        value.utf8.count == 64 && value.utf8.allSatisfy { (48...57).contains($0) || (97...102).contains($0) }
      }
    }

    static let stores: NSHashTable<WKWebsiteDataStore> = NSHashTable(options: [.weakMemory, .objectPointerPersonality])
    private static var identity: SHA256.Digest?
    private static var current: ProxyConfiguration?

    static func update(_ response: String) {
      guard let reply: Reply = try? JSONDecoder().decode(Reply.self, from: Data(response.utf8)),
            !reply.state.isEmpty else { return }
      if reply.proxy == nil, reply.error?.isEmpty == false, ["Running", "Starting"].contains(reply.state) { return }
      let next: Endpoint? = reply.state == "Running" ? reply.proxy : nil
      let nextIdentity: SHA256.Digest? = next?.identity
      guard nextIdentity != identity else { return }
      let prior: ProxyConfiguration? = current
      current = nextIdentity == nil ? nil : next?.configuration()
      identity = current == nil ? nil : nextIdentity
      for store: WKWebsiteDataStore in stores.allObjects {
        replace(prior, with: current, on: store)
      }
    }

    static func attach(_ store: WKWebsiteDataStore) {
      guard !stores.contains(store) else { return }
      stores.add(store)
      replace(nil, with: current, on: store)
    }

    static func detach(_ store: WKWebsiteDataStore) {
      guard stores.contains(store) else { return }
      stores.remove(store)
      replace(current, with: nil, on: store)
    }

    private static func replace(_ prior: ProxyConfiguration?, with next: ProxyConfiguration?, on store: WKWebsiteDataStore) {
      guard prior != nil || next != nil else { return }
      var configurations: [ProxyConfiguration] = store.proxyConfigurations
      if let prior {
        configurations.removeAll { $0._nw === prior._nw }
      }
      if let next {
        configurations.insert(next, at: 0)
      } else if configurations.count == store.proxyConfigurations.count {
        return
      }
      store.proxyConfigurations = configurations
    }
  }
}
