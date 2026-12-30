#if PERSONAL
import Foundation
import Halyard

struct DesignSession: Sendable {
    let id = UUID().uuidString.lowercased()
    let destination = URL.temporaryDirectory.appending(path: UUID().uuidString + ".rela")
    let capabilities: String

    struct State: Decodable, Sendable {
        let changes: [SchemaChange]
        let features: [DesignFeature]
        let schema: DesignSchema
        let name: String
    }

    func read<T: Decodable & Sendable>(_ op: String, path: String? = nil, body: Data? = nil) async throws -> T {
        try await Task.detached {
            let cmd = DocumentCommand(op: op, session: id, route: path, body: body, capabilities: capabilities)
            return try JSONDecoder().decode(T.self, from: cmd.run().data ?? Data())
        }.value
    }

    func page(_ path: String) async throws -> Page { try await read("designer-page", path: path) }
    func submit(_ s: Submit) async throws -> Outcome {
        try await read("designer-submit", body: JSONEncoder().encode(s))
    }
}
#endif
