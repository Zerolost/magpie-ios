import CryptoKit
import Foundation

struct NativeShortcutFailure: LocalizedError {
  let message: String
  var errorDescription: String? { message }

  init(_ message: String) { self.message = message }

  static let denied = Self("预设未授权或已撤销，请在连接页重新授权并选择预设。")
  static let changed = Self("实例、路由组或成员已变更，请刷新并重新授权。")
  static let locked = Self("此实例未允许锁屏执行，请解锁后重新运行。")
  static let credential = Self("没有可在锁屏使用的受限凭据，请解锁后重新运行。未排队执行。")
  static let unknown = Self("无法确认是否已更改，请先检查路由组状态。未自动重试。")

  static func describe(_ error: Error) -> String {
    if let issue = error as? Self { return issue.message }
    if let issue = error as? NativeConnectionError { return issue.localizedDescription }
    return NativeRequestError.describe(error)
  }
}

struct NativeShortcutGroup: Decodable, Identifiable, Sendable {
  let id: String
  let members: [String]
  let routing: String?
  let auto, hidden, disabled: Bool?
  let pick, picked: String?

  static func decode(_ data: Data, excluding key: String) throws -> [Self] {
    struct Response: Decodable { let groups: [NativeShortcutGroup] }
    let groups = try JSONDecoder().decode(Response.self, from: data).groups
    guard Set(groups.map(\.id)).count == groups.count else { throw NativeShortcutFailure.changed }
    return groups.filter { group in
      group.auto != true && group.hidden != true &&
        group.id.range(of: "^[a-z0-9][a-z0-9.-]*\\z", options: .regularExpression) != nil &&
        NativeRequestEntry.safeModel(group.id, excluding: key) == group.id
    }
  }

  func choices(excluding key: String) -> [String] {
    guard routing == "manual", Set(members).count == members.count else { return [] }
    return members.filter { member in
      member.contains("/") && !member.hasSuffix("/") &&
        NativeRequestEntry.safeModel(member, excluding: key) != "未公开模型"
    }
  }
}

struct NativeShortcutPreset: Codable, Identifiable, Equatable, Sendable {
  enum Kind: Sendable { case pick, power }
  enum Action: Codable, Equatable, Sendable {
    case pick(String)
    case power(Bool)

    var kind: Kind {
      switch self {
      case .pick: return .pick
      case .power: return .power
      }
    }
  }

  let id: UUID
  let instance: String
  let endpoint: Data
  let group: String
  let action: Action

  static func binding(_ target: NativeRequestTarget) throws -> Data {
    switch target {
    case .local: return Data("local".utf8)
    case .remote(let connection):
      let url = try NativeEndpointPolicy.validatedBaseURL(connection.endpoint)
      return Data(SHA256.hash(data: Data(url.absoluteString.utf8)))
    }
  }

  var title: String {
    switch action {
    case .pick(let member): return "\(group) → \(member)"
    case .power(let on): return "\(on ? "启用" : "停用") \(group)"
    }
  }

  func validate(_ groups: [NativeShortcutGroup], excluding key: String, applied: Bool = false) throws {
    guard let row = groups.first(where: { $0.id == group }), row.auto != true, row.hidden != true else {
      throw NativeShortcutFailure.changed
    }
    switch action {
    case .pick(let member):
      guard row.choices(excluding: key).contains(member) else { throw NativeShortcutFailure.changed }
      if applied, (row.picked ?? row.pick) != member { throw NativeShortcutFailure.unknown }
    case .power(let on):
      if applied, (row.disabled ?? false) == on { throw NativeShortcutFailure.unknown }
    }
  }
}

struct NativeShortcutPolicy: Codable, Equatable {
  var allowLocked = true
  var presets: [NativeShortcutPreset] = []

  func check(unlocked: Bool, write: Bool) throws {
    if !unlocked && !allowLocked { throw NativeShortcutFailure.locked }
    if !unlocked && write { throw NativeShortcutFailure.credential }
  }

  func resolve(_ id: UUID, kind: NativeShortcutPreset.Kind, target: NativeRequestTarget, unlocked: Bool) throws -> NativeShortcutPreset {
    try check(unlocked: unlocked, write: true)
    let matches = presets.filter { $0.id == id }
    guard matches.count == 1, let preset = matches.first, preset.action.kind == kind,
          preset.instance == target.id, preset.endpoint == (try NativeShortcutPreset.binding(target)) else {
      throw NativeShortcutFailure.denied
    }
    return preset
  }
}
