#if PERSONAL
import Foundation

struct PersonalNote: Decodable, Identifiable, Sendable {
    struct Checkpoint: Decodable, Sendable {
        var base: [String: String]?
        var token: String?
        var conflicts: [String]?
    }
    var id = UUID().uuidString.replacingOccurrences(of: "-", with: "")
    var fields = ["title": "", "text": "", "archive": "no"]
    var state = Checkpoint()
    var pending = false
}

struct PersonalCommand: Encodable, Sendable {
    var op: String
    var path: String?
    var id: String?
    var fields: [String: String]?
    var expected: [String: String]?
    var token: String?
    var previous: String?
    var remote: [String]?
}

struct WorkspaceError: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

// Serialize all requests off the UI thread, including document startup.
actor PersonalCore {
    static let shared = PersonalCore()
    private var revision = 0
    private var rows: [String: PersonalNote] = [:]

    struct Snapshot: Decodable, Sendable {
        var notes: [PersonalNote]?
        var error: String?
        var revision: Int?
    }

    func execute(_ command: PersonalCommand) throws -> Snapshot {
        let input = String(decoding: try JSONEncoder().encode(command), as: UTF8.self)
        guard let output = input.withCString({ SailCall(UnsafeMutablePointer(mutating: $0)) })
        else { throw WorkspaceError(message: "No response from rela.") }
        defer { free(output) }
        var result = try JSONDecoder().decode(Snapshot.self, from: Data(bytes: output, count: strlen(output)))
        if let message = result.error { throw WorkspaceError(message: message) }
        // Open and list are complete snapshots. Writes return only the changed row.
        if command.id == nil { rows.removeAll() }
        for note in result.notes ?? [] { rows[note.id] = note }
        result.notes = Array(rows.values)
        revision += 1
        result.revision = revision
        return result
    }
}
#endif
