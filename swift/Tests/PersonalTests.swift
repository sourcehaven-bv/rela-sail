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
    #expect(command.fields == note.fields && command.id == note.id)
    note.state.token = command.token
    note.fields["text"] = "New body"
    let update = try NoteRecord.encode(note)
    #expect(update.recordID == record.recordID)
    #expect(update.encryptedValues["encryptedPayload"] is Data)
    #expect(update["payload"] == nil)
    #expect(try NoteRecord.decode(update).fields == note.fields)
    note.id = PersonalNote().id
    #expect(throws: WorkspaceError.self) { try NoteRecord.encode(note) }
}

@Test func legacyNoteUpgrade() throws {
    var note = PersonalNote()
    let id = CKRecord.ID(recordName: note.id, zoneID: NoteRecord.zone)
    let legacy = CKRecord(recordType: "SailNote", recordID: id)
    legacy["payload"] = try JSONEncoder().encode(note.fields)
    let incoming = try NoteRecord.decode(legacy)
    #expect(incoming.fields == note.fields)
    note.state.token = incoming.token
    note.fields["text"] = "Updated"
    let migrated = try NoteRecord.encode(note)
    #expect(migrated.recordID == id)
    #expect(migrated["payload"] == nil)
    #expect(migrated.changedKeys().contains("payload"))
    #expect(try NoteRecord.decode(migrated).fields == note.fields)

    // A corrupt encrypted payload must never silently select an old value.
    legacy.encryptedValues["encryptedPayload"] = try JSONEncoder().encode(note.fields) as NSData
    #expect(try NoteRecord.decode(legacy).fields == note.fields)
    legacy.encryptedValues["encryptedPayload"] = Data([0xff]) as NSData
    #expect(throws: DecodingError.self) { try NoteRecord.decode(legacy) }
}
#endif
