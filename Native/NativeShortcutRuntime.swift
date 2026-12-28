import UIKit

@MainActor
enum NativeShortcutRuntime {
  private static weak var host: NativeHostModel?
  private static var running: Set<String> = []
  private static let storageError = NativeShortcutFailure("无法读写快捷指令授权，请解锁并检查本机存储。")

  static func attach(_ model: NativeHostModel) {
    if !model.isUITest { host = model }
  }

  static var unlocked: Bool { UIApplication.shared.isProtectedDataAvailable }

  private static var root: URL {
    get throws {
      guard ProcessInfo.processInfo.environment["MAGPIE_UI_TEST"] == nil,
            ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] == nil else {
        throw NativeConnectionError.testMode
      }
      guard let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first else {
        throw storageError
      }
      return base.appendingPathComponent("Magpie", isDirectory: true)
    }
  }

  static func targets() throws -> [NativeRequestTarget] {
    let saved = NativeConnectionRepository(rootURL: try root).load()
    let url = host?.localState == .running ? host?.localURL : nil
    return [.local(url)] + saved.map(NativeRequestTarget.remote)
  }

  static func target(_ id: String) throws -> NativeRequestTarget {
    let matches = try targets().filter { $0.id == id }
    guard matches.count == 1, let target = matches.first else { throw NativeConnectionError.missingConnection }
    return target
  }

  private static func file(_ id: String) throws -> URL {
    guard id == "local" || UUID(uuidString: id)?.uuidString == id else { throw NativeShortcutFailure.denied }
    return try root.deletingLastPathComponent().appendingPathComponent("MagpieShortcutGrants", isDirectory: true)
      .appendingPathComponent(id + ".plist")
  }

  static func policy(_ id: String) throws -> NativeShortcutPolicy {
    let url = try file(id)
    do {
      return try PropertyListDecoder().decode(NativeShortcutPolicy.self, from: Data(contentsOf: url))
    } catch CocoaError.fileReadNoSuchFile {
      return NativeShortcutPolicy()
    } catch {
      throw storageError
    }
  }

  static func save(_ next: NativeShortcutPolicy, replacing previous: NativeShortcutPolicy, instance: String) throws {
    guard unlocked else { throw NativeShortcutFailure.locked }
    let current = try target(instance)
    guard try policy(instance) == previous else { throw NativeShortcutFailure.changed }
    for preset in next.presets where !previous.presets.contains(preset) {
      _ = try next.resolve(preset.id, kind: preset.action.kind, target: current, unlocked: unlocked)
    }
    let url = try file(instance)
    do {
      var directory = url.deletingLastPathComponent()
      try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
      var values = URLResourceValues()
      values.isExcludedFromBackup = true
      try directory.setResourceValues(values)
      let data = try PropertyListEncoder().encode(next)
      try data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    } catch {
      throw storageError
    }
  }

  static func revoke(_ id: UUID) throws {
    let instance = id.uuidString
    let previous = try policy(instance)
    guard !previous.presets.isEmpty else { return }
    try save(NativeShortcutPolicy(allowLocked: previous.allowLocked), replacing: previous, instance: instance)
  }

  private static func client(_ target: NativeRequestTarget) throws -> NativeRequestClient {
    guard unlocked else { throw NativeShortcutFailure.credential }
    switch target {
    case .local(let url):
      guard let url, NativeLocalWeb.matches(base: url, target: url),
            var parts = URLComponents(url: url, resolvingAgainstBaseURL: false),
            let key = parts.queryItems?.first(where: { $0.name == "k" })?.value else { throw NativeRequestError.offline }
      parts.query = nil
      parts.fragment = nil
      guard let base = parts.url else { throw NativeRequestError.invalid }
      return try NativeRequestClient(base: base, key: key)
    case .remote(let connection):
      guard let key = NativeCredentialVault().read(for: connection.id, kind: .webUI) else { throw NativeRequestError.key }
      return try NativeRequestClient(base: NativeEndpointPolicy.validatedBaseURL(connection.endpoint), key: key)
    }
  }

  struct Choice: Identifiable {
    let id: String
    let members: [String]
  }

  static func choices(_ instance: String, binding: Data) async throws -> [Choice] {
    let current = try target(instance)
    guard try NativeShortcutPreset.binding(current) == binding else { throw NativeShortcutFailure.changed }
    let connection = try client(current)
    let transport = NativeShortcutTransport(client: connection)
    defer { transport.session.invalidateAndCancel() }
    let cookie = try await transport.signIn()
    let groups = try await transport.groups(cookie: cookie)
    try Task.checkCancellation()
    return groups.map { Choice(id: $0.id, members: $0.choices(excluding: connection.key)) }
  }

  static func presets(_ kind: NativeShortcutPreset.Kind) throws -> [NativeShortcutPreset] {
    var result: [NativeShortcutPreset] = []
    for target in try targets() {
      let policy = try policy(target.id)
      let endpoint = try NativeShortcutPreset.binding(target)
      result += policy.presets.filter { $0.action.kind == kind && $0.instance == target.id && $0.endpoint == endpoint }
    }
    return result
  }

  static func run(_ id: String, kind: NativeShortcutPreset.Kind) async throws -> String {
    do {
      let matches = try presets(kind).filter { $0.id.uuidString == id }
      guard matches.count == 1, let preset = matches.first else { throw NativeShortcutFailure.denied }
      let instance = preset.instance
      guard running.insert(instance).inserted else { throw NativeShortcutFailure("该实例正在执行路由操作，请稍后检查。") }
      defer { running.remove(instance) }
      let clock = ContinuousClock()
      let start = clock.now
      @MainActor func authorize() throws -> NativeRequestClient {
        try Task.checkCancellation()
        guard start.duration(to: clock.now) < .seconds(15) else { throw NativeShortcutFailure("操作已过期，未提交更改。") }
        let current = try target(instance)
        let confirmed = try policy(instance).resolve(preset.id, kind: kind, target: current, unlocked: unlocked)
        guard confirmed == preset else { throw NativeShortcutFailure.denied }
        return try client(current)
      }
      let original = try authorize()
      let transport = NativeShortcutTransport(client: original)
      defer { transport.session.invalidateAndCancel() }
      let cookie = try await transport.signIn()
      @MainActor func recheck() throws {
        let updated = try authorize()
        guard original.base == updated.base, original.key == updated.key else { throw NativeShortcutFailure.changed }
      }
      try recheck()
      let groups = try await transport.groups(cookie: cookie)
      try preset.validate(groups, excluding: original.key)
      try recheck()
      _ = try await transport.groups(cookie: cookie, applying: preset)
      return "已确认 · \(preset.title)"
    } catch {
      throw NativeShortcutFailure(NativeShortcutFailure.describe(error))
    }
  }
}
