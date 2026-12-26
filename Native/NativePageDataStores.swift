import Foundation
import WebKit

@MainActor
final class NativePageDataStores {
  private let persistentRemote: Bool
  private var temporary: [UUID: WKWebsiteDataStore] = [:]

  init(persistentRemote: Bool = true) {
    self.persistentRemote = persistentRemote
  }

  func store(for id: UUID?) -> WKWebsiteDataStore {
    guard let id else { return .default() }
    let store: WKWebsiteDataStore
    if #available(iOS 17.0, *), persistentRemote {
      store = WKWebsiteDataStore(forIdentifier: id)
    } else if let existing: WKWebsiteDataStore = temporary[id] {
      store = existing
    } else {
      store = .nonPersistent()
      temporary[id] = store
    }
    NativeTailProxy.attach(store)
    return store
  }

  func owns(_ store: WKWebsiteDataStore, for id: UUID?) -> Bool {
    guard let id else { return store === WKWebsiteDataStore.default() }
    if #available(iOS 17.0, *), persistentRemote {
      return store.identifier == id
    }
    return temporary[id] === store
  }

  func removeTemporaryStore(for id: UUID) {
    if persistentRemote {
      NativeTailProxy.detach(identifier: id)
    }
    if let store: WKWebsiteDataStore = temporary.removeValue(forKey: id) {
      NativeTailProxy.detach(store)
    }
  }
}
