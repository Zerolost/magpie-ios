import Foundation

struct NativeWidgetSnapshot: Codable, Equatable, Sendable {
  struct Row: Codable, Identifiable, Equatable, Sendable {
    let id: String
    let label: String
    let status: String
    let online: Bool?
  }

  let updatedAt: Date
  let rows: [Row]
  let selected: String?
  static let aliasKey = "widget.aliases"
  static let scopeKey = "widget.scope"

  static var url: URL? {
    FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: "group.com.magpie.client")?
      .appendingPathComponent("widget-instances-v1.plist")
  }

  static func read() -> Self? {
    guard let url else { return nil }
    return load(url)
  }

  static func load(_ url: URL) -> Self? {
    guard let file = try? FileHandle(forReadingFrom: url) else { return nil }
    defer { try? file.close() }
    guard let data = try? file.read(upToCount: 256 * 1024),
          let value = try? PropertyListDecoder().decode(Self.self, from: data),
          value.rows.count <= 256, Set(value.rows.map(\.id)).count == value.rows.count,
          value.rows.allSatisfy({ ($0.id == "local" || UUID(uuidString: $0.id) != nil) && $0.label.count <= 32 && $0.status.count <= 32 }) else { return nil }
    return value
  }

  static func label(_ name: String, number: Int, aliases: Bool) -> String {
    let fallback = "实例 \(number)"
    guard aliases, !name.isEmpty, name.count <= 32,
          name.rangeOfCharacter(from: .controlCharacters) == nil,
          name.rangeOfCharacter(from: CharacterSet(charactersIn: ":/@?=#\\")) == nil,
          name.range(of: #"(?i)\b(sk-|bearer|token|api[_-]?key)|\d+\.\d+\.\d+\.\d+|[A-Za-z0-9_-]{22,}"#, options: .regularExpression) == nil else { return fallback }
    return name
  }
}
