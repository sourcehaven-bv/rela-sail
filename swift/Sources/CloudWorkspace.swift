#if PERSONAL
import SwiftUI
import CloudKit

// One driver per local document, including when several windows are open.
@MainActor @Observable
final class CloudWorkspace {
    private static var open: [UUID: CloudWorkspace] = [:]
    static func shared(_ app: LibraryApp) -> CloudWorkspace {
        if let existing = open[app.id] { return existing }
        let workspace = CloudWorkspace()
        open[app.id] = workspace
        return workspace
    }

    var issue: String?
    private(set) var accessRevision = UUID()
    private(set) var grant: String?

    func invalidateAccess(_ app: LibraryApp) {
        do { try DocumentCommand(op: "invalidate-share", path: app.file.path(percentEncoded: false)).run() }
        catch { issue = error.localizedDescription }
        grant = nil
        cursor = nil
        conflicts = []
        nextFetch = .distantPast
        accessRevision = UUID()
    }

    func authorize(_ app: LibraryApp) async throws -> String? {
        guard app.isParticipant else { return nil }
        #if SAIL_CLOUD
        do {
            let current = try await app.checkGrant(allowOffline: true).rawValue
            if let grant, current != grant { invalidateAccess(app) }
            grant = current
            return current
        } catch {
            if grant != nil { invalidateAccess(app) }
            throw error
        }
        #else
        throw WorkspaceError(message: "Open shared apps with the iCloud version of Sail.")
        #endif
    }

    private(set) var conflicts = [SyncConflict]()
    private var shape = ""
    private var running = false
    private var cursor: CKServerChangeToken?
    private var currentZone: String?
    private var nextFetch = Date.distantPast
    private var lastUpload = Date.distantPast

    func resolve(_ choice: SyncConflict, keys: Set<String>, session: String) async throws {
        try await SyncCommand(op: "resolve", shape: shape, choice: choice, keys: Array(keys)).run(session)
        conflicts = try await SyncCommand(op: "status").run(session).conflicts
        nextFetch = .distantPast
    }

    func refresh(_ app: LibraryApp, session: String, force: Bool = false) async {
        guard !running else { return }
        running = true
        defer { running = false }
        do {
            let state = try await SyncCommand(op: "status").run(session)
            if shape != state.shape {
                cursor = nil
                nextFetch = .distantPast
            }
            shape = state.shape
            conflicts = state.conflicts
            #if SAIL_CLOUD
            if let zoneName = app.cloudZone, app.syncEnabled != false {
                if currentZone != zoneName { currentZone = zoneName; cursor = nil; nextFetch = .distantPast }
                guard force || Date() >= nextFetch || (!state.pending.isEmpty && Date().timeIntervalSince(lastUpload) > 5) else { return }
                nextFetch = Date().addingTimeInterval(25)
                lastUpload = Date()
                if app.isParticipant {
                    do {
                        let current = try await app.checkGrant(allowOffline: false)
                        guard current.rawValue == grant else { invalidateAccess(app); return }
                    } catch let error as SharingError {
                        invalidateAccess(app)
                        throw error
                    } catch let error as CKError where error.code == .notAuthenticated {
                        invalidateAccess(app)
                        throw error
                    }
                }
                try await exchange(app, session: session, zone: app.sharedZone ?? CKRecordZone.ID(zoneName: zoneName))
                conflicts = try await SyncCommand(op: "status").run(session).conflicts
            }
            #endif
            issue = nil
        } catch is CancellationError {
        } catch {
            if !Task.isCancelled { issue = error.localizedDescription }
        }
    }

    #if SAIL_CLOUD
    private func exchange(_ app: LibraryApp, session: String, zone: CKRecordZone.ID) async throws {
        let container = CKContainer.default()
        let accountURL = app.folder.appending(path: "cloud-account")
        let user = try await container.userRecordID().recordName
        let db = app.isParticipant ? container.sharedCloudDatabase : container.privateCloudDatabase
        if FileManager.default.fileExists(atPath: accountURL.path(percentEncoded: false)) {
            guard try String(contentsOf: accountURL, encoding: .utf8) == user else {
                throw WorkspaceError(message: "Sign in with the original iCloud account to sync this app.")
            }
        } else {
            try user.write(to: accountURL, atomically: true, encoding: .utf8)
        }
        let ready = app.folder.appending(path: "zone-ready")
        if !app.isParticipant && cursor == nil && zone.zoneName == app.id.uuidString && !FileManager.default.fileExists(atPath: ready.path(percentEncoded: false)) {
            _ = try await db.save(CKRecordZone(zoneID: zone))
            // Bind an empty zone to its schema before a second app can join.
            let marker = CKRecord(recordType: "SailRow", recordID: .init(recordName: "schema", zoneID: zone))
            marker.encryptedValues["rowV2"] = Data(shape.utf8) as NSData
            do {
                _ = try await db.save(marker)
            } catch let error as CKError where error.code == .serverRecordChanged {
                // A previous launch may have saved the marker before closing.
                // The initial pull below validates the existing value.
            }
            try Data().write(to: ready, options: .atomic)
        }
        try await pull(db, session: session, zone: zone, account: user)
        let state = try await SyncCommand(op: "status").run(session)
        if app.isParticipant && grant != ShareGrant.editor.rawValue {
            if !state.pending.isEmpty || !state.conflicts.isEmpty {
                throw WorkspaceError(message: "Your unsent edits are kept on this device. Ask the owner for editing access to sync them.")
            }
            return
        }
        for pending in state.pending.sorted(by: { $0.data.priority < $1.data.priority }) {
            try Task.checkCancellation()
            let id = CKRecord.ID(recordName: pending.name, zoneID: zone)
            let record: CKRecord
            if let token = pending.token {
                record = try await db.record(for: id)
                if record.recordChangeTag != token {
                    // Fetch the complete change set, including any linked rows.
                    nextFetch = .distantPast
                    return
                }
            } else {
                record = CKRecord(recordType: "SailRow", recordID: id)
            }
            try Task.checkCancellation()
            guard try await container.userRecordID().recordName == user else {
                throw WorkspaceError(message: "Your iCloud account changed. Sync paused.")
            }
            try CloudPayload(shape: shape, data: pending.data).write(record)
            do {
                let response = try await db.modifyRecords(saving: [record], deleting: [], savePolicy: .ifServerRecordUnchanged)
                guard let saved = try response.saveResults[id]?.get(), let tag = saved.recordChangeTag else {
                    throw WorkspaceError(message: "No iCloud receipt. Changes remain on this device.")
                }
                var sent = pending
                sent.token = tag
                try await SyncCommand(op: "ack", shape: shape, records: [sent], previous: pending.token).run(session)
            } catch let error as CKError where error.code == .serverRecordChanged {
                nextFetch = .distantPast
                return
            }
        }
    }

    private func pull(_ db: CKDatabase, session: String, zone: CKRecordZone.ID, account: String) async throws {
        var next = cursor
        var latest: [String: SyncRecord] = [:]
        var verified = cursor != nil
        do {
            while true {
                try Task.checkCancellation()
                let page = try await db.recordZoneChanges(inZoneWith: zone, since: next)
                guard page.deletions.allSatisfy({ $0.recordID.recordName == CKRecordNameZoneWideShare }) else {
                    throw WorkspaceError(message: "Records were removed outside Sail. Local copies were kept.")
                }
                for result in page.modificationResultsByID.values {
                    let record = try result.get().record
                    if record is CKShare || record.recordID.recordName == "definition" { continue }
                    if record.recordID.recordName == "schema" {
                        guard record.recordType == "SailRow",
                              record.encryptedValues["rowV2"] as? Data == Data(shape.utf8) else {
                            throw WorkspaceError(message: "The two apps have different structures. Sync paused.")
                        }
                        verified = true
                        continue
                    }
                    let incoming = try CloudPayload.read(record, zone: zone, shape: shape)
                    latest[incoming.name] = incoming
                }
                next = page.changeToken
                if !page.moreComing { break }
            }
        } catch let error as CKError where error.code == .changeTokenExpired {
            cursor = nil
            throw error
        }
        try Task.checkCancellation()
        guard try await CKContainer.default().userRecordID().recordName == account else {
            throw WorkspaceError(message: "Your iCloud account changed. Sync paused.")
        }
        guard verified else { throw WorkspaceError(message: "Waiting for the first device to finish setting up sync.") }
        if !latest.isEmpty {
            let ordered = latest.values.sorted { $0.data.priority < $1.data.priority }
            try await SyncCommand(op: "receive", shape: shape, records: ordered).run(session)
        }
        cursor = next
    }
    #endif
}

struct SyncReview: View {
    let choice: SyncConflict
    let workspace: CloudWorkspace
    let session: String
    @Environment(\.dismiss) private var dismiss
    @State private var remote = Set<String>()
    @State private var saving = false
    @State private var problem: String?

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Text(choice.title ?? choice.local.id).font(.headline)
                    Text("Choose the value to keep for each change.").foregroundStyle(.secondary)
                }
                ForEach(choice.keys, id: \.self) { key in
                    Section(choice.labels?[key] ?? choice.local.label(key)) {
                        option(key, cloud: false)
                        option(key, cloud: true)
                    }
                }
                if let problem { Text(problem).foregroundStyle(.red) }
            }
            .formStyle(.grouped)
            .navigationTitle("Resolve changes")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel", systemImage: "xmark") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save", systemImage: "checkmark") {
                        saving = true
                        Task {
                            defer { saving = false }
                            do {
                                try await workspace.resolve(choice, keys: remote, session: session)
                                dismiss()
                            } catch { problem = error.localizedDescription }
                        }
                    }
                }
            }
            .disabled(saving)
        }
        .interactiveDismissDisabled(saving)
        #if os(macOS)
        .frame(minWidth: 450, minHeight: 420)
        #endif
    }

    private func option(_ key: String, cloud: Bool) -> some View {
        let selected = remote.contains(key) == cloud
        return Button {
            if cloud { remote.insert(key) } else { remote.remove(key) }
        } label: {
            HStack {
                VStack(alignment: .leading, spacing: 5) {
                    Label(cloud ? "iCloud" : "This device", systemImage: cloud ? "icloud" : "internaldrive")
                        .foregroundStyle(.secondary).font(.subheadline)
                    Text(verbatim: (cloud ? choice.remote : choice.local).display(key, labels: choice.labels)).fixedSize(horizontal: false, vertical: true)
                }
                Spacer()
                Image(systemName: selected ? "checkmark.circle.fill" : "circle").foregroundStyle(selected ? Color.accentColor : .secondary)
            }
            .contentShape(Rectangle())
        }.buttonStyle(.plain).accessibilityAddTraits(selected ? .isSelected : [])
    }
}
#endif
