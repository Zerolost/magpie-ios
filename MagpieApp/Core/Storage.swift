import Foundation
#if canImport(Security)
import Security
#endif
#if !canImport(Security)
public typealias OSStatus = Int32
#endif

public final class KeychainStore {
    public static let shared = KeychainStore()
    private let service: String
    private var fallback: [String: String] = [:]
    private let lock = NSLock()

    public init(service: String = "com.magpie.gateway") {
        self.service = service
    }

    public func set(_ value: String, forKey key: String) throws {
        #if canImport(Security)
        let data = Data(value.utf8)
        let query: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: key]
        let attributes: [String: Any] = [kSecValueData as String: data]
        let status = SecItemUpdate(query as CFDictionary, attributes as CFDictionary)
        if status == errSecItemNotFound {
            var item = query
            item[kSecValueData as String] = data
            let addStatus = SecItemAdd(item as CFDictionary, nil)
            guard addStatus == errSecSuccess else { throw KeychainError.status(addStatus) }
        } else if status != errSecSuccess {
            throw KeychainError.status(status)
        }
        #else
        lock.lock(); fallback[key] = value; lock.unlock()
        #endif
    }

    public func get(_ key: String) throws -> String? {
        #if canImport(Security)
        let query: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: key, kSecReturnData as String: true, kSecMatchLimit as String: kSecMatchLimitOne]
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecItemNotFound { return nil }
        guard status == errSecSuccess else { throw KeychainError.status(status) }
        guard let data = result as? Data else { return nil }
        return String(data: data, encoding: .utf8)
        #else
        lock.lock(); defer { lock.unlock() }
        return fallback[key]
        #endif
    }

    public func remove(_ key: String) throws {
        #if canImport(Security)
        let query: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: key]
        let status = SecItemDelete(query as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else { throw KeychainError.status(status) }
        #else
        lock.lock(); fallback.removeValue(forKey: key); lock.unlock()
        #endif
    }
}

public enum KeychainError: Error {
    case status(OSStatus)
}

public final class JSONStore {
    public let directory: URL
    private let encoder: JSONEncoder
    private let decoder: JSONDecoder
    private let queue = DispatchQueue(label: "com.magpie.json-store")

    public init(directory: URL? = nil) {
        self.directory = directory ?? FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("Magpie", isDirectory: true)
        self.encoder = JSONEncoder()
        self.decoder = JSONDecoder()
        self.encoder.dateEncodingStrategy = .iso8601
        self.decoder.dateDecodingStrategy = .iso8601
    }

    public func save<T: Encodable>(_ value: T, named name: String) throws {
        try queue.sync {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            let data = try encoder.encode(value)
            try data.write(to: fileURL(named: name), options: .atomic)
        }
    }

    public func load<T: Decodable>(_ type: T.Type, named name: String) throws -> T? {
        try queue.sync {
            let url = fileURL(named: name)
            guard FileManager.default.fileExists(atPath: url.path) else { return nil }
            return try decoder.decode(type, from: Data(contentsOf: url))
        }
    }

    public func remove(named name: String) throws {
        try queue.sync {
            let url = fileURL(named: name)
            if FileManager.default.fileExists(atPath: url.path) { try FileManager.default.removeItem(at: url) }
        }
    }

    private func fileURL(named name: String) -> URL {
        let safe = name.replacingOccurrences(of: "/", with: "_")
        return directory.appendingPathComponent(safe).appendingPathExtension("json")
    }
}
