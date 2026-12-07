import Foundation

public enum MagpieProtocol: String {
    case openAIChat
    case openAIResponses
    case anthropic
    case gemini
    case ollama

    public var contentType: String {
        switch self {
        case .gemini: return "application/json"
        default: return "application/json"
        }
    }
}

public enum ProtocolTranslatorError: Error {
    case invalidJSON
    case invalidRequest(String)
    case unsupportedProtocol
}

public final class ProtocolTranslator {
    public init() {}

    public func decodeRequest(_ data: Data, protocolType: MagpieProtocol, defaultModel: String? = nil) throws -> ChatRequest {
        guard let object = try JSONSerialization.jsonObject(with: data) as? [String: Any] else { throw ProtocolTranslatorError.invalidJSON }
        switch protocolType {
        case .openAIChat: return try decodeOpenAIChat(object, defaultModel: defaultModel)
        case .openAIResponses: return try decodeOpenAIResponses(object, defaultModel: defaultModel)
        case .anthropic: return try decodeAnthropic(object, defaultModel: defaultModel)
        case .gemini: return try decodeGemini(object, defaultModel: defaultModel)
        case .ollama: return try decodeOllama(object, defaultModel: defaultModel)
        }
    }

    public func encodeResponse(_ response: ChatResponse, protocolType: MagpieProtocol) throws -> Data {
        let text = response.choices.first?.message.content ?? ""
        let role = response.choices.first?.message.role ?? "assistant"
        let usage = response.usage
        var object: [String: Any]
        switch protocolType {
        case .openAIChat:
            var choice: [String: Any] = ["index": 0, "message": ["role": role, "content": text]]
            choice["finish_reason"] = response.choices.first?.finishReason ?? "stop"
            object = ["id": response.id, "object": "chat.completion", "created": response.created, "model": response.model, "choices": [choice]]
            if let usage = usage { object["usage"] = ["prompt_tokens": usage.promptTokens, "completion_tokens": usage.completionTokens, "total_tokens": usage.totalTokens] }
        case .openAIResponses:
            let content: [String: Any] = ["type": "output_text", "text": text, "annotations": []]
            let message: [String: Any] = ["type": "message", "id": response.id + "-msg", "status": "completed", "role": role, "content": [content]]
            object = ["id": response.id, "object": "response", "created_at": response.created, "status": "completed", "model": response.model, "output": [message], "output_text": text]
            if let usage = usage { object["usage"] = ["input_tokens": usage.promptTokens, "output_tokens": usage.completionTokens, "total_tokens": usage.totalTokens] }
        case .anthropic:
            object = ["id": response.id, "type": "message", "role": role, "model": response.model, "content": [["type": "text", "text": text]], "stop_reason": response.choices.first?.finishReason ?? "end_turn", "stop_sequence": NSNull()]
            if let usage = usage { object["usage"] = ["input_tokens": usage.promptTokens, "output_tokens": usage.completionTokens] }
        case .gemini:
            object = ["candidates": [["content": ["role": role, "parts": [["text": text]]], "finishReason": "STOP", "index": 0]], "modelVersion": response.model]
            if let usage = usage { object["usageMetadata"] = ["promptTokenCount": usage.promptTokens, "candidatesTokenCount": usage.completionTokens, "totalTokenCount": usage.totalTokens] }
        case .ollama:
            object = ["model": response.model, "created_at": ISO8601DateFormatter().string(from: Date()), "message": ["role": role, "content": text], "done": true]
            if let usage = usage { object["prompt_eval_count"] = usage.promptTokens; object["eval_count"] = usage.completionTokens }
        }
        return try JSONSerialization.data(withJSONObject: object, options: [])
    }

    private func decodeOpenAIChat(_ object: [String: Any], defaultModel: String?) throws -> ChatRequest {
        let model = string(object["model"]) ?? defaultModel ?? "default"
        guard let raw = object["messages"] as? [[String: Any]] else { throw ProtocolTranslatorError.invalidRequest("messages") }
        let messages = raw.compactMap { message($0) }
        guard !messages.isEmpty else { throw ProtocolTranslatorError.invalidRequest("messages") }
        return ChatRequest(model: model, messages: messages, temperature: number(object["temperature"]), maxTokens: int(object["max_tokens"]), stream: bool(object["stream"]), topP: number(object["top_p"]))
    }

    private func decodeOpenAIResponses(_ object: [String: Any], defaultModel: String?) throws -> ChatRequest {
        let model = string(object["model"]) ?? defaultModel ?? "default"
        var messages: [ChatMessage] = []
        if let instructions = string(object["instructions"]), !instructions.isEmpty { messages.append(ChatMessage(role: "system", content: instructions)) }
        if let input = object["input"] as? String { messages.append(ChatMessage(role: "user", content: input)) }
        if let input = object["input"] as? [[String: Any]] { messages.append(contentsOf: input.compactMap { message($0) }) }
        guard !messages.isEmpty else { throw ProtocolTranslatorError.invalidRequest("input") }
        return ChatRequest(model: model, messages: messages, temperature: number(object["temperature"]), maxTokens: int(object["max_output_tokens"]), stream: bool(object["stream"]), topP: number(object["top_p"]))
    }

    private func decodeAnthropic(_ object: [String: Any], defaultModel: String?) throws -> ChatRequest {
        let model = string(object["model"]) ?? defaultModel ?? "default"
        var messages: [ChatMessage] = []
        if let system = string(object["system"]), !system.isEmpty { messages.append(ChatMessage(role: "system", content: system)) }
        if let raw = object["messages"] as? [[String: Any]] { messages.append(contentsOf: raw.compactMap { message($0) }) }
        guard !messages.isEmpty else { throw ProtocolTranslatorError.invalidRequest("messages") }
        return ChatRequest(model: model, messages: messages, temperature: number(object["temperature"]), maxTokens: int(object["max_tokens"]), stream: bool(object["stream"]), topP: number(object["top_p"]))
    }

    private func decodeGemini(_ object: [String: Any], defaultModel: String?) throws -> ChatRequest {
        let model = defaultModel ?? string(object["model"]) ?? "default"
        var messages: [ChatMessage] = []
        if let system = object["systemInstruction"] as? [String: Any], let text = partsText(system["parts"]) { messages.append(ChatMessage(role: "system", content: text)) }
        if let raw = object["contents"] as? [[String: Any]] {
            for item in raw { if let text = partsText(item["parts"]) { messages.append(ChatMessage(role: string(item["role"]) == "model" ? "assistant" : "user", content: text)) } }
        }
        guard !messages.isEmpty else { throw ProtocolTranslatorError.invalidRequest("contents") }
        let config = object["generationConfig"] as? [String: Any]
        return ChatRequest(model: model, messages: messages, temperature: number(config?["temperature"]), maxTokens: int(config?["maxOutputTokens"]), stream: false, topP: number(config?["topP"]))
    }

    private func decodeOllama(_ object: [String: Any], defaultModel: String?) throws -> ChatRequest {
        let model = string(object["model"]) ?? defaultModel ?? "default"
        guard let raw = object["messages"] as? [[String: Any]] else { throw ProtocolTranslatorError.invalidRequest("messages") }
        let options = object["options"] as? [String: Any]
        return ChatRequest(model: model, messages: raw.compactMap { message($0) }, temperature: number(options?["temperature"]), maxTokens: int(options?["num_predict"]), stream: bool(object["stream"]), topP: number(options?["top_p"]))
    }

    private func message(_ object: [String: Any]) -> ChatMessage? {
        guard let role = string(object["role"]), let content = contentText(object["content"]) else { return nil }
        return ChatMessage(role: role, content: content)
    }

    private func contentText(_ value: Any?) -> String? {
        if let value = value as? String { return value }
        if let array = value as? [[String: Any]] { return array.compactMap { string($0["text"]) ?? string($0["content"]) }.joined() }
        return nil
    }

    private func partsText(_ value: Any?) -> String? {
        guard let array = value as? [[String: Any]] else { return nil }
        return array.compactMap { string($0["text"]) }.joined()
    }

    private func string(_ value: Any?) -> String? { value as? String }
    private func bool(_ value: Any?) -> Bool { value as? Bool ?? false }
    private func int(_ value: Any?) -> Int? { if let value = value as? Int { return value }; if let value = value as? NSNumber { return value.intValue }; return nil }
    private func number(_ value: Any?) -> Double? { if let value = value as? Double { return value }; if let value = value as? NSNumber { return value.doubleValue }; return nil }
}
