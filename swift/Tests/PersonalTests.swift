#if PERSONAL
import Foundation
import Testing

@Test func twoPersonalDevices() async throws {
    let core = PersonalCore.shared
    let root = URL.temporaryDirectory.appending(path: UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: root) }
    let mac = root.appending(path: "Mac with spaces").path(percentEncoded: false)
    let phone = root.appending(path: "phone").path(percentEncoded: false)
    let id = PersonalNote().id
    func call(_ command: PersonalCommand) async throws -> PersonalNote {
        let response = try await core.execute(command)
        return try #require(response.notes?.first)
    }
    _ = try await core.execute(.init(op: "open", path: mac))
    var fields = ["title": "Café", "text": "", "archive": "no"]
    let created = try await call(.init(op: "save", id: id, fields: fields))
    #expect(FileManager.default.fileExists(atPath: root.appending(path: "Mac with spaces/Personal.rela").path(percentEncoded: false)))
    #expect(created.pending && created.fields == fields)
    _ = try await call(.init(op: "ack", id: id, fields: fields, token: "1"))

    _ = try await core.execute(.init(op: "open", path: phone))
    let imported = try await call(.init(op: "receive", id: id, fields: fields, token: "1"))
    #expect(!imported.pending && imported.id == id)
    fields["text"] = "One\nTwo"
    let sent = try await call(.init(op: "save", id: id, fields: fields, expected: imported.fields))
    fields["text"] = "Edited during upload"
    _ = try await call(.init(op: "save", id: id, fields: fields, expected: sent.fields))
    let ack = try await call(.init(op: "ack", id: id, fields: sent.fields, token: "2", previous: "1"))
    #expect(ack.pending && ack.fields == fields)

    let old = try await call(.init(op: "open", path: mac))
    var edit = old.fields
    edit["title"] = "Mac"
    _ = try await call(.init(op: "save", id: id, fields: edit, expected: old.fields))
    let merged = try await call(.init(op: "receive", id: id, fields: sent.fields, token: "2"))
    #expect(merged.pending && merged.fields["title"] == "Mac" && merged.fields["text"] == "One\nTwo")
    edit["title"] = "Competing title"
    _ = try await call(.init(op: "receive", id: id, fields: edit, token: "3"))
    let conflict = try await call(.init(op: "open", path: mac))
    #expect(!conflict.pending && conflict.state.conflicts == ["title"])
    let resolved = try await call(.init(op: "resolve", id: id, token: "3", remote: ["title"]))
    #expect(!resolved.pending && resolved.fields == edit)
    _ = try await core.execute(.init(op: "close"))
}
#endif

#if PERSONAL
import CloudKit

@Test func cloudRecordRoundTrip() throws {
    var note = PersonalNote()
    note.fields["title"] = "Example"
    let record = try NoteRecord.encode(note)
    #expect(record["payload"] == nil)
    #expect(record.encryptedValues["encryptedPayload"] is Data)
    let command = try NoteRecord.decode(record)
    #expect(command == note.fields && record.recordID.recordName == note.id)
    note.state.token = NoteRecord.token(record)
    note.fields["text"] = "New body"
    let update = try NoteRecord.encode(note)
    #expect(update.recordID == record.recordID)
    #expect(update.encryptedValues["encryptedPayload"] is Data)
    #expect(update["payload"] == nil)
    #expect(try NoteRecord.decode(update) == note.fields)
    note.id = PersonalNote().id
    #expect(throws: WorkspaceError.self) { try NoteRecord.encode(note) }
}

@Test func legacyNoteUpgrade() throws {
    var note = PersonalNote()
    let id = CKRecord.ID(recordName: note.id, zoneID: NoteRecord.zone)
    let legacy = CKRecord(recordType: "SailNote", recordID: id)
    legacy["payload"] = try JSONEncoder().encode(note.fields)
    let incoming = try NoteRecord.decode(legacy)
    #expect(incoming == note.fields)
    note.state.token = NoteRecord.token(legacy)
    note.fields["text"] = "Updated"
    let migrated = try NoteRecord.encode(note)
    #expect(migrated.recordID == id)
    #expect(migrated["payload"] == nil)
    #expect(migrated.changedKeys().contains("payload"))
    #expect(try NoteRecord.decode(migrated) == note.fields)

    // A corrupt encrypted payload must never silently select an old value.
    legacy.encryptedValues["encryptedPayload"] = try JSONEncoder().encode(note.fields) as NSData
    #expect(try NoteRecord.decode(legacy) == note.fields)
    legacy.encryptedValues["encryptedPayload"] = Data([0xff]) as NSData
    #expect(throws: DecodingError.self) { try NoteRecord.decode(legacy) }
}

@Test func genericCloudRows() throws {
    let zone = CKRecordZone.ID(zoneName: UUID().uuidString)
    let id = CKRecord.ID(recordName: "row", zoneID: zone)
    let record = CKRecord(recordType: "SailRow", recordID: id)
    var row = SyncRow(id: "TAS-A", type: "task", fields: ["p:count": "0", "p:done": "false", "body": "\"Hi\""])
    try CloudPayload(shape: "tasks", data: row).write(record)
    #expect(record["rowV2"] == nil)
    #expect(try CloudPayload.read(record, zone: zone, shape: "tasks").data.fields == row.fields)
    #expect(throws: WorkspaceError.self) { try CloudPayload.read(record, zone: zone, shape: "notes") }
    #expect(throws: WorkspaceError.self) { try CloudPayload.read(record, zone: NoteRecord.zone, shape: "tasks") }
    row.fields = nil
    try CloudPayload(shape: "tasks", data: row).write(record)
    #expect(try CloudPayload.read(record, zone: zone, shape: "tasks").data.fields == nil)
}

@Test func importedNoteThroughDocumentBridge() async throws {
    let path = URL.temporaryDirectory.appending(path: UUID().uuidString + ".rela").path(percentEncoded: false)
    let session = UUID().uuidString.lowercased()
    try await DocumentCommand(op: "create", path: path, template: "notes").execute()
    defer {
        try? FileManager.default.removeItem(atPath: path)
        try? FileManager.default.removeItem(atPath: path + ".sync")
    }
    try await DocumentCommand(op: "open", path: path, session: session).execute()
    defer { _ = try? DocumentCommand(op: "close", session: session).run() }
    let initial = try await SyncCommand(op: "status").run(session)
    var note = PersonalNote()
    note.fields = ["title": "Plan", "text": "**Today**", "archive": "no"]
    let record = try NoteRecord.encode(note)
    var incoming = try CloudPayload.read(record, zone: NoteRecord.zone, shape: initial.shape)
    incoming.token = "revision"
    try await SyncCommand(op: "receive", shape: initial.shape, records: [incoming]).run(session)
    let next = try await SyncCommand(op: "status").run(session)
    #expect(next.pending.isEmpty)
    #expect(next.conflicts.isEmpty)
}

// V1 fixtures for testing upgrades. Production code only reads old records.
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

extension NoteRecord {
    // Only system fields are archived. The note payload remains editable in rela.
    static func token(_ record: CKRecord) -> String {
        let encoder = NSKeyedArchiver(requiringSecureCoding: true)
        record.encodeSystemFields(with: encoder)
        encoder.finishEncoding()
        return encoder.encodedData.base64EncodedString()
    }

    static func encode(_ note: PersonalNote) throws -> CKRecord {
        let id = CKRecord.ID(recordName: note.id, zoneID: zone)
        let record: CKRecord
        if let previous = note.state.token {
            guard let data = Data(base64Encoded: previous),
                  let restored = CKRecord(coder: try NSKeyedUnarchiver(forReadingFrom: data)),
                  restored.recordID == id, restored.recordType == "SailNote" else {
                throw WorkspaceError(message: "Unable to restore the iCloud record version.")
            }
            record = restored
            // The archive contains only system fields. Explicitly delete any
            // legacy value on the server in the same conditional update.
            record["payload"] = nil
        } else {
            record = CKRecord(recordType: "SailNote", recordID: id)
        }
        record.encryptedValues["encryptedPayload"] = try JSONEncoder().encode(note.fields) as NSData
        return record
    }
}
#endif
