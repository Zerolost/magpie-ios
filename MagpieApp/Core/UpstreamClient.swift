import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif

public enum UpstreamClientError: Error {
    case noProvider
    case invalidURL
    case httpStatus(Int, String)
    case invalidResponse
    case requestFailed(Error)
}

public final class UpstreamClient: @unchecked Sendable {
    public typealias Completion = (Result<ChatResponse, Error>) -> Void

    private final class CompletionBox: @unchecked Sendable {
        let completion: Completion

        init(_ completion: @escaping Completion) {
            self.completion = completion
        }

        func call(_ result: Result<ChatResponse, Error>) {
            completion(result)
        }
    }

    private struct ProviderSelection {
        let providers: [Provider]
        let model: String?
    }

    private let session: URLSession
    private let translator: ProtocolTranslator
    private let lock = NSLock()
    private var providers: [String: Provider]
    private var routeGroups: [String: RouteGroup]
    private var cursors: [String: Int] = [:]

    public init(providers: [Provider] = [], routeGroups: [RouteGroup] = [], session: URLSession = .shared, translator: ProtocolTranslator = ProtocolTranslator()) {
        self.providers = Dictionary(providers.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        self.routeGroups = Dictionary(routeGroups.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        self.session = session
        self.translator = translator
    }

    public func setProviders(_ providers: [Provider]) {
        lock.lock()
        self.providers = Dictionary(providers.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        lock.unlock()
    }

    public func setRouteGroups(_ groups: [RouteGroup]) {
        lock.lock()
        self.routeGroups = Dictionary(groups.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        lock.unlock()
    }

    public func send(_ request: ChatRequest, routeGroupID: String? = nil, completion: @escaping Completion) {
        let selection = providerSelection(routeGroupID: routeGroupID, path: request.metadata["path"])
        guard !selection.providers.isEmpty else {
            completion(.failure(UpstreamClientError.noProvider))
            return
        }
        var routedRequest = request
        if let model = selection.model, !model.isEmpty {
            routedRequest.model = model
        }
        attempt(request: routedRequest, providers: selection.providers, index: 0, lastError: nil, completion: completion)
    }

    private func providerSelection(routeGroupID: String?, path: String?) -> ProviderSelection {
        lock.lock()
        defer { lock.unlock() }

        let group: RouteGroup?
        if let routeGroupID {
            group = routeGroups[routeGroupID]
        } else {
            group = routeGroups.values
                .filter { $0.enabled && routeMatches($0.match, path: path) }
                .sorted { $0.id < $1.id }
                .first
        }

        var ids = group?.providerIDs ?? providers.keys.sorted()
        if let group, group.strategy == .roundRobin, !ids.isEmpty {
            let cursor = cursors[group.id, default: 0] % ids.count
            ids = Array(ids[cursor...]) + Array(ids[..<cursor])
            cursors[group.id] = (cursor + 1) % ids.count
        }

        let selected = ids.compactMap { providers[$0] }.filter(\.enabled)
        if !selected.isEmpty || group != nil {
            return ProviderSelection(providers: selected, model: group?.model)
        }
        return ProviderSelection(providers: providers.values.filter(\.enabled).sorted { $0.id < $1.id }, model: nil)
    }

    private func routeMatches(_ pattern: String, path: String?) -> Bool {
        guard let path, !path.isEmpty else { return true }
        let normalizedPattern = pattern.isEmpty ? "*" : pattern
        if normalizedPattern == "*" || normalizedPattern == path { return true }
        if normalizedPattern.hasSuffix("*") {
            return path.hasPrefix(String(normalizedPattern.dropLast()))
        }
        return false
    }

    private func attempt(request: ChatRequest, providers: [Provider], index: Int, lastError: Error?, completion: @escaping Completion) {
        guard index < providers.count else {
            completion(.failure(lastError ?? UpstreamClientError.noProvider))
            return
        }
        let provider = providers[index]
        send(request: request, provider: provider) { [weak self] result in
            switch result {
            case .success:
                completion(result)
            case .failure(let error):
                self?.attempt(request: request, providers: providers, index: index + 1, lastError: error, completion: completion)
            }
        }
    }

    private func send(request: ChatRequest, provider: Provider, completion: @escaping Completion) {
        let model = provider.model?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false ? provider.model! : request.model
        guard let url = endpointURL(provider: provider, model: model) else {
            completion(.failure(UpstreamClientError.invalidURL))
            return
        }
        var urlRequest = URLRequest(url: url)
        urlRequest.httpMethod = "POST"
        urlRequest.timeoutInterval = 120
        urlRequest.setValue("application/json", forHTTPHeaderField: "Content-Type")
        for (key, value) in provider.headers {
            urlRequest.setValue(value, forHTTPHeaderField: key)
        }
        applyAuthentication(to: &urlRequest, provider: provider)
        do {
            urlRequest.httpBody = try requestBody(request, protocolType: provider.protocolType, model: model)
        } catch {
            completion(.failure(error))
            return
        }
        let completionBox = CompletionBox(completion)
        session.dataTask(with: urlRequest) { [weak self, completionBox] data, response, error in
            if let error {
                completionBox.call(.failure(UpstreamClientError.requestFailed(error)))
                return
            }
            guard let http = response as? HTTPURLResponse else {
                completionBox.call(.failure(UpstreamClientError.invalidResponse))
                return
            }
            let payload = data ?? Data()
            guard (200..<300).contains(http.statusCode) else {
                completionBox.call(.failure(UpstreamClientError.httpStatus(http.statusCode, String(data: payload, encoding: .utf8) ?? "")))
                return
            }
            do {
                guard let self else { throw UpstreamClientError.invalidResponse }
                completionBox.call(.success(try self.decodeResponse(payload, protocolType: provider.protocolType, model: model)))
            } catch {
                completionBox.call(.failure(error))
            }
        }.resume()
    }

    private func endpointURL(provider: Provider, model: String) -> URL? {
        let rawBase = provider.baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard var components = URLComponents(string: rawBase), components.scheme != nil, components.host != nil else { return nil }
        let basePath = components.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let endpoint: String
        switch provider.protocolType {
        case .openAIChat: endpoint = "v1/chat/completions"
        case .openAIResponses: endpoint = "v1/responses"
        case .anthropic: endpoint = "v1/messages"
        case .gemini: endpoint = "v1beta/models/\(model.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? model):generateContent"
        case .ollama: endpoint = "api/chat"
        }
        let endpointParts = endpoint.split(separator: "/", omittingEmptySubsequences: true).map(String.init)
        let baseParts = basePath.split(separator: "/", omittingEmptySubsequences: true).map(String.init)
        let pathParts: [String]
        if basePath == endpoint || basePath.hasSuffix("/\(endpoint)") {
            pathParts = baseParts
        } else if endpointParts.first == baseParts.last {
            pathParts = baseParts + endpointParts.dropFirst()
        } else {
            pathParts = baseParts + endpointParts
        }
        components.path = "/" + pathParts.joined(separator: "/")
        if provider.protocolType == .gemini, let key = provider.apiKey, !key.isEmpty {
            var queryItems = components.queryItems ?? []
            queryItems.removeAll { $0.name == "key" }
            queryItems.append(URLQueryItem(name: "key", value: key))
            components.queryItems = queryItems
        }
        return components.url
    }

    private func applyAuthentication(to request: inout URLRequest, provider: Provider) {
        guard let key = provider.apiKey, !key.isEmpty else { return }
        switch provider.protocolType {
        case .anthropic:
            request.setValue(key, forHTTPHeaderField: "x-api-key")
            request.setValue("2023-06-01", forHTTPHeaderField: "anthropic-version")
        case .gemini:
            request.setValue(key, forHTTPHeaderField: "x-goog-api-key")
        case .ollama:
            break
        case .openAIChat, .openAIResponses:
            request.setValue("Bearer \(key)", forHTTPHeaderField: "Authorization")
        }
    }

    private func requestBody(_ request: ChatRequest, protocolType: ProviderProtocol, model: String) throws -> Data {
        let messages = request.messages.map { ["role": $0.role, "content": $0.content] }
        var object: [String: Any] = [:]
        switch protocolType {
        case .openAIChat:
            object = ["model": model, "messages": messages, "stream": false]
            if let value = request.temperature { object["temperature"] = value }
            if let value = request.maxTokens { object["max_tokens"] = value }
            if let value = request.topP { object["top_p"] = value }
        case .openAIResponses:
            object = ["model": model, "input": messages, "stream": false]
            if let value = request.temperature { object["temperature"] = value }
            if let value = request.maxTokens { object["max_output_tokens"] = value }
        case .anthropic:
            let system = request.messages.filter { $0.role == "system" }.map(\.content).joined(separator: "\n")
            let nonSystem = request.messages.filter { $0.role != "system" }.map { ["role": $0.role == "assistant" ? "assistant" : "user", "content": $0.content] }
            object = ["model": model, "messages": nonSystem, "max_tokens": request.maxTokens ?? 1024, "stream": false]
            if !system.isEmpty { object["system"] = system }
            if let value = request.temperature { object["temperature"] = value }
        case .gemini:
            let contents = request.messages.filter { $0.role != "system" }.map { ["role": $0.role == "assistant" ? "model" : "user", "parts": [["text": $0.content]]] }
            object = ["contents": contents]
            let system = request.messages.filter { $0.role == "system" }.map { ["text": $0.content] }
            if !system.isEmpty { object["systemInstruction"] = ["parts": system] }
            var config: [String: Any] = [:]
            if let value = request.temperature { config["temperature"] = value }
            if let value = request.maxTokens { config["maxOutputTokens"] = value }
            if let value = request.topP { config["topP"] = value }
            if !config.isEmpty { object["generationConfig"] = config }
        case .ollama:
            object = ["model": model, "messages": messages, "stream": false]
            var options: [String: Any] = [:]
            if let value = request.temperature { options["temperature"] = value }
            if let value = request.maxTokens { options["num_predict"] = value }
            if let value = request.topP { options["top_p"] = value }
            if !options.isEmpty { object["options"] = options }
        }
        return try JSONSerialization.data(withJSONObject: object, options: [])
    }

    private func decodeResponse(_ data: Data, protocolType: ProviderProtocol, model: String) throws -> ChatResponse {
        guard let object = try JSONSerialization.jsonObject(with: data) as? [String: Any] else { throw UpstreamClientError.invalidResponse }
        let id = object["id"] as? String ?? "chatcmpl-" + UUID().uuidString
        var text = ""
        var role = "assistant"
        var finish: String? = "stop"
        var usage: ChatUsage?
        switch protocolType {
        case .openAIChat:
            if let choices = object["choices"] as? [[String: Any]], let first = choices.first {
                let message = first["message"] as? [String: Any]
                text = contentText(message?["content"]) ?? contentText(first["text"]) ?? ""
                role = message?["role"] as? String ?? role
                finish = first["finish_reason"] as? String
            }
            usage = usageFromOpenAI(object["usage"] as? [String: Any])
        case .openAIResponses:
            text = object["output_text"] as? String ?? extractOutputText(object["output"])
            if let status = object["status"] as? String { finish = status }
            usage = usageFromResponses(object["usage"] as? [String: Any])
        case .anthropic:
            if let content = object["content"] as? [[String: Any]] { text = content.compactMap { $0["text"] as? String }.joined() }
            finish = object["stop_reason"] as? String
            usage = usageFromAnthropic(object["usage"] as? [String: Any])
        case .gemini:
            if let candidates = object["candidates"] as? [[String: Any]], let first = candidates.first {
                let content = first["content"] as? [String: Any]
                text = partsText(content?["parts"])
                role = content?["role"] as? String ?? role
                finish = first["finishReason"] as? String
            }
            usage = usageFromGemini(object["usageMetadata"] as? [String: Any])
        case .ollama:
            if let message = object["message"] as? [String: Any] {
                text = message["content"] as? String ?? ""
                role = message["role"] as? String ?? role
            }
            finish = object["done"] as? Bool == true ? "stop" : nil
            usage = ChatUsage(promptTokens: object["prompt_eval_count"] as? Int ?? 0, completionTokens: object["eval_count"] as? Int ?? 0, totalTokens: 0)
        }
        return ChatResponse(id: id, model: model, choices: [ChatChoice(message: ChatMessage(role: role, content: text), finishReason: finish)], usage: usage)
    }

    private func contentText(_ value: Any?) -> String? {
        if let value = value as? String { return value }
        if let array = value as? [[String: Any]] { return array.compactMap { $0["text"] as? String ?? $0["content"] as? String }.joined() }
        return nil
    }

    private func partsText(_ value: Any?) -> String { (value as? [[String: Any]] ?? []).compactMap { $0["text"] as? String }.joined() }
    private func extractOutputText(_ value: Any?) -> String { (value as? [[String: Any]] ?? []).flatMap { ($0["content"] as? [[String: Any]]) ?? [] }.compactMap { $0["text"] as? String }.joined() }
    private func usageFromOpenAI(_ value: [String: Any]?) -> ChatUsage? { guard let value else { return nil }; return ChatUsage(promptTokens: value["prompt_tokens"] as? Int ?? 0, completionTokens: value["completion_tokens"] as? Int ?? 0, totalTokens: value["total_tokens"] as? Int ?? 0) }
    private func usageFromResponses(_ value: [String: Any]?) -> ChatUsage? { guard let value else { return nil }; return ChatUsage(promptTokens: value["input_tokens"] as? Int ?? 0, completionTokens: value["output_tokens"] as? Int ?? 0, totalTokens: value["total_tokens"] as? Int ?? 0) }
    private func usageFromAnthropic(_ value: [String: Any]?) -> ChatUsage? { guard let value else { return nil }; let input = value["input_tokens"] as? Int ?? 0; let output = value["output_tokens"] as? Int ?? 0; return ChatUsage(promptTokens: input, completionTokens: output, totalTokens: input + output) }
    private func usageFromGemini(_ value: [String: Any]?) -> ChatUsage? { guard let value else { return nil }; return ChatUsage(promptTokens: value["promptTokenCount"] as? Int ?? 0, completionTokens: value["candidatesTokenCount"] as? Int ?? 0, totalTokens: value["totalTokenCount"] as? Int ?? 0) }
}
