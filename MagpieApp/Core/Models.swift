import Foundation

public enum ProviderProtocol: String, Codable, Sendable {
    case openAIChat = "openai-chat"
    case openAIResponses = "openai-responses"
    case anthropic
    case gemini
    case ollama
}

public enum RouteStrategy: String, Codable, Sendable {
    case ordered
    case roundRobin = "round-robin"
}

public struct Provider: Codable, Identifiable, Sendable {
    public var id: String
    public var name: String
    public var baseURL: String
    public var apiKey: String?
    public var model: String?
    public var protocolType: ProviderProtocol
    public var enabled: Bool
    public var headers: [String: String]

    public init(id: String = UUID().uuidString, name: String, baseURL: String, apiKey: String? = nil, protocolType: ProviderProtocol = .openAIChat, enabled: Bool = true, headers: [String: String] = [:], model: String? = nil) {
        self.id = id
        self.name = name
        self.baseURL = baseURL
        self.apiKey = apiKey
        self.model = model
        self.protocolType = protocolType
        self.enabled = enabled
        self.headers = headers
    }

    private enum CodingKeys: String, CodingKey {
        case id, name, baseURL, url, apiKey, model, protocolType, `protocol`, enabled, headers
    }

    public init(from decoder: Decoder) throws {
        let values = try decoder.container(keyedBy: CodingKeys.self)
        id = try values.decodeIfPresent(String.self, forKey: .id) ?? UUID().uuidString
        name = try values.decodeIfPresent(String.self, forKey: .name) ?? "Provider"
        baseURL = try values.decodeIfPresent(String.self, forKey: .baseURL) ?? values.decodeIfPresent(String.self, forKey: .url) ?? ""
        apiKey = try values.decodeIfPresent(String.self, forKey: .apiKey)
        model = try values.decodeIfPresent(String.self, forKey: .model)
        protocolType = try values.decodeIfPresent(ProviderProtocol.self, forKey: .protocolType) ?? values.decodeIfPresent(ProviderProtocol.self, forKey: .protocol) ?? .openAIChat
        enabled = try values.decodeIfPresent(Bool.self, forKey: .enabled) ?? true
        headers = try values.decodeIfPresent([String: String].self, forKey: .headers) ?? [:]
    }

    public func encode(to encoder: Encoder) throws {
        var values = encoder.container(keyedBy: CodingKeys.self)
        try values.encode(id, forKey: .id)
        try values.encode(name, forKey: .name)
        try values.encode(baseURL, forKey: .baseURL)
        try values.encodeIfPresent(apiKey, forKey: .apiKey)
        try values.encodeIfPresent(model, forKey: .model)
        try values.encode(protocolType, forKey: .protocolType)
        try values.encode(enabled, forKey: .enabled)
        try values.encode(headers, forKey: .headers)
    }
}

public struct RouteGroup: Codable, Identifiable, Sendable {
    public var id: String
    public var name: String
    public var providerIDs: [String]
    public var strategy: RouteStrategy
    public var model: String?
    public var enabled: Bool
    public var match: String

    public init(id: String = UUID().uuidString, name: String, providerIDs: [String], strategy: RouteStrategy = .ordered, model: String? = nil, enabled: Bool = true, match: String = "/v1/*") {
        self.id = id
        self.name = name
        self.providerIDs = providerIDs
        self.strategy = strategy
        self.model = model
        self.enabled = enabled
        self.match = match
    }

    public init(id: String = UUID().uuidString, name: String, match: String, targetProviderID: String?, enabled: Bool = true) {
        self.init(id: id, name: name, providerIDs: targetProviderID.map { [$0] } ?? [], enabled: enabled, match: match)
    }

    public var targetProviderID: String? {
        get { providerIDs.first }
        set { providerIDs = newValue.map { [$0] } ?? [] }
    }

    private enum CodingKeys: String, CodingKey {
        case id, name, providerIDs, strategy, model, enabled, match, targetProviderID, pathPattern
    }

    public init(from decoder: Decoder) throws {
        let values = try decoder.container(keyedBy: CodingKeys.self)
        id = try values.decodeIfPresent(String.self, forKey: .id) ?? UUID().uuidString
        name = try values.decodeIfPresent(String.self, forKey: .name) ?? "Route"
        let ids = try values.decodeIfPresent([String].self, forKey: .providerIDs) ?? []
        if ids.isEmpty, let target = try values.decodeIfPresent(String.self, forKey: .targetProviderID) {
            providerIDs = [target]
        } else {
            providerIDs = ids
        }
        strategy = try values.decodeIfPresent(RouteStrategy.self, forKey: .strategy) ?? .ordered
        model = try values.decodeIfPresent(String.self, forKey: .model)
        enabled = try values.decodeIfPresent(Bool.self, forKey: .enabled) ?? true
        match = try values.decodeIfPresent(String.self, forKey: .match) ?? values.decodeIfPresent(String.self, forKey: .pathPattern) ?? "/v1/*"
    }

    public func encode(to encoder: Encoder) throws {
        var values = encoder.container(keyedBy: CodingKeys.self)
        try values.encode(id, forKey: .id)
        try values.encode(name, forKey: .name)
        try values.encode(providerIDs, forKey: .providerIDs)
        try values.encode(strategy, forKey: .strategy)
        try values.encodeIfPresent(model, forKey: .model)
        try values.encode(enabled, forKey: .enabled)
        try values.encode(match, forKey: .match)
        try values.encodeIfPresent(targetProviderID, forKey: .targetProviderID)
    }
}

public struct RequestLog: Codable, Identifiable, Sendable {
    public var id: String
    public var timestamp: Date
    public var method: String
    public var path: String
    public var model: String?
    public var providerID: String?
    public var statusCode: Int
    public var duration: TimeInterval
    public var error: String?

    public init(id: String = UUID().uuidString, timestamp: Date = Date(), method: String, path: String, model: String? = nil, providerID: String? = nil, statusCode: Int, duration: TimeInterval, error: String? = nil) {
        self.id = id
        self.timestamp = timestamp
        self.method = method
        self.path = path
        self.model = model
        self.providerID = providerID
        self.statusCode = statusCode
        self.duration = duration
        self.error = error
    }

    public init(id: String = UUID().uuidString, timestamp: Date = Date(), method: String, path: String, model: String? = nil, provider: String?, statusCode: Int, duration: TimeInterval, error: String? = nil) {
        self.init(id: id, timestamp: timestamp, method: method, path: path, model: model, providerID: provider, statusCode: statusCode, duration: duration, error: error)
    }

    public enum Level: String, Codable, Sendable {
        case success
        case error
    }

    public var level: Level { statusCode >= 400 || error != nil ? .error : .success }
    public var provider: String { providerID ?? "Unknown provider" }
    public var durationMilliseconds: Int { Int((duration * 1000).rounded()) }

    private enum CodingKeys: String, CodingKey {
        case id, timestamp, method, path, model, providerID, provider, providerName, statusCode, status, duration, durationMilliseconds, error
    }

    public init(from decoder: Decoder) throws {
        let values = try decoder.container(keyedBy: CodingKeys.self)
        id = try values.decodeIfPresent(String.self, forKey: .id) ?? UUID().uuidString
        timestamp = try values.decodeIfPresent(Date.self, forKey: .timestamp) ?? Date()
        method = try values.decodeIfPresent(String.self, forKey: .method) ?? ""
        path = try values.decodeIfPresent(String.self, forKey: .path) ?? ""
        model = try values.decodeIfPresent(String.self, forKey: .model)
        providerID = try values.decodeIfPresent(String.self, forKey: .providerID) ?? values.decodeIfPresent(String.self, forKey: .provider) ?? values.decodeIfPresent(String.self, forKey: .providerName)
        statusCode = try values.decodeIfPresent(Int.self, forKey: .statusCode) ?? values.decodeIfPresent(Int.self, forKey: .status) ?? 0
        if let value = try values.decodeIfPresent(TimeInterval.self, forKey: .duration) {
            duration = value
        } else if let milliseconds = try values.decodeIfPresent(Int.self, forKey: .durationMilliseconds) {
            duration = TimeInterval(milliseconds) / 1000
        } else {
            duration = 0
        }
        error = try values.decodeIfPresent(String.self, forKey: .error)
    }

    public func encode(to encoder: Encoder) throws {
        var values = encoder.container(keyedBy: CodingKeys.self)
        try values.encode(id, forKey: .id)
        try values.encode(timestamp, forKey: .timestamp)
        try values.encode(method, forKey: .method)
        try values.encode(path, forKey: .path)
        try values.encodeIfPresent(model, forKey: .model)
        try values.encodeIfPresent(providerID, forKey: .providerID)
        try values.encode(statusCode, forKey: .statusCode)
        try values.encode(duration, forKey: .duration)
        try values.encodeIfPresent(error, forKey: .error)
    }
}

public struct Artifact: Codable, Identifiable, Sendable {
    public var id: String
    public var name: String
    public var mimeType: String
    public var path: String
    public var createdAt: Date
    public var metadata: [String: String]

    public init(id: String = UUID().uuidString, name: String, mimeType: String, path: String, createdAt: Date = Date(), metadata: [String: String] = [:]) {
        self.id = id
        self.name = name
        self.mimeType = mimeType
        self.path = path
        self.createdAt = createdAt
        self.metadata = metadata
    }
}

public struct Plugin: Codable, Identifiable, Sendable {
    public var id: String
    public var name: String
    public var version: String
    public var enabled: Bool
    public var configuration: [String: String]

    public init(id: String = UUID().uuidString, name: String, version: String = "1.0", enabled: Bool = true, configuration: [String: String] = [:]) {
        self.id = id
        self.name = name
        self.version = version
        self.enabled = enabled
        self.configuration = configuration
    }
}

public struct MCPServer: Codable, Identifiable, Sendable {
    public var id: String
    public var name: String
    public var url: String
    public var enabled: Bool
    public var headers: [String: String]

    public init(id: String = UUID().uuidString, name: String, url: String, enabled: Bool = true, headers: [String: String] = [:]) {
        self.id = id
        self.name = name
        self.url = url
        self.enabled = enabled
        self.headers = headers
    }
}

public struct ChatMessage: Codable, Sendable {
    public var role: String
    public var content: String

    public init(role: String, content: String) {
        self.role = role
        self.content = content
    }
}

public struct ChatRequest: Codable, Sendable {
    public var model: String
    public var messages: [ChatMessage]
    public var temperature: Double?
    public var maxTokens: Int?
    public var stream: Bool
    public var topP: Double?
    public var metadata: [String: String]

    public init(model: String, messages: [ChatMessage], temperature: Double? = nil, maxTokens: Int? = nil, stream: Bool = false, topP: Double? = nil, metadata: [String: String] = [:]) {
        self.model = model
        self.messages = messages
        self.temperature = temperature
        self.maxTokens = maxTokens
        self.stream = stream
        self.topP = topP
        self.metadata = metadata
    }
}

public struct ChatChoice: Codable, Sendable {
    public var index: Int
    public var message: ChatMessage
    public var finishReason: String?

    public init(index: Int = 0, message: ChatMessage, finishReason: String? = "stop") {
        self.index = index
        self.message = message
        self.finishReason = finishReason
    }
}

public struct ChatUsage: Codable, Sendable {
    public var promptTokens: Int
    public var completionTokens: Int
    public var totalTokens: Int

    public init(promptTokens: Int = 0, completionTokens: Int = 0, totalTokens: Int = 0) {
        self.promptTokens = promptTokens
        self.completionTokens = completionTokens
        self.totalTokens = totalTokens
    }
}

public struct ChatResponse: Codable, Sendable {
    public var id: String
    public var model: String
    public var choices: [ChatChoice]
    public var usage: ChatUsage?
    public var created: Int

    public init(id: String = "chatcmpl-" + UUID().uuidString, model: String, choices: [ChatChoice], usage: ChatUsage? = nil, created: Int = Int(Date().timeIntervalSince1970)) {
        self.id = id
        self.model = model
        self.choices = choices
        self.usage = usage
        self.created = created
    }
}
