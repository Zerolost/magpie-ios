import SwiftUI

struct FingerprintRecord: Codable, Identifiable {
  let id: UUID
  let time: Date
  let target: String
  let format: FingerprintFormat
  let version: String
  let result: FingerprintResult
}

@MainActor
final class NativeFingerprintStore: ObservableObject {
  @Published var models: [FingerprintModel] = []
  @Published var bank: FingerprintBank?
  @Published var selected: String = ""
  @Published var format: FingerprintFormat = .chat
  @Published var count: Int = 3
  @Published var stream: Bool = true
  @Published var states: [String] = []
  @Published var history: [FingerprintRecord] = []
  @Published var result: FingerprintRecord?
  @Published var issue: String?
  @Published var operation: String = ""
  @Published var notice: String?
  private var task: Task<Void, Never>?
  private var generation: UUID = UUID()
  private let cache: URL?

  var busy: Bool { !operation.isEmpty }
  var ready: Bool { !busy && bank != nil && models.contains { $0.id == selected } }

  init(isolated: Bool = false) {
    cache = isolated ? nil : FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first?.appendingPathComponent("MagpieFingerprint/history.json")
    if let cache, let data: Data = try? Data(contentsOf: cache), data.count <= 1024 * 1024,
       let saved: [FingerprintRecord] = try? JSONDecoder().decode([FingerprintRecord].self, from: data) {
      history = Array(saved.prefix(20))
    }
  }

  private func save(_ rows: [FingerprintRecord]) {
    guard let cache else { history = rows; return }
    do {
      if rows.isEmpty {
        if FileManager.default.fileExists(atPath: cache.path) { try FileManager.default.removeItem(at: cache) }
      } else {
        try FileManager.default.createDirectory(at: cache.deletingLastPathComponent(), withIntermediateDirectories: true)
        let data: Data = try JSONEncoder().encode(rows)
        try data.write(to: cache, options: [.atomic, .completeFileProtection])
        var url: URL = cache
        var values: URLResourceValues = URLResourceValues()
        values.isExcludedFromBackup = true
        try url.setResourceValues(values)
      }
      history = rows
    } catch {
      issue = "本机历史记录写入失败。"
    }
  }

  func clear() {
    save([])
    if history.isEmpty { result = nil }
  }

  func choose(_ item: FingerprintModel) {
    selected = item.id
    format = item.format
    result = nil
  }

  func cancel() {
    generation = UUID()
    task?.cancel()
    task = nil
    operation = ""
    states = []
  }

  func start(_ action: String, url: URL?) {
    guard !busy, action != "detect" || ready else { return }
    guard let url else { issue = FingerprintIssue(code: "offline").errorDescription; return }
    issue = nil
    notice = nil
    operation = action
    let mark: UUID = UUID()
    generation = mark
    let plan: FingerprintCommand = FingerprintCommand(action: action, model: selected, format: format, count: count, stream: stream)
    if action == "detect" {
      result = nil
      states = Array(repeating: "queued", count: count)
    }
    task = Task {
      defer {
        if generation == mark {
          states = []
          operation = ""
          task = nil
        }
      }
      let steps: [String] = action == "refresh" ? ["status", "models"] : [action]
      for step: String in steps {
        do {
          let command: FingerprintCommand = step == "detect" ? plan : FingerprintCommand(action: step)
          let event: FingerprintEvent = try await NativeFingerprintClient.perform(command, local: url) { [weak self] index, state in
            if let self, self.generation == mark, self.states.indices.contains(index) { self.states[index] = state }
          }
          guard mark == generation, !Task.isCancelled else { return }
          if let info: FingerprintBank = event.bank {
            if step == "update" { notice = bank?.builtAt == info.builtAt ? "已是最新版本" : "参考库已更新" }
            bank = info
          } else if event.missing == true { bank = nil }
          if let list: [FingerprintModel] = event.models {
            models = list
            if !list.contains(where: { $0.id == selected }) { selected = "" }
          }
          if let value: FingerprintResult = event.result, let version: String = event.bank?.builtAt {
            let row: FingerprintRecord = FingerprintRecord(id: UUID(), time: Date(), target: NativeRequestEntry.safeModel(plan.model, excluding: ""), format: plan.format, version: version, result: value)
            result = row
            save(Array(([row] + history).prefix(20)))
          }
        } catch {
          guard generation == mark, !Task.isCancelled else { return }
          if step == "status" { bank = nil }
          if step == "models" { models = []; selected = "" }
          issue = (error as? FingerprintIssue)?.errorDescription ?? NativeRequestError.describe(error)
        }
      }
    }
  }
}
