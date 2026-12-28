import Foundation

struct NativeRequestStatistics: Codable, Equatable, Sendable {
  struct Counts: Codable, Equatable, Sendable {
    var calls: Int = 0
    var errors: Int = 0
    var input: Int = 0
    var output: Int = 0
    var retries: Int = 0
    var fallbacks: Int = 0
    var latestAt: Date?
    var costUSD: Double? = nil
    var lastErrorAt: Date? = nil
    var buckets: [Int] = Array(repeating: 0, count: 6)
  }

  let updatedAt: Date
  let total: Counts
  let instances: [String: Counts]

  static var sharedURL: URL? {
    FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: "group.com.magpie.client")?
      .appendingPathComponent("request-statistics-v1.plist")
  }

  static func read() async -> NativeRequestStatistics? {
    guard let url = sharedURL else { return nil }
    return read(from: url, now: Date())
  }

  static func read(from url: URL, now: Date) -> NativeRequestStatistics? {
    guard let file = try? FileHandle(forReadingFrom: url) else { return nil }
    defer { try? file.close() }
    guard let data = try? file.read(upToCount: 512 * 1024),
          let value = try? PropertyListDecoder().decode(Self.self, from: data),
          Calendar.current.isDate(value.updatedAt, inSameDayAs: now) else { return nil }
    return value
  }
}
