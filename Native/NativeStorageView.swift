import SwiftUI

struct NativeStorageSnapshot: Decodable {
  struct Usage: Decodable {
    let bytes: Int64
    let files: Int
    let error: String?
  }

  struct Plugin: Decodable, Identifiable {
    let id: String
    let name: String
    let installed: Bool
    let enabled: Bool
    let bytes: Int64
    let files: Int
    let error: String?
  }

  let version: Int
  let cache: Usage
  let plugins: [Plugin]
  let error: String?
}

private enum NativeStorageTarget: Equatable {
  case cache
  case plugin(String, String)

  var title: String {
    switch self {
    case .cache: return "清理 Magpie 缓存"
    case .plugin(_, let name): return "清理「\(name)」的数据"
    }
  }

  var message: String {
    switch self {
    case .cache: return "下次使用时会按需重新获取缓存。账号、设置和插件数据会保留。"
    case .plugin: return "将删除这个插件在本机保存的数据，包括已下载的参考资料。此操作无法撤销。插件仍会保留。"
    }
  }
}

private actor NativeStorageClient {
  static let shared = NativeStorageClient()

  func snapshot(clearing target: NativeStorageTarget?) throws -> NativeStorageSnapshot {
    let raw: UnsafeMutablePointer<CChar>?
    switch target {
    case nil: raw = MagpieStorageUsage()
    case .cache: raw = MagpieClearStorage("cache", "")
    case .plugin(let id, _): raw = id.withCString { MagpieClearStorage("plugin", $0) }
    }
    guard let raw else { throw CocoaError(.fileReadUnknown) }
    defer { MagpieFree(raw) }
    let snapshot = try JSONDecoder().decode(NativeStorageSnapshot.self, from: Data(bytes: raw, count: strlen(raw)))
    guard snapshot.version == 1 else { throw CocoaError(.coderReadCorrupt) }
    return snapshot
  }
}

struct NativeStorageView: View {
  let available: Bool
  @State private var snapshot: NativeStorageSnapshot?
  @State private var busy = false
  @State private var feedback: String?
  @State private var pending: NativeStorageTarget?

  var body: some View {
    List {
      if !available {
        Text("本机服务运行后可查看存储用量。")
          .listRowBackground(NativePalette.card)
      } else {
        if busy {
          ProgressView("正在读取或更新存储用量…")
            .listRowBackground(NativePalette.card)
        }
        if let message: String = feedback {
          Text(message)
            .accessibilityIdentifier("magpie.storage.status")
            .listRowBackground(NativePalette.card)
        }
        if let snapshot {
          Section("Magpie 缓存") {
            row("Magpie 缓存", bytes: snapshot.cache.bytes, files: snapshot.cache.files, error: snapshot.cache.error, target: .cache)
          }
          Section {
            if snapshot.plugins.isEmpty && snapshot.error == nil {
              Text("没有可管理的本机插件数据。")
                .listRowBackground(NativePalette.card)
            }
            ForEach(snapshot.plugins) { plugin in
              row(plugin.name, bytes: plugin.bytes, files: plugin.files, error: plugin.error, target: .plugin(plugin.id, plugin.name), state: plugin.installed ? (plugin.enabled ? nil : "已停用") : "已卸载")
            }
          } header: { Text("各插件的数据") }
        }
      }
    }
    .listStyle(.insetGrouped)
    .magpiePage()
    .magpieMotion(value: busy)
    .navigationTitle("缓存与插件数据")
    .toolbar {
      ToolbarItem(placement: .navigationBarTrailing) {
        Button { Task { await update() } } label: {
          Label("刷新用量", systemImage: "arrow.clockwise")
            .magpieToolbarEntrance(pair: .trailingReload, page: .detail(.storage))
        }
          .disabled(!available || busy)
      }
    }
    .task(id: available) { if available { await update() } }
    .alert(pending?.title ?? "清理数据", isPresented: Binding(get: { pending != nil }, set: { if !$0 { pending = nil } }), presenting: pending) { target in
      Button("清理", role: .destructive) { Task { await update(clearing: target) } }
      Button("取消", role: .cancel) { }
    } message: { target in Text(target.message) }
  }

  private func row(_ name: String, bytes: Int64, files: Int, error: String?, target: NativeStorageTarget, state: String? = nil) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      Text(verbatim: name).font(.headline)
      if let state { Text(state).font(.caption).foregroundStyle(.secondary) }
      if let error, !error.isEmpty {
        Text(error).font(.footnote)
      } else {
        Text("\(ByteCountFormatter.string(fromByteCount: bytes, countStyle: .file)) · \(files) 个文件")
          .font(.subheadline).foregroundStyle(.secondary)
      }
      Button(target.title, role: .destructive) { pending = target }
        .buttonStyle(.borderless)
        .disabled(busy || error != nil || files == 0)
    }
    .listRowBackground(NativePalette.card)
  }

  @MainActor private func update(clearing target: NativeStorageTarget? = nil) async {
    guard available, !busy else { return }
    busy = true
    defer { busy = false }
    do {
      let result = try await NativeStorageClient.shared.snapshot(clearing: target)
      snapshot = result
      feedback = result.error ?? (target == nil ? nil : "清理完成，用量已更新。")
    } catch {
      snapshot = nil
      feedback = "无法读取存储用量，请刷新重试。"
    }
  }
}
