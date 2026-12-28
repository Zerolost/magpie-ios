import Foundation
import XCTest
@testable import Magpie

final class NativeShortcutTests: XCTestCase {
  private let target = NativeRequestTarget.local(nil)
  private let key = "fixture-only"
  private let manual = #"{"groups":[{"id":"team","routing":"manual","members":["p/a","p/b"],"pick":"p/a","picked":"p/a"}]}"#

  private func decode(_ text: String) throws -> [NativeShortcutGroup] {
    try NativeShortcutGroup.decode(Data(text.utf8), excluding: key)
  }

  private func preset(_ action: NativeShortcutPreset.Action, for target: NativeRequestTarget = .local(nil)) throws -> NativeShortcutPreset {
    NativeShortcutPreset(id: UUID(), instance: target.id, endpoint: try NativeShortcutPreset.binding(target), group: "team", action: action)
  }

  func testEmptyPolicyAndLockBoundaries() throws {
    var policy = NativeShortcutPolicy()
    XCTAssertTrue(policy.allowLocked)
    XCTAssertNoThrow(try policy.check(unlocked: false, write: false))
    XCTAssertThrowsError(try policy.check(unlocked: false, write: true))
    XCTAssertThrowsError(try policy.resolve(UUID(), kind: .pick, target: target, unlocked: true))
    policy.allowLocked = false
    XCTAssertThrowsError(try policy.check(unlocked: false, write: false))
    XCTAssertNoThrow(try policy.check(unlocked: true, write: false))
  }

  func testGrantsCannotBeReassigned() throws {
    let connection = NativeConnection(name: "Example", endpoint: "https://example.invalid/site")
    let remote = NativeRequestTarget.remote(connection)
    let grant = try preset(.pick("p/a"), for: remote)
    var policy = NativeShortcutPolicy(presets: [grant])
    XCTAssertEqual(try policy.resolve(grant.id, kind: .pick, target: remote, unlocked: true), grant)
    XCTAssertThrowsError(try policy.resolve(grant.id, kind: .pick, target: remote, unlocked: false))
    XCTAssertThrowsError(try policy.resolve(grant.id, kind: .power, target: remote, unlocked: true))
    XCTAssertThrowsError(try policy.resolve(grant.id, kind: .pick, target: target, unlocked: true))
    var changed = connection
    changed.endpoint += "/other"
    XCTAssertThrowsError(try policy.resolve(grant.id, kind: .pick, target: .remote(changed), unlocked: true))
    changed = connection
    changed.id = UUID()
    XCTAssertThrowsError(try policy.resolve(grant.id, kind: .pick, target: .remote(changed), unlocked: true))
    policy.presets.append(grant)
    XCTAssertThrowsError(try policy.resolve(grant.id, kind: .pick, target: remote, unlocked: true))
    policy.presets = [try preset(.pick("p/a"), for: remote)]
    XCTAssertThrowsError(try policy.resolve(grant.id, kind: .pick, target: remote, unlocked: true))
    let data = try JSONEncoder().encode(policy)
    XCTAssertFalse(String(decoding: data, as: UTF8.self).contains("example.invalid"))
    XCTAssertEqual(try JSONDecoder().decode(NativeShortcutPolicy.self, from: data), policy)
  }

  func testGroupChangesAndConfirmation() throws {
    let groups = try decode(manual)
    let grant = try preset(.pick("p/b"))
    XCTAssertNoThrow(try grant.validate(groups, excluding: key))
    XCTAssertThrowsError(try grant.validate(groups, excluding: key, applied: true))
    XCTAssertNoThrow(try preset(.pick("p/a")).validate(groups, excluding: key, applied: true))
    XCTAssertThrowsError(try preset(.pick("p/other")).validate(groups, excluding: key))
    let automatic = try decode(manual.replacingOccurrences(of: "manual", with: "rotate"))
    XCTAssertThrowsError(try grant.validate(automatic, excluding: key))
    XCTAssertNoThrow(try preset(.power(true)).validate(automatic, excluding: key, applied: true))
    XCTAssertThrowsError(try preset(.power(false)).validate(automatic, excluding: key, applied: true))
    let off = try decode(#"{"groups":[{"id":"team","members":[],"disabled":true}]}"#)
    XCTAssertNoThrow(try preset(.power(false)).validate(off, excluding: key, applied: true))
    XCTAssertThrowsError(try grant.validate([], excluding: key))
  }

  func testHiddenDuplicateAndSensitiveRows() throws {
    XCTAssertThrowsError(try decode(#"{"groups":[{"id":"g","members":[]},{"id":"g","members":[]}]}"#))
    XCTAssertTrue(try decode(#"{"groups":[{"id":"g","members":[],"auto":true},{"id":"h","members":[],"hidden":true}]}"#).isEmpty)
    let groups = try decode(manual.replacingOccurrences(of: "p/b", with: "p/fixture-only"))
    XCTAssertEqual(groups.first?.choices(excluding: key), ["p/a"])
  }

  func testFixedPathsPayloadsAndRedirectRejection() throws {
    let base = try XCTUnwrap(URL(string: "https://example.invalid/root"))
    let transport = NativeShortcutTransport(client: try NativeRequestClient(base: base, key: key))
    defer { transport.session.invalidateAndCancel() }
    let list = try transport.request(cookie: "fixture", preset: nil)
    XCTAssertEqual(list.httpMethod, "GET")
    XCTAssertEqual(list.url?.path, "/root/api/groups")
    let pick = try transport.request(cookie: "fixture", preset: preset(.pick("p/b")))
    XCTAssertEqual(pick.httpMethod, "POST")
    XCTAssertEqual(pick.url?.path, "/root/api/groups/pick")
    let body = try JSONDecoder().decode([String: String].self, from: XCTUnwrap(pick.httpBody))
    XCTAssertEqual(body, ["id": "team", "pick": "p/b"])
    let power = try transport.request(cookie: "fixture", preset: preset(.power(false)))
    XCTAssertEqual(power.httpMethod, "POST")
    XCTAssertEqual(power.url?.path, "/root/api/groups/switch")
    let object = try JSONSerialization.jsonObject(with: XCTUnwrap(power.httpBody)) as? [String: Any]
    XCTAssertEqual(object?.count, 2)
    XCTAssertEqual(object?["on"] as? Bool, false)
    XCTAssertEqual(object?["id"] as? String, "team")
    let redirect = try XCTUnwrap(HTTPURLResponse(url: XCTUnwrap(pick.url), statusCode: 307, httpVersion: nil, headerFields: nil))
    XCTAssertThrowsError(try NativeShortcutTransport.check(redirect, request: pick))
    let other = try XCTUnwrap(HTTPURLResponse(url: base, statusCode: 200, httpVersion: nil, headerFields: ["Content-Type": "application/json"]))
    XCTAssertThrowsError(try NativeShortcutTransport.check(other, request: pick))
  }

  func testReportsNeverFallBackToTotals() throws {
    let now = Date()
    let counts = NativeRequestStatistics.Counts(calls: 7, errors: 2, lastErrorAt: now)
    let stats = NativeRequestStatistics(updatedAt: now, total: .init(calls: 999), instances: ["local": counts])
    let text = try NativeShortcutReport.usage.text(id: "local", snapshot: nil, statistics: stats)
    XCTAssertTrue(text.contains("7 次"))
    let failures = try NativeShortcutReport.failures.text(id: "local", snapshot: nil, statistics: stats)
    XCTAssertTrue(failures.contains("失败 2 次"))
    XCTAssertTrue(failures.contains("最近失败"))
    XCTAssertThrowsError(try NativeShortcutReport.usage.text(id: "other", snapshot: nil, statistics: stats))
    XCTAssertThrowsError(try NativeShortcutReport.status.text(id: "local", snapshot: nil, statistics: stats))
  }
}
