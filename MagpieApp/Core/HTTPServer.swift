import Foundation
@preconcurrency import Network

public struct HTTPServerRequest {
    public var method: String
    public var path: String
    public var headers: [String: String]
    public var body: Data

    public init(method: String, path: String, headers: [String: String] = [:], body: Data = Data()) {
        self.method = method
        self.path = path
        self.headers = headers
        self.body = body
    }
}

public struct HTTPServerResponse {
    public var statusCode: Int
    public var headers: [String: String]
    public var body: Data

    public init(statusCode: Int = 200, headers: [String: String] = [:], body: Data = Data()) {
        self.statusCode = statusCode
        self.headers = headers
        self.body = body
    }
}

private final class CompletionBox: @unchecked Sendable {
    let callback: ((Error?) -> Void)?

    init(_ callback: ((Error?) -> Void)?) {
        self.callback = callback
    }

    func call(_ error: Error?) {
        callback?(error)
    }
}

private enum HTTPServerError: Error, LocalizedError, Sendable {
    case invalidPort(UInt16)
    case listenerPortUnavailable

    var errorDescription: String? {
        switch self {
        case .invalidPort(let port):
            return "HTTP server port \(port) is invalid; expected a value from 1 to 65535."
        case .listenerPortUnavailable:
            return "HTTP server became ready without reporting a listening port."
        }
    }
}

public final class HTTPServer: @unchecked Sendable {
    public typealias LogHandler = (String, String, Int, TimeInterval, String?) -> Void
    public private(set) var port: UInt16 = 0
    public private(set) var isRunning = false
    public var defaultModel: String?
    public var routeGroupID: String?
    public var modelNames: [String] = []
    public var logHandler: LogHandler?

    private let upstreamClient: UpstreamClient
    private let translator: ProtocolTranslator
    private let queue = DispatchQueue(label: "com.magpie.http-server")
    private var listener: NWListener?

    public init(upstreamClient: UpstreamClient, translator: ProtocolTranslator = ProtocolTranslator(), defaultModel: String? = nil) {
        self.upstreamClient = upstreamClient
        self.translator = translator
        self.defaultModel = defaultModel
    }

    public func start(port: UInt16 = 0, completion: ((Error?) -> Void)? = nil) {
        let completionBox = CompletionBox(completion)
        queue.async { [weak self, completionBox] in
            guard let self = self else { completionBox.call(nil); return }
            guard !self.isRunning else { completionBox.call(nil); return }
            do {
                guard let endpointPort = NWEndpoint.Port(rawValue: port) else {
                    completionBox.call(HTTPServerError.invalidPort(port))
                    return
                }
                let listener = try NWListener(using: .tcp, on: endpointPort)
                self.listener = listener
                listener.stateUpdateHandler = { [weak self, completionBox, listener] state in
                    guard let self else { return }
                    self.queue.async { [weak self, completionBox, listener, state] in
                        guard let self else { return }
                        switch state {
                        case .ready:
                            guard let actual = listener.port?.rawValue else {
                                self.isRunning = false
                                completionBox.call(HTTPServerError.listenerPortUnavailable)
                                listener.cancel()
                                return
                            }
                            self.port = actual
                            self.isRunning = true
                            completionBox.call(nil)
                        case .failed(let error):
                            self.isRunning = false
                            completionBox.call(error)
                        case .cancelled:
                            self.isRunning = false
                        default:
                            break
                        }
                    }
                }
                listener.newConnectionHandler = { [weak self] connection in
                    self?.accept(connection)
                }
                listener.start(queue: self.queue)
            } catch {
                completionBox.call(error)
            }
        }
    }

    public func stop() {
        queue.async { [weak self] in
            self?.listener?.cancel()
            self?.listener = nil
            self?.isRunning = false
            self?.port = 0
        }
    }

    private func accept(_ connection: NWConnection) {
        connection.stateUpdateHandler = { _ in }
        connection.start(queue: queue)
        receive(connection, buffer: Data())
    }

    private func receive(_ connection: NWConnection, buffer: Data) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 1024 * 1024) { [weak self] data, _, isComplete, error in
            guard let self = self else { connection.cancel(); return }
            var combined = buffer
            if let data = data { combined.append(data) }
            if let parsed = self.parseRequest(combined) {
                self.handle(parsed) { response in self.send(response, over: connection) }
            } else if error == nil && !isComplete && combined.count < 4 * 1024 * 1024 {
                self.receive(connection, buffer: combined)
            } else {
                connection.cancel()
            }
        }
    }

    private func parseRequest(_ data: Data) -> HTTPServerRequest? {
        let marker = Data([13, 10, 13, 10])
        guard let headerRange = data.range(of: marker) else { return nil }
        let headerData = data.subdata(in: 0..<headerRange.lowerBound)
        guard let headerText = String(data: headerData, encoding: .utf8) else { return nil }
        let lines = headerText.components(separatedBy: "\r\n")
        guard let requestLine = lines.first else { return nil }
        let parts = requestLine.split(separator: " ", maxSplits: 2).map(String.init)
        guard parts.count >= 2 else { return nil }
        var headers: [String: String] = [:]
        for line in lines.dropFirst() {
            let pieces = line.split(separator: ":", maxSplits: 1).map(String.init)
            if pieces.count == 2 { headers[pieces[0].trimmingCharacters(in: .whitespacesAndNewlines).lowercased()] = pieces[1].trimmingCharacters(in: .whitespacesAndNewlines) }
        }
        let bodyStart = headerRange.upperBound
        let length = Int(headers["content-length"] ?? "0") ?? 0
        guard data.count >= bodyStart + length else { return nil }
        return HTTPServerRequest(method: parts[0], path: parts[1], headers: headers, body: data.subdata(in: bodyStart..<(bodyStart + length)))
    }

    private func handle(_ request: HTTPServerRequest, completion: @escaping (HTTPServerResponse) -> Void) {
        let started = Date()
        let path = request.path.split(separator: "?", maxSplits: 1).first.map(String.init) ?? request.path
        if request.method == "GET" && path == "/health" {
            finish(request: request, path: path, status: 200, started: started, response: HTTPServerResponse(statusCode: 200, headers: ["Content-Type": "application/json"], body: json(["status": "ok", "port": port])), completion: completion)
            return
        }
        if request.method == "GET" && path == "/v1/models" {
            let data = modelList()
            finish(request: request, path: path, status: 200, started: started, response: HTTPServerResponse(statusCode: 200, headers: ["Content-Type": "application/json"], body: data), completion: completion)
            return
        }
        guard request.method == "POST" else {
            finish(request: request, path: path, status: 405, started: started, response: HTTPServerResponse(statusCode: 405, headers: ["Content-Type": "application/json"], body: json(["error": ["message": "Method not allowed", "type": "invalid_request_error"]])), completion: completion)
            return
        }
        let protocolType: MagpieProtocol
        if path == "/v1/chat/completions" { protocolType = .openAIChat }
        else if path == "/v1/responses" { protocolType = .openAIResponses }
        else if path == "/v1/messages" { protocolType = .anthropic }
        else if path == "/api/chat" { protocolType = .ollama }
        else if path.hasPrefix("/v1beta/models/") && path.hasSuffix(":generateContent") { protocolType = .gemini }
        else {
            finish(request: request, path: path, status: 404, started: started, response: HTTPServerResponse(statusCode: 404, headers: ["Content-Type": "application/json"], body: json(["error": ["message": "Not found", "type": "invalid_request_error"]])), completion: completion)
            return
        }
        do {
            let chatRequest = try translator.decodeRequest(request.body, protocolType: protocolType, defaultModel: modelFromGeminiPath(path) ?? defaultModel)
            upstreamClient.send(chatRequest, routeGroupID: routeGroupID) { [weak self] result in
                guard let self = self else { return }
                switch result {
                case .success(let response):
                    do {
                        let body = try self.translator.encodeResponse(response, protocolType: protocolType)
                        var headers = ["Content-Type": "application/json"]
                        if chatRequest.stream {
                            let event = "data: \(String(data: body, encoding: .utf8) ?? "{}")\n\ndata: [DONE]\n\n"
                            finish(request: request, path: path, status: 200, started: started, response: HTTPServerResponse(statusCode: 200, headers: ["Content-Type": "text/event-stream", "Cache-Control": "no-cache", "Connection": "close"], body: Data(event.utf8)), completion: completion)
                        } else {
                            headers["Content-Length"] = String(body.count)
                            finish(request: request, path: path, status: 200, started: started, response: HTTPServerResponse(statusCode: 200, headers: headers, body: body), completion: completion)
                        }
                    } catch {
                        finish(request: request, path: path, status: 500, started: started, response: self.errorResponse(error), completion: completion)
                    }
                case .failure(let error):
                    finish(request: request, path: path, status: 502, started: started, response: self.errorResponse(error), completion: completion)
                }
            }
        } catch {
            finish(request: request, path: path, status: 400, started: started, response: errorResponse(error), completion: completion)
        }
    }

    private func finish(request: HTTPServerRequest, path: String, status: Int, started: Date, response: HTTPServerResponse, completion: @escaping (HTTPServerResponse) -> Void) {
        logHandler?(request.method, path, status, Date().timeIntervalSince(started), nil)
        completion(response)
    }

    private func send(_ response: HTTPServerResponse, over connection: NWConnection) {
        var headers = response.headers
        headers["Content-Length"] = String(response.body.count)
        headers["Connection"] = "close"
        var text = "HTTP/1.1 \(response.statusCode) \(reason(response.statusCode))\r\n"
        for (key, value) in headers { text += "\(key): \(value)\r\n" }
        text += "\r\n"
        var data = Data(text.utf8)
        data.append(response.body)
        connection.send(content: data, completion: .contentProcessed { _ in connection.cancel() })
    }

    private func modelList() -> Data {
        let names = modelNames.isEmpty ? [defaultModel].compactMap { $0 } : modelNames
        let values = names.map { ["id": $0, "object": "model", "created": 0, "owned_by": "magpie"] as [String: Any] }
        return json(["object": "list", "data": values])
    }

    private func modelFromGeminiPath(_ path: String) -> String? {
        guard path.hasPrefix("/v1beta/models/"), let value = path.split(separator: "/").last else { return nil }
        return String(value).replacingOccurrences(of: ":generateContent", with: "")
    }

    private func json(_ value: [String: Any]) -> Data { (try? JSONSerialization.data(withJSONObject: value, options: [])) ?? Data() }
    private func errorResponse(_ error: Error) -> HTTPServerResponse { HTTPServerResponse(statusCode: 502, headers: ["Content-Type": "application/json"], body: json(["error": ["message": String(describing: error), "type": "upstream_error"]])) }
    private func reason(_ status: Int) -> String { [200: "OK", 400: "Bad Request", 404: "Not Found", 405: "Method Not Allowed", 500: "Internal Server Error", 502: "Bad Gateway"][status] ?? "Error" }
}
