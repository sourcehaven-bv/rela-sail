#if PERSONAL
import Foundation
import CloudKit

struct WorkspaceError: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

struct SyncRow: Codable, Sendable {
    let id: String
    let type: String
    var to: String?
    var fields: [String: String]?

    var priority: Int {
        if fields == nil { return to == nil ? 3 : 1 }
        return to == nil ? 0 : 2
    }

    func display(_ key: String) -> String {
        guard let fields else { return "Deleted" }
        if key == "record" {
            return fields.keys.sorted().map { "\(label($0))  \(display($0))" }.joined(separator: "\n")
        }
        guard let raw = fields[key] else { return "Empty" }
        let text = (try? JSONDecoder().decode(String.self, from: Data(raw.utf8))) ?? raw
        return text.isEmpty ? "Empty" : text
    }

    func label(_ key: String) -> String {
        if key == "body" { return "Description" }
        if key == "record" { return "Record" }
        return String(key.dropFirst(2)).replacingOccurrences(of: "_", with: " ").capitalized
    }
}

struct SyncConflict: Codable, Identifiable, Sendable {
    let name, token, version: String
    let local, remote: SyncRow
    let keys: [String]
    var id: String { name + token + version }
}

struct SyncRecord: Codable, Sendable {
    let name: String
    var token: String?
    let data: SyncRow
}

struct SyncState: Decodable, Sendable {
    let shape: String
    let pending: [SyncRecord]
    let conflicts: [SyncConflict]
}

struct SyncCommand: Encodable, Sendable {
    let op: String
    var shape: String?
    var records: [SyncRecord]?
    var previous: String?
    var choice: SyncConflict?
    var keys: [String]?

    @discardableResult
    func run(_ session: String) async throws -> SyncState {
        try await Task.detached {
            let call = DocumentCommand(op: "sync", session: session, body: try JSONEncoder().encode(self))
            return try JSONDecoder().decode(SyncState.self, from: call.run().data ?? Data())
        }.value
    }
}

// One independently versioned encrypted record per entity or relation.
// A deleted row remains a tombstone so a device returning offline edits
// can distinguish a deletion from a record it has never seen.
struct CloudPayload: Codable {
    let shape: String
    let data: SyncRow

    func write(_ record: CKRecord) throws {
        let bytes = try JSONEncoder().encode(self)
        guard bytes.count <= 900_000 else { throw WorkspaceError(message: "This record is too large for iCloud sync.") }
        record.encryptedValues["rowV2"] = bytes as NSData
        if record.recordType == "SailNote" {
            // Once migrated, never leave a stale or plaintext V1 copy.
            record["payload"] = nil
            record.encryptedValues["encryptedPayload"] = nil
        }
    }

    static func read(_ record: CKRecord, zone: CKRecordZone.ID, shape: String) throws -> SyncRecord {
        guard record.recordID.zoneID == zone,
              record.recordType == "SailRow" || (record.recordType == "SailNote" && zone == NoteRecord.zone) else {
            throw WorkspaceError(message: "Unexpected iCloud record.")
        }
        let name = record.recordID.recordName
        if let bytes = record.encryptedValues["rowV2"] as? Data {
            let payload = try JSONDecoder().decode(Self.self, from: bytes)
            guard payload.shape == shape else { throw WorkspaceError(message: "The two apps have different structures. Sync paused.") }
            return SyncRecord(name: name, token: record.recordChangeTag, data: payload.data)
        }
        let fields = try NoteRecord.decode(record)
        guard let title = fields["title"], let text = fields["text"],
              ["yes", "no"].contains(fields["archive"] ?? "") else {
            throw WorkspaceError(message: "Incomplete legacy record.")
        }
        func quoted(_ value: String) throws -> String {
            String(decoding: try JSONEncoder().encode(value), as: UTF8.self)
        }
        var values = ["p:title": try quoted(title), "body": try quoted(text)]
        if fields["archive"] == "yes" { values["p:archived"] = "true" }
        return SyncRecord(name: name, token: record.recordChangeTag,
                          data: SyncRow(id: "NOT-" + name, type: "note", fields: values))
    }
}
#endif
