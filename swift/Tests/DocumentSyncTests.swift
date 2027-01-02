#if PERSONAL
import Foundation
import Testing
import CloudKit

@Test func participantGrants() throws {
    func grant(_ permission: CKShare.ParticipantPermission, status: CKShare.ParticipantAcceptanceStatus = .accepted,
               role: CKShare.ParticipantRole = .privateUser, publicAccess: CKShare.ParticipantPermission = .none) throws -> ShareGrant {
        try ShareGrant.resolve(publicAccess: publicAccess, role: role, status: status, permission: permission)
    }
    #expect(try grant(.readWrite) == .editor)
    #expect(try grant(.readOnly) == .viewer)
    #expect(throws: SharingError.self) { try grant(.none) }
    #expect(throws: SharingError.self) { try grant(.readWrite, status: .pending) }
    #expect(throws: SharingError.self) { try grant(.readWrite, status: .removed) }
    #expect(throws: SharingError.self) { try grant(.readWrite, role: .publicUser) }
    #expect(throws: SharingError.self) { try grant(.readWrite, publicAccess: .readOnly) }
}

@Test func genericCloudRows() throws {
    let zone = CKRecordZone.ID(zoneName: UUID().uuidString)
    let id = CKRecord.ID(recordName: "row", zoneID: zone)
    let record = CKRecord(recordType: "SailRow", recordID: id)
    #expect(throws: WorkspaceError.self) { try CloudPayload.read(record, zone: zone, shape: "tasks") }
    var row = SyncRow(id: "TAS-A", type: "task", fields: ["p:count": "0", "p:done": "false", "body": "\"Hi\""])
    try CloudPayload(shape: "tasks", data: row).write(record)
    #expect(record["rowV2"] == nil)
    #expect(try CloudPayload.read(record, zone: zone, shape: "tasks").data.fields == row.fields)
    #expect(throws: WorkspaceError.self) { try CloudPayload.read(record, zone: zone, shape: "notes") }
    #expect(throws: WorkspaceError.self) { try CloudPayload.read(record, zone: CKRecordZone.ID(zoneName: "other"), shape: "tasks") }
    row.fields = nil
    try CloudPayload(shape: "tasks", data: row).write(record)
    #expect(try CloudPayload.read(record, zone: zone, shape: "tasks").data.fields == nil)
}

@Test func seededDocumentExchange() async throws {
    let dir = URL.temporaryDirectory.appending(path: UUID().uuidString)
    try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: false)
    defer { try? FileManager.default.removeItem(at: dir) }
    let source = UUID().uuidString, peer = UUID().uuidString
    defer {
        for session in [source, peer] { _ = try? DocumentCommand(op: "close", session: session).run() }
    }
    for session in [source, peer] {
        let path = dir.appending(path: session + ".rela").path(percentEncoded: false)
        try await DocumentCommand(op: "create", path: path, template: "tasks", example: true, joining: session == peer).execute()
        try await DocumentCommand(op: "open", path: path, session: session).execute()
    }
    let initial = try await SyncCommand(op: "status").run(source)
    #expect(initial.pending.count == 7)
    #expect(initial.pending.filter { $0.data.to != nil }.count == 3)
    let empty = try await SyncCommand(op: "status").run(peer)
    #expect(empty.pending.isEmpty)
    var records = initial.pending.sorted { $0.data.priority < $1.data.priority }
    for index in records.indices { records[index].token = UUID().uuidString }
    try await SyncCommand(op: "receive", shape: initial.shape, records: records).run(peer)
    let received = try await SyncCommand(op: "status").run(peer)
    #expect(received.pending.isEmpty)
    #expect(received.conflicts.isEmpty)
}
#endif
