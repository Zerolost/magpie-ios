import AppIntents
import Foundation

enum NativeShortcutReport {
  case status, usage, failures

  func text(id: String, snapshot: NativeWidgetSnapshot?, statistics: NativeRequestStatistics?) throws -> String {
    if self == .status {
      guard let snapshot, let row = snapshot.rows.first(where: { $0.id == id }) else {
        throw NativeShortcutFailure("没有此实例的状态快照，请打开 Magpie 检查连接。")
      }
      return "\(row.label) · \(row.status) · 快照 \(snapshot.updatedAt.formatted())"
    }
    guard let statistics, let counts = statistics.instances[id] else {
      throw NativeShortcutFailure("没有此实例今天的请求统计，请在 Magpie 刷新请求记录。")
    }
    let stamp = "统计更新于 \(statistics.updatedAt.formatted())"
    switch self {
    case .failures:
      let last = counts.lastErrorAt.map { " · 最近失败 \($0.formatted())" } ?? ""
      return "今日记录中失败 \(counts.errors) 次\(last) · \(stamp)"
    default:
      let cost = counts.costUSD.map { String(format: "%.4f USD", $0) } ?? "费用未知"
      return "今日记录 \(counts.calls) 次请求 · 输入 \(counts.input) / 输出 \(counts.output) token · \(cost) · \(stamp)"
    }
  }

  @MainActor
  func read(_ id: String) async throws -> String {
    _ = try NativeShortcutRuntime.target(id)
    try NativeShortcutRuntime.policy(id).check(unlocked: NativeShortcutRuntime.unlocked, write: false)
    if self == .status {
      return try text(id: id, snapshot: NativeWidgetSnapshot.read(), statistics: nil)
    }
    let stats = await NativeRequestStatistics.read()
    _ = try NativeShortcutRuntime.target(id)
    try NativeShortcutRuntime.policy(id).check(unlocked: NativeShortcutRuntime.unlocked, write: false)
    return try text(id: id, snapshot: nil, statistics: stats)
  }
}

struct NativeShortcutInstance: AppEntity {
  static var typeDisplayRepresentation: TypeDisplayRepresentation = "Magpie 实例"
  static var defaultQuery = NativeShortcutInstanceQuery()
  let id: String
  let label: String
  var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(label)") }

  @MainActor
  static func available() throws -> [Self] {
    let rows = NativeWidgetSnapshot.read()?.rows ?? []
    return try NativeShortcutRuntime.targets().enumerated().map { index, target in
      let label = rows.first { $0.id == target.id }?.label ?? (index == 0 ? "本机" : "实例 \(index)")
      let suffix = target.id == "local" ? "" : " · \(target.id.prefix(6))"
      return Self(id: target.id, label: label + suffix)
    }
  }
}

struct NativeShortcutInstanceQuery: EntityQuery {
  func entities(for identifiers: [String]) async throws -> [NativeShortcutInstance] {
    try await suggestedEntities().filter { identifiers.contains($0.id) }
  }

  func suggestedEntities() async throws -> [NativeShortcutInstance] {
    try await NativeShortcutInstance.available()
  }
}

struct NativeShortcutStatusIntent: AppIntent {
  static var title: LocalizedStringResource = "查询 Magpie 实例状态"
  static var authenticationPolicy: IntentAuthenticationPolicy = .alwaysAllowed
  @Parameter(title: "实例") var instance: NativeShortcutInstance
  static var parameterSummary: some ParameterSummary { Summary("查询 \(\.$instance) 的状态快照") }

  func perform() async throws -> some IntentResult & ReturnsValue<String> {
    let text = try await NativeShortcutReport.status.read(instance.id)
    return .result(value: text)
  }
}

struct NativeShortcutUsageIntent: AppIntent {
  static var title: LocalizedStringResource = "查询 Magpie 今日用量"
  static var authenticationPolicy: IntentAuthenticationPolicy = .alwaysAllowed
  @Parameter(title: "实例") var instance: NativeShortcutInstance
  static var parameterSummary: some ParameterSummary { Summary("查询 \(\.$instance) 的今日用量") }

  func perform() async throws -> some IntentResult & ReturnsValue<String> {
    let text = try await NativeShortcutReport.usage.read(instance.id)
    return .result(value: text)
  }
}

struct NativeShortcutFailuresIntent: AppIntent {
  static var title: LocalizedStringResource = "查询 Magpie 近期失败"
  static var authenticationPolicy: IntentAuthenticationPolicy = .alwaysAllowed
  @Parameter(title: "实例") var instance: NativeShortcutInstance
  static var parameterSummary: some ParameterSummary { Summary("查询 \(\.$instance) 的今日失败次数和最近失败时间") }

  func perform() async throws -> some IntentResult & ReturnsValue<String> {
    let text = try await NativeShortcutReport.failures.read(instance.id)
    return .result(value: text)
  }
}

private struct NativeShortcutOption {
  let id: String
  let title: String

  @MainActor
  static func list(_ kind: NativeShortcutPreset.Kind) throws -> [Self] {
    let instances = try NativeShortcutInstance.available()
    return try NativeShortcutRuntime.presets(kind).compactMap { preset in
      guard let label = instances.first(where: { $0.id == preset.instance })?.label else { return nil }
      let title = NativeShortcutRuntime.unlocked ? "\(label) · \(preset.title)" : "解锁后查看路由预设"
      return Self(id: preset.id.uuidString, title: title)
    }
  }
}

struct NativeShortcutMemberPreset: AppEntity {
  static var typeDisplayRepresentation: TypeDisplayRepresentation = "已授权的成员预设"
  static var defaultQuery = NativeShortcutMemberQuery()
  let id: String
  let title: String
  var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(title)") }
}

struct NativeShortcutMemberQuery: EntityQuery {
  func entities(for identifiers: [String]) async throws -> [NativeShortcutMemberPreset] {
    try await suggestedEntities().filter { identifiers.contains($0.id) }
  }

  func suggestedEntities() async throws -> [NativeShortcutMemberPreset] {
    try await NativeShortcutOption.list(.pick).map { NativeShortcutMemberPreset(id: $0.id, title: $0.title) }
  }
}

struct NativeShortcutPowerPreset: AppEntity {
  static var typeDisplayRepresentation: TypeDisplayRepresentation = "已授权的启停预设"
  static var defaultQuery = NativeShortcutPowerQuery()
  let id: String
  let title: String
  var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(title)") }
}

struct NativeShortcutPowerQuery: EntityQuery {
  func entities(for identifiers: [String]) async throws -> [NativeShortcutPowerPreset] {
    try await suggestedEntities().filter { identifiers.contains($0.id) }
  }

  func suggestedEntities() async throws -> [NativeShortcutPowerPreset] {
    try await NativeShortcutOption.list(.power).map { NativeShortcutPowerPreset(id: $0.id, title: $0.title) }
  }
}

struct NativeShortcutPickIntent: AppIntent {
  static var title: LocalizedStringResource = "选择 Magpie 手动路由组成员"
  static var description = IntentDescription("请先在 Magpie 的连接 → 快捷指令中授权具体实例、组和成员。")
  static var authenticationPolicy: IntentAuthenticationPolicy = .alwaysAllowed
  @Parameter(title: "成员预设") var preset: NativeShortcutMemberPreset
  static var parameterSummary: some ParameterSummary { Summary("按 \(\.$preset) 选择手动路由组成员") }

  func perform() async throws -> some IntentResult & ReturnsValue<String> {
    let text = try await NativeShortcutRuntime.run(preset.id, kind: .pick)
    return .result(value: text)
  }
}

struct NativeShortcutPowerIntent: AppIntent {
  static var title: LocalizedStringResource = "启停 Magpie 指定路由组"
  static var description = IntentDescription("请先在 Magpie 的连接 → 快捷指令中为指定组分别授权启用或停用。")
  static var authenticationPolicy: IntentAuthenticationPolicy = .alwaysAllowed
  @Parameter(title: "启停预设") var preset: NativeShortcutPowerPreset
  static var parameterSummary: some ParameterSummary { Summary("按 \(\.$preset) 启用或停用路由组") }

  func perform() async throws -> some IntentResult & ReturnsValue<String> {
    let text = try await NativeShortcutRuntime.run(preset.id, kind: .power)
    return .result(value: text)
  }
}
