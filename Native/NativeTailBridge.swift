import Foundation

enum NativeTailBridge {
  private static let queue: DispatchQueue = DispatchQueue(label: "com.magpie.client.tailnet", qos: .utility)

  @MainActor
  static func call(_ command: String) async throws -> String {
    let response: String = try await withCheckedThrowingContinuation { (callback: CheckedContinuation<String, Error>) in
      queue.async {
        do {
          let files: FileManager = .default
          let base: URL = try files.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
          var root: URL = base.appendingPathComponent("PrivateNetwork", isDirectory: true)
          try files.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication, .posixPermissions: 0o700])
          var values: URLResourceValues = URLResourceValues()
          values.isExcludedFromBackup = true
          try root.setResourceValues(values)
          let value: String = try root.path.withCString { path in
            try command.withCString { payload in
              guard let result = MagpieTailCommand(path, payload) else { throw URLError(.cannotParseResponse) }
              defer { MagpieFree(result) }
              return String(cString: result)
            }
          }
          callback.resume(returning: value)
        } catch {
          callback.resume(throwing: error)
        }
      }
    }
    NativeTailProxy.update(response)
    return response
  }
}
