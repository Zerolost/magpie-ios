import Foundation
import SwiftUI

struct ConsoleConfiguration: Codable {
    var providers: [Provider]
    var routeGroups: [RouteGroup]
    var modelNames: [String]
    var defaultModel: String?
    var port: UInt16
}

struct ConsoleSnapshot: Codable {
    var running: Bool
    var listeningPort: UInt16
    var providers: [Provider]
    var routeGroups: [RouteGroup]
    var logs: [RequestLog]
    var inboxCount: Int
}

@MainActor
final class MagpieAppModel: ObservableObject {
    @Published private(set) var isRunning = false
    @Published private(set) var listeningPort: UInt16 = 0
    @Published private(set) var providers: [Provider] = []
    @Published private(set) var routeGroups: [RouteGroup] = []
    @Published private(set) var logs: [RequestLog] = []
    @Published private(set) var inboxCount = 0
    @Published private(set) var lastError: String?

    let core: MagpieRuntime
    private let groupIdentifier = "group.com.magpie.client"

    init() {
        let primary = Provider(name: "Local Gateway", baseURL: "http://127.0.0.1:8787", protocolType: .openAIChat)
        let route = RouteGroup(name: "Chat completions", providerIDs: [primary.id], model: "magpie-default")
        let configuration = MagpieRuntime.Configuration(providers: [primary], routeGroups: [route], modelNames: ["magpie-default"], defaultModel: "magpie-default", port: 8787)
        core = MagpieRuntime(configuration: configuration)
        do {
            try core.load()
        } catch {
            lastError = error.localizedDescription
        }
        syncFromCore()
        refreshInboxCount()
    }

    var enabledProviderCount: Int {
        providers.filter(\.enabled).count
    }

    var enabledRouteCount: Int {
        routeGroups.filter(\.enabled).count
    }

    func start() {
        lastError = nil
        core.start { [weak self] error in
            Task { @MainActor [weak self] in
                guard let self else { return }
                if let error {
                    self.lastError = error.localizedDescription
                }
                self.syncFromCore()
            }
        }
        syncFromCore()
    }

    func stop() {
        core.stop()
        syncFromCore()
    }

    func toggle() {
        isRunning ? stop() : start()
    }

    func addProvider(name: String, baseURL: String, protocolType: ProviderProtocol, apiKey: String?, model: String? = nil) {
        var updated = providers
        updated.append(Provider(name: name, baseURL: baseURL, apiKey: apiKey?.nilIfEmpty, protocolType: protocolType, model: model?.nilIfEmpty))
        updateProviders(updated)
    }

    func updateProvider(_ provider: Provider) {
        var updated = providers
        guard let index = updated.firstIndex(where: { $0.id == provider.id }) else { return }
        updated[index] = provider
        updateProviders(updated)
    }

    func removeProvider(_ provider: Provider) {
        updateProviders(providers.filter { $0.id != provider.id })
    }

    func addRoute() {
        routeGroups.append(RouteGroup(name: "New route", providerIDs: providers.first.map { [$0.id] } ?? [], model: nil))
        persist()
    }

    func removeRoute(at offsets: IndexSet) {
        routeGroups.remove(atOffsets: offsets)
        persist()
    }

    func updateRoute(_ route: RouteGroup) {
        guard let index = routeGroups.firstIndex(where: { $0.id == route.id }) else { return }
        routeGroups[index] = route
        persist()
    }

    func updateProviders(_ providers: [Provider]) {
        self.providers = providers
        routeGroups = routeGroups.map { route in
            var updated = route
            updated.providerIDs = route.providerIDs.filter { id in providers.contains { $0.id == id } }
            return updated
        }
        persist()
    }

    func appendLog(_ log: RequestLog) {
        logs.append(log)
        if logs.count > 1000 {
            logs.removeFirst(logs.count - 1000)
        }
    }

    func exportConfiguration() -> Data? {
        let configuration = core.configuration
        return try? JSONEncoder.magpie.encode(ConsoleConfiguration(providers: configuration.providers, routeGroups: configuration.routeGroups, modelNames: configuration.modelNames, defaultModel: configuration.defaultModel, port: configuration.port))
    }

    @discardableResult
    func importConfiguration(_ data: Data) -> Bool {
        guard let configuration = try? JSONDecoder.magpie.decode(ConsoleConfiguration.self, from: data) else {
            lastError = "The configuration file is invalid."
            return false
        }
        do {
            try core.update(providers: configuration.providers, routeGroups: configuration.routeGroups, modelNames: configuration.modelNames, defaultModel: configuration.defaultModel, port: configuration.port)
            syncFromCore()
            lastError = nil
            return true
        } catch {
            lastError = error.localizedDescription
            return false
        }
    }

    func handleImportURL(_ url: URL) {
        guard url.scheme?.lowercased() == "magpie", url.host?.lowercased() == "import" else { return }
        guard let value = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first(where: { $0.name == "payload" })?.value else { return }
        let normalized = value.replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        guard let data = Data(base64Encoded: normalized, options: [.ignoreUnknownCharacters]) else {
            lastError = "The deep link payload is invalid."
            return
        }
        _ = importConfiguration(data)
    }

    func refresh() {
        syncFromCore()
        refreshInboxCount()
    }

    func saveState() {
        do {
            try core.save()
        } catch {
            lastError = error.localizedDescription
        }
    }

    func refreshInboxCount() {
        guard let container = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: groupIdentifier) else {
            inboxCount = 0
            return
        }
        let inbox = container.appendingPathComponent("inbox", isDirectory: true)
        inboxCount = (try? FileManager.default.contentsOfDirectory(at: inbox, includingPropertiesForKeys: [.isRegularFileKey]).filter { url in
            (try? url.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile) == true
        }.count) ?? 0
    }

    func providerName(for id: String?) -> String {
        guard let id else { return "Unassigned" }
        return providers.first(where: { $0.id == id })?.name ?? "Unassigned"
    }

    func snapshot() -> ConsoleSnapshot {
        ConsoleSnapshot(running: isRunning, listeningPort: listeningPort, providers: providers, routeGroups: routeGroups, logs: logs, inboxCount: inboxCount)
    }

    private func persist() {
        do {
            try core.update(providers: providers, routeGroups: routeGroups)
            syncFromCore()
        } catch {
            lastError = error.localizedDescription
        }
    }

    private func syncFromCore() {
        isRunning = core.isRunning
        listeningPort = core.listeningPort
        providers = core.configuration.providers
        routeGroups = core.configuration.routeGroups
        logs = core.logs
    }
}

private extension String {
    var nilIfEmpty: String? {
        let value = trimmingCharacters(in: .whitespacesAndNewlines)
        return value.isEmpty ? nil : value
    }
}

extension JSONEncoder {
    static var magpie: JSONEncoder {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
        return encoder
    }
}

extension JSONDecoder {
    static var magpie: JSONDecoder {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return decoder
    }
}
