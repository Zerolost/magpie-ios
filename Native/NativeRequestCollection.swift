import SwiftUI

enum NativeRequestTarget: Hashable, Identifiable, Sendable {
  case local(URL?)
  case remote(NativeConnection)

  var id: String {
    switch self {
    case .local: return "local"
    case .remote(let connection): return connection.id.uuidString
    }
  }

  var name: String {
    switch self {
    case .local: return "本机"
    case .remote(let connection): return connection.name
    }
  }

  @MainActor
  static func all(_ model: NativeHostModel) -> [Self] {
    [.local(model.localState == .running ? model.localURL : nil)] + model.remoteConnections.map(Self.remote)
  }
}

@MainActor
struct NativeRequestCollectionModifier: ViewModifier {
  @ObservedObject var model: NativeHostModel
  @StateObject private var collection = NativeRequestCollection()
  @Environment(\.scenePhase) private var phase

  func body(content: Content) -> some View {
    let active = !model.isUITest && phase == .active && model.appActivity == .foreground
    let targets = active ? NativeRequestTarget.all(model) : []
    content
      .environmentObject(collection)
      .magpieOnChange(of: targets, initial: true) { _, next in collection.configure(next) }
      .onReceive(NotificationCenter.default.publisher(for: .NSCalendarDayChanged)) { _ in
        if active { collection.rollDay() }
      }
      .onDisappear { collection.configure([]) }
  }
}

@MainActor
final class NativeRequestCollection: ObservableObject {
  @Published private(set) var snapshot: NativeRequestHistory.Snapshot?
  @Published private(set) var issues: [String: String] = [:]
  @Published private(set) var checked: [String: Date] = [:]
  @Published private(set) var storageError: String?
  @Published private(set) var enabled = Set<String>()
  @Published private(set) var busy = false
  private let preference = "requestTimeline.foreground"
  private var targets: [NativeRequestTarget] = []
  private var work: Task<Void, Never>?
  private var timer: Task<Void, Never>?

  func configure(_ next: [NativeRequestTarget]) {
    work?.cancel()
    timer?.cancel()
    targets = next
    busy = false
    guard !next.isEmpty else { return }
    let ids = Set(next.map(\.id))
    issues = issues.filter { ids.contains($0.key) }
    checked = checked.filter { ids.contains($0.key) }
    enabled = ids.intersection(UserDefaults.standard.stringArray(forKey: preference) ?? [])
    run([], thenCollect: true)
  }

  func setEnabled(_ value: Bool, for id: String) {
    guard targets.contains(where: { $0.id == id }) else { return }
    if value { enabled.insert(id) } else { enabled.remove(id) }
    UserDefaults.standard.set(enabled.sorted(), forKey: preference)
    if value { refresh(id) } else { schedule() }
  }

  func refresh(_ scope: String?) {
    guard !busy, !targets.isEmpty else { return }
    run(targets.filter { scope == nil || scope == $0.id })
  }

  func rollDay() {
    guard !busy, !targets.isEmpty else { return }
    run([])
  }

  func clear(_ instance: String) {
    guard !busy, targets.contains(where: { $0.id == instance }) else { return }
    run([], clearing: instance)
  }

  private func schedule() {
    timer?.cancel()
    guard !enabled.isEmpty, !targets.isEmpty else { return }
    timer = Task { [weak self] in
      do { try await Task.sleep(nanoseconds: 30_000_000_000) } catch { return }
      guard let self, !Task.isCancelled, !self.busy else { return }
      self.run(self.targets.filter { self.enabled.contains($0.id) })
    }
  }

  private func run(_ selected: [NativeRequestTarget], clearing instance: String? = nil, thenCollect: Bool = false) {
    timer?.cancel()
    let ids = Set(targets.map(\.id))
    busy = true
    work = Task {
      var entries: [NativeRequestEntry] = []
      typealias Fetch = (String, NativeRequestClient.Report)
      await withTaskGroup(of: Fetch.self) { group in
        var iterator = selected.makeIterator()
        for _ in 0..<3 {
          guard let target = iterator.next() else { break }
          group.addTask { (target.id, await NativeRequestClient.fetch(target)) }
        }
        while let (id, report) = await group.next() {
          guard !Task.isCancelled else { return }
          entries += report.rows
          issues[id] = report.issue
          if report.issue == nil { checked[id] = Date() }
          if let target = iterator.next() {
            group.addTask { (target.id, await NativeRequestClient.fetch(target)) }
          }
        }
      }
      guard !Task.isCancelled else { return }
      do {
        let result = try await NativeRequestHistory.shared.update(instances: ids, adding: entries, clearing: instance)
        guard !Task.isCancelled else { return }
        snapshot = result
        storageError = result.shared ? nil : "共享统计无法写入，小组件可能未更新。"
      } catch {
        guard !Task.isCancelled else { return }
        storageError = "请求历史读写失败，请检查存储空间并重试。"
      }
      busy = false
      if thenCollect && !enabled.isEmpty {
        run(targets.filter { enabled.contains($0.id) })
      } else {
        schedule()
      }
    }
  }
}
