import Foundation
#if canImport(Combine)
import Combine
public typealias MagpieRuntimeObservableObject = ObservableObject
#else
public protocol MagpieRuntimeObservableObject {}
#endif

public final class MagpieRuntime: MagpieRuntimeObservableObject {
    public struct Configuration: Codable, Sendable {
        public var providers: [Provider]
        public var routeGroups: [RouteGroup]
        public var modelNames: [String]
        public var defaultModel: String?
        public var port: UInt16

        public init(providers: [Provider] = [], routeGroups: [RouteGroup] = [], modelNames: [String] = [], defaultModel: String? = nil, port: UInt16 = 0) {
            self.providers = providers
            self.routeGroups = routeGroups
            self.modelNames = modelNames
            self.defaultModel = defaultModel
            self.port = port
        }
    }

    public let store: JSONStore
    public private(set) var configuration: Configuration
#if canImport(Combine)
    @Published public var providers: [Provider] {
        didSet { providersDidChange() }
    }
    @Published public var routeGroups: [RouteGroup] {
        didSet { routesDidChange() }
    }
    @Published public private(set) var logs: [RequestLog] = []
#else
    public var providers: [Provider] {
        didSet { providersDidChange() }
    }
    public var routeGroups: [RouteGroup] {
        didSet { routesDidChange() }
    }
    public private(set) var logs: [RequestLog] = []
#endif

    public var routes: [RouteGroup] {
        get { routeGroups }
        set { routeGroups = newValue }
    }

    public private(set) var server: HTTPServer?

    private let translator: ProtocolTranslator
    private let client: UpstreamClient
    private let logLock = NSLock()
    private var isSynchronizing = false
    private let maxLogs = 1000

    public init(configuration: Configuration = Configuration(), store: JSONStore = JSONStore()) {
        self.configuration = configuration
        self.store = store
        self.providers = configuration.providers
        self.routeGroups = configuration.routeGroups
        self.translator = ProtocolTranslator()
        self.client = UpstreamClient(providers: configuration.providers, routeGroups: configuration.routeGroups)
    }

    public func load() throws {
        if let saved = try store.load(Configuration.self, named: "configuration") {
            configuration = saved
            isSynchronizing = true
            providers = saved.providers
            routeGroups = saved.routeGroups
            isSynchronizing = false
            client.setProviders(saved.providers)
            client.setRouteGroups(saved.routeGroups)
        }
        let loadedLogs = try store.load([RequestLog].self, named: "request-logs") ?? []
        logLock.lock()
        logs = loadedLogs
        logLock.unlock()
    }

    public func save() throws {
        try store.save(configuration, named: "configuration")
        logLock.lock()
        let currentLogs = logs
        logLock.unlock()
        try store.save(currentLogs, named: "request-logs")
    }

    public func update(providers: [Provider], routeGroups: [RouteGroup], modelNames: [String]? = nil, defaultModel: String? = nil, port: UInt16? = nil) throws {
        configuration.providers = providers
        configuration.routeGroups = routeGroups
        if let modelNames { configuration.modelNames = modelNames }
        if let defaultModel { configuration.defaultModel = defaultModel }
        if let port { configuration.port = port }
        isSynchronizing = true
        self.providers = providers
        self.routeGroups = routeGroups
        isSynchronizing = false
        client.setProviders(providers)
        client.setRouteGroups(routeGroups)
        try save()
    }

    public func exportConfiguration() -> Data? {
        try? JSONEncoder().encode(configuration)
    }

    @discardableResult
    public func importConfiguration(_ data: Data) -> Bool {
        guard let imported = try? JSONDecoder().decode(Configuration.self, from: data) else { return false }
        configuration = imported
        isSynchronizing = true
        providers = imported.providers
        routeGroups = imported.routeGroups
        isSynchronizing = false
        client.setProviders(imported.providers)
        client.setRouteGroups(imported.routeGroups)
        do {
            try save()
            return true
        } catch {
            return false
        }
    }

    public func start(completion: ((Error?) -> Void)? = nil) {
        if server == nil {
            let instance = HTTPServer(upstreamClient: client, translator: translator, defaultModel: configuration.defaultModel)
            instance.modelNames = configuration.modelNames
            instance.routeGroupID = nil
            instance.logHandler = { [weak self] method, path, status, duration, error in
                guard let self else { return }
                self.appendLog(RequestLog(method: method, path: path, model: self.configuration.defaultModel, statusCode: status, duration: duration, error: error))
            }
            server = instance
        }
        server?.start(port: configuration.port, completion: completion)
    }

    public func stop() {
        server?.stop()
        server = nil
    }

    public func addProvider(name: String, baseURL: String, model: String? = nil) {
        var updated = providers
        updated.append(Provider(name: name, baseURL: baseURL, model: model?.nilIfEmpty))
        providers = updated
    }

    public func updateProvider(_ provider: Provider) {
        var updated = providers
        guard let index = updated.firstIndex(where: { $0.id == provider.id }) else { return }
        updated[index] = provider
        providers = updated
    }

    public func removeProvider(_ provider: Provider) {
        providers = providers.filter { $0.id != provider.id }
    }

    public func addRoute() {
        var updated = routeGroups
        updated.append(RouteGroup(name: "New route", providerIDs: providers.first.map { [$0.id] } ?? []))
        routeGroups = updated
    }

    public func removeRoute(at offsets: IndexSet) {
        var updated = routeGroups
        for index in offsets.sorted(by: >) where updated.indices.contains(index) {
            updated.remove(at: index)
        }
        routeGroups = updated
    }

    public func appendLog(_ log: RequestLog) {
        logLock.lock()
        logs.append(log)
        if logs.count > maxLogs { logs.removeFirst(logs.count - maxLogs) }
        let currentLogs = logs
        logLock.unlock()
        try? store.save(currentLogs, named: "request-logs")
    }

    public func clearLogs() {
        logLock.lock()
        logs.removeAll()
        logLock.unlock()
        try? store.remove(named: "request-logs")
    }

    public var isRunning: Bool { server?.isRunning ?? false }
    public var listeningPort: UInt16 { server?.port ?? 0 }

    private func providersDidChange() {
        guard !isSynchronizing else { return }
        configuration.providers = providers
        client.setProviders(providers)
        try? save()
    }

    private func routesDidChange() {
        guard !isSynchronizing else { return }
        configuration.routeGroups = routeGroups
        client.setRouteGroups(routeGroups)
        try? save()
    }
}

private extension String {
    var nilIfEmpty: String? {
        let value = trimmingCharacters(in: .whitespacesAndNewlines)
        return value.isEmpty ? nil : value
    }
}
