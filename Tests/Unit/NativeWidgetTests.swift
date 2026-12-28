import XCTest
@testable import Magpie

final class NativeWidgetTests: XCTestCase {
  func testAliasesAreOptInAndNeverContainEndpoints() {
    XCTAssertEqual(NativeWidgetSnapshot.label("工作", number: 4, aliases: false), "实例 4")
    XCTAssertEqual(NativeWidgetSnapshot.label("工作", number: 4, aliases: true), "工作")
    for name in ["", "https://example.org", "192.168.0.1", "personal@example.org", "token=abc", String(repeating: "A", count: 70), "非法\n换行"] {
      XCTAssertEqual(NativeWidgetSnapshot.label(name, number: 2, aliases: true), "实例 2")
    }
  }

  func testSnapshotRejectsInvalidAndDuplicateInstances() throws {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: url) }
    let row = NativeWidgetSnapshot.Row(id: "local", label: "本机", status: "运行中", online: true)
    let invalid = NativeWidgetSnapshot.Row(id: "https://example.org", label: "工作", status: "未知", online: nil)
    for list in [[row], [row, row], [invalid]] {
      let value = NativeWidgetSnapshot(updatedAt: Date(timeIntervalSince1970: 1700000000), rows: list, selected: nil)
      try PropertyListEncoder().encode(value).write(to: url)
      XCTAssertEqual(NativeWidgetSnapshot.load(url), list == [row] ? value : nil)
    }
    try Data(repeating: 1, count: 270000).write(to: url)
    XCTAssertNil(NativeWidgetSnapshot.load(url))
  }

  func testPreviousDayDoesNotBecomeToday() throws {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: url) }
    let now = Date()
    let value = NativeRequestStatistics(updatedAt: now, total: .init(calls: 7), instances: [:])
    try PropertyListEncoder().encode(value).write(to: url)
    XCTAssertEqual(NativeRequestStatistics.read(from: url, now: now)?.total.calls, 7)
    XCTAssertNil(NativeRequestStatistics.read(from: url, now: now.addingTimeInterval(2 * 86400)))
  }
}
