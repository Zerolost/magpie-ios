import AVFoundation
import Combine
import Darwin
import Foundation
import SwiftUI
import UIKit

struct NativeCoreStartFailure: Error {
  var message: String
}

@MainActor
final class NativeHostModel: ObservableObject {
  enum LocalState: Equatable {
    case stopped
    case starting
    case running
    case stopping
    case failed(String)

    var title: String {
      switch self {
      case .stopped:
        return "Local service stopped"
      case .starting:
        return "Starting local service"
      case .running:
        return "Local service running"
      case .stopping:
        return "Stopping local service"
      case .failed(let message):
        return message
      }
    }
  }

  enum AppActivity: Equatable {
    case foreground
    case background
  }

  @Published private(set) var localState: LocalState = .stopped
  @Published private(set) var localURL: URL?
  @Published private(set) var pageURL: URL?
  @Published private(set) var pageIsRemote = false
  @Published private(set) var pageDataStoreIdentifier: UUID?
  @Published private(set) var pageProgress: Double = 0
  @Published private(set) var pageMessage = "Starting local Magpie service."
  @Published private(set) var pageIsLoading = false
  @Published private(set) var pageReloadRevision = 0
  @Published private(set) var shareFileURL: URL?
  @Published private(set) var appActivity: AppActivity = .foreground
  @Published private(set) var remoteConnections: [NativeConnection]
  @Published private(set) var remoteStatuses: [UUID: NativeConnectionStatus] = [:]
  @Published private(set) var pendingImport: NativeImportPreview?
  @Published private(set) var pendingRemoteLink: NativeRemoteSignInPreview?
  @Published private(set) var pendingExternalURL: URL?
  @Published private(set) var selectedDocumentURL: URL?
  @Published private(set) var notice: String?
  @Published private(set) var isUITest: Bool

  private let credentialVault = NativeCredentialVault()
  private let repository: NativeConnectionRepository
  private let storageRoot: URL
  private let worker = DispatchQueue(label: "ai.usemagpie.ios.local-core", qos: .userInitiated)
  private var startGeneration = 0
  private var coreStartAttempted = false
  private var selectedDocumentHasAccess = false

  init() {
    let environment: [String: String] = ProcessInfo.processInfo.environment
    let testing: Bool = environment["MAGPIE_UI_TEST"] != nil
    isUITest = testing
    let fileManager: FileManager = FileManager.default
    let baseURL: URL
    if testing {
      baseURL = fileManager.temporaryDirectory
        .appendingPathComponent("MagpieUITest-\(ProcessInfo.processInfo.processIdentifier)", isDirectory: true)
    } else {
      let applicationSupport = fileManager.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
        ?? fileManager.temporaryDirectory
      baseURL = applicationSupport.appendingPathComponent("Magpie", isDirectory: true)
    }
    storageRoot = baseURL
    let connectionRepository: NativeConnectionRepository = NativeConnectionRepository(rootURL: baseURL)
    repository = connectionRepository
    remoteConnections = testing ? [] : connectionRepository.load()
  }

  var foregroundNotice: String? {
    guard appActivity == .background, localState == .running else { return nil }
    return "iOS may suspend the local service while Magpie is in the background. Use a remote instance for continuous availability."
  }

  var currentPageStatus: String {
    pageIsRemote ? "Remote Magpie Web UI" : localState.title
  }

  func startLocalIfNeeded() {
    guard localState == .stopped, !coreStartAttempted else { return }
    startLocal()
  }

  func startLocal() {
    guard localState == .stopped, !coreStartAttempted else {
      notice = "The local core can be started once per app process. Restart Magpie before starting it again."
      return
    }
    coreStartAttempted = true
    startGeneration += 1
    let generation = startGeneration
    let rootPath = storageRoot.path
    localState = .starting
    pageIsRemote = false
    pageDataStoreIdentifier = nil
    pageURL = nil
    pageMessage = "Starting the local Magpie service."
    pageIsLoading = true
    worker.async { [weak self] in
      let result = Self.startCore(rootPath: rootPath)
      Task { @MainActor [weak self] in
        guard let self else { return }
        guard generation == self.startGeneration else {
          if case .success = result {
            self.worker.async {
              MagpieStop()
            }
          }
          return
        }
        switch result {
        case .success(let url):
          self.localURL = url
          self.pageURL = url
          self.localState = .running
          self.pageMessage = "Loading the local Magpie interface."
        case .failure(let failure):
          self.localState = .failed(failure.message)
          self.pageMessage = failure.message
          self.pageIsLoading = false
        }
      }
    }
  }

  func stopLocal() {
    guard localState == .running || localState == .starting || isFailure else { return }
    startGeneration += 1
    let keepRemotePage = pageIsRemote
    localState = .stopping
    if !keepRemotePage {
      pageURL = nil
      pageIsLoading = false
    }
    localURL = nil
    worker.async { [weak self] in
      MagpieStop()
      Task { @MainActor [weak self] in
        guard let self else { return }
        self.localState = .stopped
        if !keepRemotePage {
          self.pageMessage = "Local service stopped. Restart the app before starting the core again."
        }
      }
    }
  }

  func updateActivity(_ phase: ScenePhase) {
    appActivity = phase == .active ? .foreground : .background
    if phase == .active, localState == .running, pageURL == nil, let localURL {
      pageURL = localURL
    }
  }

  func pageDidStart() {
    pageProgress = 0
    pageIsLoading = true
    pageMessage = "Loading Magpie."
  }

  func pageProgressDidChange(_ progress: Double) {
    pageProgress = min(max(progress, 0), 1)
  }

  func pageDidFinish() {
    pageProgress = 1
    pageIsLoading = false
    if !pageIsRemote, localState == .running {
      pageMessage = "Local Magpie interface loaded."
    } else if pageURL != nil {
      pageMessage = "Remote Magpie interface loaded."
    }
  }

  func pageDidFail(_ error: Error) {
    pageIsLoading = false
    pageProgress = 0
    pageMessage = "The Magpie page could not be loaded. Check the connection and try again."
  }

  func reloadPage() {
    guard pageURL != nil else { return }
    pageReloadRevision += 1
  }

  func setNotice(_ value: String) {
    notice = value
  }

  func shareDownloadedFile(_ url: URL) {
    shareFileURL = url
    selectedDocumentURL = url
  }

  func saveRemoteConnection(name: String, endpoint: String, webKey: String, gatewayKey: String) throws {
    guard !isUITest else { throw NativeConnectionError.testMode }
    let cleanName = name.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !cleanName.isEmpty else { throw NativeConnectionError.invalidName }
    var rawEndpoint = endpoint.trimmingCharacters(in: .whitespacesAndNewlines)
    var cleanWebKey = webKey.trimmingCharacters(in: .whitespacesAndNewlines)
    if let components = URLComponents(string: rawEndpoint), components.queryItems?.contains(where: { $0.name == "k" }) == true {
      let parsed = try NativeEndpointPolicy.parseRemoteSignInLink(rawEndpoint)
      if !cleanWebKey.isEmpty && cleanWebKey != parsed.webKey {
        throw NativeConnectionError.invalidURL
      }
      rawEndpoint = parsed.endpoint.absoluteString
      cleanWebKey = parsed.webKey
    }
    let baseURL = try NativeEndpointPolicy.validatedBaseURL(rawEndpoint)
    let encoded = baseURL.absoluteString
    let existing = remoteConnections.first { $0.endpoint == encoded && $0.name == cleanName }
    let record = NativeConnection(id: existing?.id ?? UUID(), name: cleanName, endpoint: encoded)
    let cleanGatewayKey = gatewayKey.trimmingCharacters(in: .whitespacesAndNewlines)
    if !cleanWebKey.isEmpty {
      guard NativeEndpointPolicy.isValidWebKey(cleanWebKey) else { throw NativeConnectionError.invalidURL }
      try credentialVault.write(cleanWebKey, for: record.id, kind: .webUI)
    }
    if !cleanGatewayKey.isEmpty {
      try credentialVault.write(cleanGatewayKey, for: record.id, kind: .gatewayAPI)
    }
    var updated = remoteConnections.filter { $0.id != record.id }
    updated.append(record)
    do {
      try repository.save(updated)
    } catch {
      if existing == nil {
        credentialVault.delete(for: record.id, kind: .webUI)
        credentialVault.delete(for: record.id, kind: .gatewayAPI)
      }
      throw NativeConnectionError.invalidResponse
    }
    remoteConnections = updated.sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
  }

  func removeRemoteConnection(_ connection: NativeConnection) {
    guard !isUITest else { return }
    let updated = remoteConnections.filter { $0.id != connection.id }
    do {
      try repository.save(updated)
      credentialVault.delete(for: connection.id, kind: .webUI)
      credentialVault.delete(for: connection.id, kind: .gatewayAPI)
      remoteStatuses[connection.id] = nil
      remoteConnections = updated
    } catch {
      notice = "The connection could not be removed."
    }
  }

  func checkRemoteConnection(_ connection: NativeConnection) {
    guard !isUITest else {
      remoteStatuses[connection.id] = .failed("Remote networking is disabled in UI test mode.")
      return
    }
    guard let endpoint = URL(string: connection.endpoint) else {
      remoteStatuses[connection.id] = .failed(NativeConnectionError.invalidURL.localizedDescription)
      return
    }
    guard let gatewayKey = credentialVault.read(for: connection.id, kind: .gatewayAPI), !gatewayKey.isEmpty else {
      remoteStatuses[connection.id] = .needsGatewayCredential
      return
    }
    remoteStatuses[connection.id] = .connecting
    Task { [weak self] in
      let result = await Self.performRemoteCheck(endpoint: endpoint, gatewayKey: gatewayKey)
      guard let self else { return }
      switch result {
      case .success(let remoteResult):
        self.remoteStatuses[connection.id] = .connected(modelCount: remoteResult.modelCount)
      case .failure(let error):
        self.remoteStatuses[connection.id] = .failed(error.localizedDescription)
      }
    }
  }

  func openRemote(_ connection: NativeConnection) {
    guard !isUITest, let endpoint = URL(string: connection.endpoint) else {
      notice = isUITest ? "Remote networking is disabled in UI test mode." : "This remote URL is invalid."
      return
    }
    guard let webKey = credentialVault.read(for: connection.id, kind: .webUI), !webKey.isEmpty else {
      notice = "No Web UI sign-in key is saved for this instance. Add its sign-in URL or Web UI key first."
      return
    }
    guard var components = URLComponents(url: endpoint, resolvingAgainstBaseURL: false) else {
      notice = "This remote URL is invalid."
      return
    }
    components.queryItems = [URLQueryItem(name: "k", value: webKey)]
    guard let url = components.url else {
      notice = "This remote URL is invalid."
      return
    }
    pageURL = url
    pageIsRemote = true
    pageDataStoreIdentifier = connection.id
    pageMessage = "Opening remote Magpie. The Web UI key is sent only to this saved origin."
    pageProgress = 0
    pageIsLoading = true
  }

  func handleIncomingURL(_ url: URL) {
    if url.scheme?.lowercased() == "magpie" {
      pendingImport = Self.makeImportPreview(from: url)
      return
    }
    if let components = URLComponents(url: url, resolvingAgainstBaseURL: false),
       components.queryItems?.contains(where: { $0.name == "k" }) == true {
      do {
        let parsed = try NativeEndpointPolicy.parseRemoteSignInLink(url.absoluteString)
        pendingRemoteLink = NativeRemoteSignInPreview(endpoint: parsed.endpoint, webKey: parsed.webKey)
      } catch {
        notice = "This sign-in URL is invalid or contains unsupported query parameters."
      }
      return
    }
    requestExternalURL(url)
  }

  func confirmRemoteSignInLink(_ preview: NativeRemoteSignInPreview) {
    pendingRemoteLink = nil
    do {
      try saveRemoteConnection(name: preview.host, endpoint: preview.endpoint.absoluteString, webKey: preview.webKey, gatewayKey: "")
      guard let connection = remoteConnections.first(where: { $0.endpoint == preview.endpoint.absoluteString }) else {
        notice = "The remote instance was not saved."
        return
      }
      openRemote(connection)
    } catch {
      notice = error.localizedDescription
    }
  }

  func cancelRemoteSignInLink() {
    pendingRemoteLink = nil
  }

  func confirmImport(_ preview: NativeImportPreview) {
    pendingImport = nil
    guard localState == .running, let localURL else {
      notice = "Start the local Magpie service before importing a link."
      return
    }
    let response: UnsafeMutablePointer<CChar>? = preview.source.absoluteString.withCString { (value: UnsafePointer<CChar>) in
      MagpieImportURL(UnsafeMutablePointer(mutating: value))
    }
    guard let response else {
      notice = "The import link could not be prepared."
      return
    }
    defer { MagpieFree(response) }
    let data: Data = Data(String(cString: response).utf8)
    guard let result: [String: Any] = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
          let path: String = result["url"] as? String,
          path.hasPrefix("/?view="),
          let destination: URL = URL(string: path, relativeTo: localURL)?.absoluteURL,
          destination.host == localURL.host,
          destination.port == localURL.port else {
      notice = "The import link could not be opened. Check its format."
      return
    }
    pageURL = destination
    pageIsRemote = false
    pageDataStoreIdentifier = nil
    pageReloadRevision += 1
    pageMessage = "Review the import in Magpie before saving it."
  }

  func cancelImport() {
    pendingImport = nil
  }

  func requestExternalURL(_ url: URL) {
    guard ["https", "http", "mailto", "tel"].contains(url.scheme?.lowercased() ?? "") else {
      notice = "This link type is not allowed."
      return
    }
    pendingExternalURL = url
  }

  func confirmExternalURL() {
    guard let url = pendingExternalURL else { return }
    pendingExternalURL = nil
    UIApplication.shared.open(url, options: [:])
  }

  func cancelExternalURL() {
    pendingExternalURL = nil
  }

  func selectDocument(_ result: Result<[URL], Error>) {
    switch result {
    case .success(let urls):
      selectedDocumentURL = urls.first
      if urls.count > 1 {
        notice = "Selected \(urls.count) documents. The first is ready to share. The Go bridge does not expose document import yet."
      } else if let url = urls.first {
        notice = "Selected \(url.lastPathComponent). It has not been copied or imported into Magpie."
      }
    case .failure:
      notice = "The document picker was cancelled or could not read the selection."
    }
  }

  func clearNotice() {
    notice = nil
  }

  private var isFailure: Bool {
    if case .failed = localState { return true }
    return false
  }

  nonisolated private static func startCore(rootPath: String) -> Result<URL, NativeCoreStartFailure> {
    do {
      try FileManager.default.createDirectory(atPath: rootPath, withIntermediateDirectories: true)
    } catch {
      return .failure(NativeCoreStartFailure(message: "Magpie could not prepare its private storage."))
    }
    let response: UnsafeMutablePointer<CChar>? = rootPath.withCString { path in
      MagpieStart(UnsafeMutablePointer(mutating: path))
    }
    guard let response else {
      return .failure(NativeCoreStartFailure(message: "The local Magpie core did not start."))
    }
    defer { MagpieFree(response) }
    let responseString = String(cString: response)
    guard let data = responseString.data(using: .utf8),
          let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
      return .failure(NativeCoreStartFailure(message: "The local Magpie core returned an invalid response."))
    }
    if let rawError = object["error"] as? String, !rawError.isEmpty {
      return .failure(NativeCoreStartFailure(message: "The local Magpie core could not start. Check the build and private storage settings."))
    }
    guard let rawURL = object["url"] as? String,
          let url = URL(string: rawURL),
          let components = URLComponents(url: url, resolvingAgainstBaseURL: false),
          components.scheme?.lowercased() == "http",
          let host = components.host?.lowercased(),
          ["127.0.0.1", "localhost", "::1", "[::1]"].contains(host),
          components.queryItems?.contains(where: { $0.name == "k" && !($0.value ?? "").isEmpty }) == true else {
      return .failure(NativeCoreStartFailure(message: "The local Magpie core returned an unsafe or incomplete local URL."))
    }
    return .success(url)
  }

  private static func performRemoteCheck(endpoint: URL, gatewayKey: String) async -> Result<NativeRemoteResult, NativeConnectionError> {
    var components = URLComponents(url: endpoint, resolvingAgainstBaseURL: false)
    let prefix = components?.path ?? ""
    components?.path = prefix + "/v1/models"
    guard let url = components?.url else { return .failure(.invalidURL) }
    var request = URLRequest(url: url, timeoutInterval: 12)
    request.httpMethod = "GET"
    request.setValue("Bearer \(gatewayKey)", forHTTPHeaderField: "Authorization")
    let session = URLSession(configuration: .ephemeral)
    defer { session.invalidateAndCancel() }
    do {
      let (data, response) = try await session.data(for: request)
      guard let http = response as? HTTPURLResponse else { return .failure(.invalidResponse) }
      guard (200..<300).contains(http.statusCode) else {
        return .failure(http.statusCode == 401 || http.statusCode == 403 ? .serverRejected : .network)
      }
      let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
      let models = object?["data"] as? [Any]
      return .success(NativeRemoteResult(modelCount: models?.count))
    } catch is CancellationError {
      return .failure(.network)
    } catch {
      return .failure(.network)
    }
  }

  private static func makeImportPreview(from url: URL) -> NativeImportPreview {
    guard let components = URLComponents(url: url, resolvingAgainstBaseURL: false),
          components.scheme?.lowercased() == "magpie" else {
      return NativeImportPreview(source: URL(string: "magpie://import")!, name: "Invalid link", endpoints: [], modelNames: [], containsCredential: false, rejection: "This is not a valid Magpie import link.")
    }
    let action = components.host?.lowercased() ?? components.path.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
    if ["plugin", "group", "rule", "instructions"].contains(action) {
      return NativeImportPreview(source: url, name: action.capitalized, endpoints: [], modelNames: [], containsCredential: false, rejection: nil)
    }
    guard action == "import" else {
      return NativeImportPreview(source: url, name: "Unsupported Magpie link", endpoints: [], modelNames: [], containsCredential: false, rejection: "This link type is not supported by Magpie.")
    }
    let values = components.queryItems ?? []
    let allowed = Set(["preset", "region", "name", "id", "key", "chat", "responses", "anthropic", "gemini", "models", "catalog", "website", "keys", "icon", "balance", "balance_path", "balance_method"])
    guard values.allSatisfy({ allowed.contains($0.name) }),
          !values.contains(where: { $0.value == nil }) else {
      return NativeImportPreview(source: url, name: "Invalid import link", endpoints: [], modelNames: [], containsCredential: false, rejection: "The link contains unsupported or malformed parameters.")
    }
    let map = Dictionary(values.map { ($0.name, $0.value ?? "") }, uniquingKeysWith: { first, _ in first })
    let name = map["name"]?.trimmingCharacters(in: .whitespacesAndNewlines)
    let preset = map["preset"]?.trimmingCharacters(in: .whitespacesAndNewlines)
    let endpoints = ["chat", "responses", "anthropic", "gemini"].compactMap { key -> String? in
      guard let value = map[key], !value.isEmpty else { return nil }
      return value
    }
    if preset?.isEmpty != false && (name?.isEmpty != false || endpoints.isEmpty) {
      return NativeImportPreview(source: url, name: name ?? "Invalid import", preset: preset, endpoints: endpoints, modelNames: [], containsCredential: map["key"]?.isEmpty == false, rejection: "The link lacks a provider preset or a name and endpoint.")
    }
    if endpoints.contains(where: { !NativeEndpointPolicy.isAllowedImportEndpoint($0) }) {
      return NativeImportPreview(source: url, name: name ?? preset ?? "Provider", preset: preset, endpoints: endpoints, modelNames: [], containsCredential: map["key"]?.isEmpty == false, rejection: "An endpoint is invalid or uses insecure transport to a public host.")
    }
    let models = (map["models"] ?? "").split(separator: ",").map { String($0).trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
    return NativeImportPreview(source: url, name: name?.isEmpty == false ? name! : (preset ?? "Provider"), preset: preset, endpoints: endpoints, modelNames: models, containsCredential: map["key"]?.isEmpty == false, rejection: nil)
  }
}
