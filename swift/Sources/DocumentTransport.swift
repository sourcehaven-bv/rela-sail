#if PERSONAL
import Foundation

struct WorkspaceError: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

struct DocumentCommand: Encodable, Sendable {
    let op: String
    var path: String?
    var destination: String?
    var template: String?
    var example: Bool?
    var joining: Bool?
    var session: String?
    var request: String?
    var method: String?
    var route: String?
    var headers: [String: String]?
    var body: Data?
    var appName: String?
    var temporaryDirectory: String?
    var capabilities: String?
    var grant: String?

    struct Reply: Decodable, Sendable {
        var error: String?
        var status: Int?
        var headers: [String: String]?
        var data: Data?
        var done: Bool?
    }

    @discardableResult
    func run() throws -> Reply {
        let json = String(decoding: try JSONEncoder().encode(self), as: UTF8.self)
        guard let raw = json.withCString({ SailDocument(UnsafeMutablePointer(mutating: $0)) }) else {
            throw WorkspaceError(message: "No response from rela.")
        }
        defer { free(raw) }
        let reply = try JSONDecoder().decode(Reply.self, from: Data(bytes: raw, count: strlen(raw)))
        if let message = reply.error { throw WorkspaceError(message: message) }
        return reply
    }

    func execute() async throws {
        _ = try await Task.detached { try run() }.value
    }
}

// Only installed in Halyard sessions for an opaque, window-specific local
// origin. The document handler never listens on a port or receives a token.
@objc(SailDocumentProtocol)
final class SailDocumentProtocol: URLProtocol, @unchecked Sendable {
    private let id = UUID().uuidString
    private let lock = NSRecursiveLock()
    private var stopped = false

    override class func canInit(with request: URLRequest) -> Bool {
        request.url?.host?.hasSuffix(".sail.invalid") == true
    }

    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    private var session: String { String(request.url?.host?.split(separator: ".").first ?? "") }

    override func startLoading() {
        // Each stream can block waiting for a frame. Keep that work off the
        // main thread and Swift's cooperative executor.
        DispatchQueue.global(qos: .userInitiated).async { self.load() }
    }

    override func stopLoading() {
        lock.withLock { stopped = true }
        DispatchQueue.global(qos: .userInitiated).async { self.cancelRequest() }
    }

    private func cancelRequest() {
        _ = try? DocumentCommand(op: "cancel", session: session, request: id).run()
    }

    private func load() {
        defer { cancelRequest() }
        do {
            guard let url = request.url, url.scheme == "https",
                  url.host == session + ".sail.invalid", UUID(uuidString: session) != nil,
                  request.value(forHTTPHeaderField: "Authorization") == nil,
                  let parts = URLComponents(url: url, resolvingAgainstBaseURL: false) else {
                throw URLError(.badURL)
            }
            var body = request.httpBody
            if body == nil, let stream = request.httpBodyStream {
                stream.open()
                defer { stream.close() }
                var buffer = [UInt8](repeating: 0, count: 65536)
                var data = Data()
                while true {
                    let count = stream.read(&buffer, maxLength: buffer.count)
                    if count < 0 { throw stream.streamError ?? URLError(.cannotDecodeRawData) }
                    if count == 0 { break }
                    data.append(contentsOf: buffer.prefix(count))
                }
                body = data
            }
            let route = parts.percentEncodedPath + (parts.percentEncodedQuery.map { "?" + $0 } ?? "")
            try DocumentCommand(op: "start", session: session, request: id, method: request.httpMethod,
                                route: route, headers: request.allHTTPHeaderFields, body: body).run()
            while !lock.withLock({ stopped }) {
                let part = try DocumentCommand(op: "next", session: session, request: id).run()
                try lock.withLock {
                    guard !stopped else { return }
                    if let status = part.status {
                        guard let response = HTTPURLResponse(url: url, statusCode: status,
                                                             httpVersion: "HTTP/1.1", headerFields: part.headers) else {
                            throw URLError(.badServerResponse)
                        }
                        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
                    }
                    if let data = part.data { client?.urlProtocol(self, didLoad: data) }
                    if part.done == true { client?.urlProtocolDidFinishLoading(self) }
                }
                if part.done == true {
                    #if SAIL_GALLERY
                    if parts.path.hasSuffix("/page"), let path = parts.queryItems?.first(where: { $0.name == "path" })?.value {
                        Task { @MainActor in _ = Gallery.loaded.insert(path) }
                    }
                    #endif
                    return
                }
            }
        } catch {
            lock.withLock { if !stopped { client?.urlProtocol(self, didFailWithError: error) } }
        }
    }
}
#endif
