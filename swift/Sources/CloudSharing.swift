#if PERSONAL && SAIL_CLOUD
import CloudKit
import SwiftUI

extension LibraryApp {
    var sharedZone: CKRecordZone.ID? {
        guard let cloudZone, let shareOwner, !shareOwner.isEmpty, !cloudZone.isEmpty else { return nil }
        return .init(zoneName: cloudZone, ownerName: shareOwner)
    }

    var cachedGrant: URL { folder.appending(path: "share-grant") }
    var accountFile: URL { folder.appending(path: "cloud-account") }

    func verifyAccount(_ name: String) throws {
        guard (try? String(contentsOf: accountFile, encoding: .utf8)) == name else { throw SharingError.account }
    }

    func checkGrant(allowOffline: Bool) async throws -> ShareGrant {
        guard let zone = sharedZone else { throw SharingError.invalid }
        let container = CKContainer.default()
        var verified = false
        do {
            let account = try await container.userRecordID().recordName
            try verifyAccount(account)
            verified = true
            let share = try await CloudSharing.fetch(zone, in: container.sharedCloudDatabase)
            let grant = try ShareGrant.resolve(share)
            guard try await container.userRecordID().recordName == account else { throw SharingError.account }
            try grant.rawValue.write(to: cachedGrant, atomically: true, encoding: .utf8)
            return grant
        } catch let error as CKError where [.networkFailure, .networkUnavailable].contains(error.code) {
            guard allowOffline, verified, let raw = try? String(contentsOf: cachedGrant, encoding: .utf8),
                  let grant = ShareGrant(rawValue: raw) else { throw error }
            return grant
        } catch let error as CKError where error.code == .notAuthenticated {
            try? FileManager.default.removeItem(at: cachedGrant)
            throw SharingError.account
        } catch let error as CKError where [.zoneNotFound, .unknownItem, .permissionFailure, .userDeletedZone].contains(error.code) {
            try? FileManager.default.removeItem(at: cachedGrant)
            throw SharingError.unavailable
        } catch let error as SharingError {
            try? FileManager.default.removeItem(at: cachedGrant)
            throw error
        }
    }
}

@MainActor
enum CloudSharing {
    static func fetch(_ zone: CKRecordZone.ID, in db: CKDatabase) async throws -> CKShare {
        let id = CKRecord.ID(recordName: CKRecordNameZoneWideShare, zoneID: zone)
        guard let share = try await db.record(for: id) as? CKShare else { throw SharingError.invalid }
        return share
    }

    // Only the owner can publish a definition. Never execute a replacement
    // written by a data editor or implicitly update an installed definition.
    static func definition(_ record: CKRecord, zone: CKRecordZone.ID) throws -> Data {
        guard record.recordID.zoneID == zone, record.recordID.recordName == "definition",
              record.recordType == "SailRow",
              record.lastModifiedUserRecordID?.recordName == zone.ownerName,
              let data = record.encryptedValues["rowV2"] as? Data, data.count <= 900_000 else {
            throw SharingError.invalid
        }
        return data
    }

    static func prepare(_ app: LibraryApp) async throws -> CKShare {
        guard !app.isParticipant, let name = app.cloudZone, app.syncEnabled != false else { throw SharingError.invalid }
        let session = UUID().uuidString
        try await DocumentCommand(op: "open", path: app.file.path(percentEncoded: false), session: session).execute()
        defer { Task.detached { _ = try? DocumentCommand(op: "close", session: session).run() } }
        let workspace = CloudWorkspace.shared(app)
        await workspace.refresh(app, session: session, force: true)
        if let message = workspace.issue { throw WorkspaceError(message: message) }
        let status = try await SyncCommand(op: "status").run(session)
        guard status.pending.isEmpty, status.conflicts.isEmpty else {
            throw WorkspaceError(message: "Finish syncing changes before sharing this app.")
        }
        let container = CKContainer.default()
        try app.verifyAccount(try await container.userRecordID().recordName)
        let db = container.privateCloudDatabase
        let zone = CKRecordZone.ID(zoneName: name)
        do {
            let share = try await fetch(zone, in: db)
            guard share.publicPermission == .none else { throw SharingError.invalid }
            return share
        } catch let error as CKError where error.code == .unknownItem {
            let definition = try await Task.detached { try DocumentCommand(op: "definition", session: session).run().data }.value
            guard let definition, definition.count <= 900_000 else {
                throw WorkspaceError(message: "This app’s design is too large to share.")
            }
            let id = CKRecord.ID(recordName: "definition", zoneID: zone)
            let record: CKRecord
            do {
                record = try await db.record(for: id)
                guard record.recordType == "SailRow" else { throw SharingError.invalid }
            } catch let error as CKError where error.code == .unknownItem {
                record = CKRecord(recordType: "SailRow", recordID: id)
            }
            record.encryptedValues["rowV2"] = definition as NSData
            let share = CKShare(recordZoneID: zone)
            share.publicPermission = .none
            share[CKShare.SystemFieldKey.title] = app.name as NSString
            try app.verifyAccount(try await container.userRecordID().recordName)
            let response = try await db.modifyRecords(saving: [record, share], deleting: [], savePolicy: .ifServerRecordUnchanged, atomically: true)
            for result in response.saveResults.values { _ = try result.get() }
            return try await fetch(zone, in: db)
        }
    }

    static func join(_ metadata: CKShare.Metadata, library: AppLibrary) async throws -> LibraryApp {
        let container = CKContainer.default()
        guard metadata.containerIdentifier == container.containerIdentifier,
              metadata.share.recordID.recordName == CKRecordNameZoneWideShare,
              metadata.share.publicPermission == .none, metadata.participantRole == .privateUser else {
            throw SharingError.invalid
        }
        let account = try await container.userRecordID().recordName
        let accepted = metadata.participantStatus == .accepted ? metadata.share : try await container.accept(metadata)
        let zone = accepted.recordID.zoneID
        let db = container.sharedCloudDatabase
        let share = try await fetch(zone, in: db)
        let grant = try ShareGrant.resolve(share)
        let record = try await db.record(for: .init(recordName: "definition", zoneID: zone))
        let data = try definition(record, zone: zone)
        guard try await container.userRecordID().recordName == account else { throw SharingError.account }
        if var app = library.entries.first(where: { $0.sharedZone == zone }) {
            try app.verifyAccount(account)
            app.hidden = false
            library.store(app)
            return app
        }
        let title = share[CKShare.SystemFieldKey.title] as? String ?? "Shared app"
        var app = LibraryApp(name: library.uniqueName(title), icon: .document, source: .document,
                             cloudZone: zone.zoneName, shareOwner: zone.ownerName, syncEnabled: true)
        let folder = app.folder
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        do {
            let path = app.file.path(percentEncoded: false)
            try await DocumentCommand(op: "install-shared", path: path, body: data).execute()
            try await DocumentCommand(op: "inspect", path: path).execute()
            try account.write(to: app.accountFile, atomically: true, encoding: .utf8)
            try grant.rawValue.write(to: app.cachedGrant, atomically: true, encoding: .utf8)
            guard !library.entries.contains(where: { $0.sharedZone == zone }) else { throw SharingError.invalid }
            app.name = library.uniqueName(title)
            library.store(app)
            return app
        } catch {
            try? FileManager.default.removeItem(at: folder)
            throw error
        }
    }
}
#endif
