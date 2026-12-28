import Foundation
import WidgetKit

actor NativeRequestHistory {
  private var lastReload: Date = .distantPast
  private var pendingReload: Task<Void, Never>?

  static func reloadDelay(after last: Date, now: Date) -> TimeInterval {
    min(300, max(0, 300 - now.timeIntervalSince(last)))
  }

  private func reloadWidgets() {
    guard pendingReload == nil else { return }
    let delay = Self.reloadDelay(after: lastReload, now: Date())
    if delay == 0 {
      lastReload = Date()
      WidgetCenter.shared.reloadAllTimelines()
    } else {
      pendingReload = Task {
        try? await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
        pendingReload = nil
        reloadWidgets()
      }
    }
  }

  struct Snapshot: Sendable {
    let entries: [NativeRequestEntry]
    let statistics: NativeRequestStatistics
    let shared: Bool
  }

  private struct Archive: Codable, Equatable {
    var clearedAt: [String: Date] = [:]
    var entries: [NativeRequestEntry] = []
  }

  static let shared = NativeRequestHistory()
  static let lifetime: TimeInterval = 30 * 86400
  static let capacity = 3000
  static let perInstance = 1000
  private let sizeLimit = 8 * 1024 * 1024
  private let file: URL
  private let statsFile: URL?
  private var archive: Archive?
  private var published: NativeRequestStatistics?

  init(directory: URL? = nil, statisticsURL: URL? = NativeRequestStatistics.sharedURL) {
    let base = directory ?? URL.applicationSupportDirectory.appendingPathComponent("Magpie", isDirectory: true)
    file = base.appendingPathComponent("RequestHistory", isDirectory: true).appendingPathComponent("v1.plist")
    statsFile = statisticsURL
  }

  func update(instances: Set<String>, adding batch: [NativeRequestEntry] = [], clearing instance: String? = nil,
              now: Date = Date()) throws -> Snapshot {
    try Task.checkCancellation()
    if archive == nil {
      do {
        let source = try FileHandle(forReadingFrom: file)
        defer { try? source.close() }
        guard let data = try source.read(upToCount: sizeLimit + 1), data.count <= sizeLimit else {
          throw CocoaError(.fileReadCorruptFile)
        }
        archive = try PropertyListDecoder().decode(Archive.self, from: data)
      } catch CocoaError.fileNoSuchFile, CocoaError.fileReadNoSuchFile {
        archive = Archive()
      }
    }
    guard var next = archive else { throw CocoaError(.fileReadCorruptFile) }
    let cutoff = now.addingTimeInterval(-Self.lifetime)
    next.clearedAt = next.clearedAt.filter { instances.contains($0.key) && $0.value >= cutoff }
    if let instance, instances.contains(instance) { next.clearedAt[instance] = now }
    var records: [String: NativeRequestEntry] = [:]
    for row in next.entries + batch {
      guard instances.contains(row.instance), row.instance != instance, row.time >= cutoff, row.time <= now,
            row.time > (next.clearedAt[row.instance] ?? .distantPast) else { continue }
      if let previous = records[row.id], previous.state.finished, !row.state.finished || (!previous.summary && row.summary) {
        continue
      }
      records[row.id] = row
    }
    var counts: [String: Int] = [:]
    let merged = records.values.sorted { $0.time == $1.time ? $0.id < $1.id : $0.time > $1.time }
    next.entries = []
    for row in merged where counts[row.instance, default: 0] < Self.perInstance {
      next.entries.append(row)
      counts[row.instance, default: 0] += 1
      if next.entries.count == Self.capacity { break }
    }
    if next != archive {
      var directory = file.deletingLastPathComponent()
      try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
      var values = URLResourceValues()
      values.isExcludedFromBackup = true
      try directory.setResourceValues(values)
      let data = try PropertyListEncoder().encode(next)
      guard data.count <= sizeLimit else { throw CocoaError(.fileWriteOutOfSpace) }
      try Task.checkCancellation()
      try data.write(to: file, options: [.atomic, .completeFileProtection])
      archive = next
    }
    let statistics = NativeRequestStatistics(entries: next.entries, now: now)
    if let statsFile, published?.total != statistics.total || published?.instances != statistics.instances ||
        published.map({ !Calendar.current.isDate($0.updatedAt, inSameDayAs: now) }) == true {
      do {
        let data = try PropertyListEncoder().encode(statistics)
        try data.write(to: statsFile, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        published = statistics
        if statsFile == NativeRequestStatistics.sharedURL { reloadWidgets() }
      } catch {
        published = nil
      }
    }
    return Snapshot(entries: next.entries, statistics: published ?? statistics, shared: published != nil)
  }
}

private extension NativeRequestStatistics {
  init(entries: [NativeRequestEntry], now: Date) {
    let calendar = Calendar.current
    let today = calendar.startOfDay(for: now)
    var total = Counts()
    var instances: [String: Counts] = [:]
    for row in entries where row.time >= today && row.state.finished {
      let bucket = calendar.component(.hour, from: row.time) / 4
      total.add(row, bucket: bucket)
      instances[row.instance, default: Counts()].add(row, bucket: bucket)
    }
    self.init(updatedAt: now, total: total, instances: instances)
  }
}

private extension NativeRequestStatistics.Counts {
  mutating func add(_ row: NativeRequestEntry, bucket: Int) {
    if calls == 0 {
      costUSD = row.costUSD
    } else if let current = costUSD, let cost = row.costUSD {
      costUSD = current + cost
    } else {
      costUSD = nil
    }
    if lastErrorAt == nil && row.failed { lastErrorAt = row.time }
    buckets[bucket] += 1
    calls += 1
    errors += row.failed ? 1 : 0
    input += row.input
    output += row.output
    retries += row.retries
    fallbacks += row.fallbacks
    if latestAt == nil { latestAt = row.time }
  }
}
