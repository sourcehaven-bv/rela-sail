#if PERSONAL
import CloudKit
import Observation
#if SAIL_CLOUD
import Network
#if os(iOS)
import UIKit
#else
import AppKit
#endif
#endif

@MainActor @Observable
final class PersonalWorkspace: CKSyncEngineDelegate {
    static let shared = PersonalWorkspace()
    private(set) var notes: [PersonalNote] = []
    private(set) var ready = false
    private(set) var connected = false
    var issue: String?
    private var revision = 0
    private(set) var opening = false
    private var connecting = false
    private let folder = URL.applicationSupportDirectory.appending(path: "Sail/Personal")
    private let zone = NoteRecord.zone
    private var engine: CKSyncEngine?
    private var inFlight: [String: PersonalNote] = [:]
    private var stateURL: URL { folder.appending(path: "engine.json") }
    private var accountURL: URL { folder.appending(path: "account") }
    private var account: String?

    func open() async {
        guard !opening, !ready else { return }
        issue = nil
        opening = true
        defer { opening = false }
        do {
            try await perform(.init(op: "open", path: folder.path(percentEncoded: false)))
            ready = true
            #if SAIL_CLOUD
            if FileManager.default.fileExists(atPath: accountURL.path(percentEncoded: false)) { await connect() }
            #endif
        } catch { issue = error.localizedDescription }
    }

    func perform(_ command: PersonalCommand) async throws {
        let snapshot = try await PersonalCore.shared.execute(command)
        guard let next = snapshot.revision, next > revision else { return }
        revision = next
        notes = snapshot.notes ?? []
        if let engine { enqueue(engine) }
    }

    #if SAIL_CLOUD
    private let network = NWPathMonitor()
    private var monitoring = false

    // A cold launch can be offline before CloudKit can identify the account.
    // Retry that handshake when connectivity returns.
    private func watchNetwork() {
        guard !monitoring else { return }
        monitoring = true
        network.pathUpdateHandler = { [weak self] path in
            guard path.status == .satisfied else { return }
            Task { @MainActor in
                guard let self, self.engine == nil else { return }
                await self.resume()
            }
        }
        network.start(queue: DispatchQueue(label: "sail.personal.network"))
    }

    func restore() async {
        if FileManager.default.fileExists(atPath: accountURL.path(percentEncoded: false)) { await open() }
    }

    func resume() async {
        if connected { await refresh() }
        else if FileManager.default.fileExists(atPath: accountURL.path(percentEncoded: false)) { await connect() }
    }

    func connect() async {
        guard ready, engine == nil, !connecting else { return }
        watchNetwork()
        connecting = true
        defer { connecting = false }
        do {
            let container = CKContainer(identifier: NoteRecord.container)
            let user = try await container.userRecordID().recordName
            if FileManager.default.fileExists(atPath: accountURL.path(percentEncoded: false)) {
                guard try String(contentsOf: accountURL, encoding: .utf8) == user else {
                    throw WorkspaceError(message: "Sign in with the original iCloud account to sync these notes.")
                }
            } else {
                try user.write(to: accountURL, atomically: true, encoding: .utf8)
            }
            account = user
            #if os(iOS)
            UIApplication.shared.registerForRemoteNotifications()
            #else
            NSApplication.shared.registerForRemoteNotifications()
            #endif
            let state = FileManager.default.fileExists(atPath: stateURL.path(percentEncoded: false))
                ? try JSONDecoder().decode(CKSyncEngine.State.Serialization.self, from: Data(contentsOf: stateURL)) : nil
            let sync = CKSyncEngine(.init(database: container.privateCloudDatabase,
                                          stateSerialization: state, delegate: self))
            engine = sync
            if state == nil { sync.state.add(pendingDatabaseChanges: [.saveZone(CKRecordZone(zoneID: zone))]) }
            connected = true
            issue = nil
            enqueue(sync)
            await refresh()
        } catch { issue = error.localizedDescription }
    }

    func refresh() async {
        guard let engine else { return }
        do {
            issue = nil
            enqueue(engine)
            try await engine.fetchChanges()
            if self.engine === engine { try await engine.sendChanges() }
            #if targetEnvironment(simulator)
            if self.engine === engine { try await checkSimulatorZone(engine) }
            #endif
        } catch { issue = error.localizedDescription }
    }

    #if targetEnvironment(simulator)
    // Two simulators on one Mac can miss each other's database notifications
    // even on manual fetch. Read the zone delta directly while testing.
    private var simulatorCursor: CKServerChangeToken?
    private var checkingZone = false

    private func checkSimulatorZone(_ sync: CKSyncEngine) async throws {
        guard !checkingZone else { return }
        checkingZone = true
        defer { checkingZone = false }
        let container = CKContainer(identifier: NoteRecord.container)
        guard try await container.userRecordID().recordName == account else { return }
        while engine === sync {
            let page: (modificationResultsByID: [CKRecord.ID: Result<CKDatabase.RecordZoneChange.Modification, Error>],
                       deletions: [CKDatabase.RecordZoneChange.Deletion], changeToken: CKServerChangeToken, moreComing: Bool)
            do {
                page = try await container.privateCloudDatabase.recordZoneChanges(inZoneWith: zone, since: simulatorCursor)
            } catch let error as CKError where error.code == .changeTokenExpired {
                simulatorCursor = nil
                throw error
            }
            guard engine === sync else { return }
            guard page.deletions.isEmpty else {
                pause("A note was removed outside Sail. Local copies were kept.")
                return
            }
            for (id, result) in page.modificationResultsByID {
                guard engine === sync else { return }
                let record = try result.get().record
                if let note = notes.first(where: { $0.id == id.recordName }), note.state.token != nil {
                    let local = try NoteRecord.encode(note)
                    if local.recordChangeTag == record.recordChangeTag { continue }
                    if let old = local.modificationDate, let incoming = record.modificationDate, old > incoming { continue }
                }
                try await receive(record)
            }
            simulatorCursor = page.changeToken
            if !page.moreComing { return }
        }
    }
    #endif
    #endif

    private func pause(_ message: String) {
        engine = nil
        connected = false
        inFlight.removeAll()
        issue = message
    }

    private func enqueue(_ sync: CKSyncEngine) {
        let wanted = Set(notes.filter(\.pending).map { CKRecord.ID(recordName: $0.id, zoneID: zone) })
        let existing = Set(sync.state.pendingRecordZoneChanges.compactMap { change -> CKRecord.ID? in
            if case .saveRecord(let id) = change, id.zoneID == zone { return id }
            return nil
        })
        let removed = existing.subtracting(wanted)
        let added = wanted.subtracting(existing)
        if !removed.isEmpty { sync.state.remove(pendingRecordZoneChanges: removed.map { .saveRecord($0) }) }
        if !added.isEmpty { sync.state.add(pendingRecordZoneChanges: added.map { .saveRecord($0) }) }
    }

    private func record(_ id: CKRecord.ID, for sync: CKSyncEngine) -> CKRecord? {
        guard sync === engine, let note = notes.first(where: { $0.id == id.recordName && $0.pending }) else { return nil }
        do {
            let record = try NoteRecord.encode(note)
            inFlight[note.id] = note
            return record
        } catch { pause(error.localizedDescription); return nil }
    }

    nonisolated func nextRecordZoneChangeBatch(_ context: CKSyncEngine.SendChangesContext,
        syncEngine: CKSyncEngine) async -> CKSyncEngine.RecordZoneChangeBatch? {
        await batch(context, sync: syncEngine)
    }

    private func batch(_ context: CKSyncEngine.SendChangesContext, sync: CKSyncEngine) async -> CKSyncEngine.RecordZoneChangeBatch? {
        guard sync === engine else { return nil }
        do {
            guard try await CKContainer(identifier: NoteRecord.container).userRecordID().recordName == account else {
                pause("iCloud account changed. Sync paused.")
                return nil
            }
        } catch { issue = error.localizedDescription; return nil }
        let changes = sync.state.pendingRecordZoneChanges.filter { context.options.scope.contains($0) }
        guard !changes.isEmpty else { return nil }
        var batch = await CKSyncEngine.RecordZoneChangeBatch(pendingChanges: Array(changes.prefix(100))) { id in
            await self.record(id, for: sync)
        }
        batch?.atomicByZone = false
        return batch
    }

    private func receive(_ record: CKRecord) async throws {
        guard record.recordID.zoneID == zone else { return }
        try await perform(NoteRecord.decode(record))
    }

    nonisolated func handleEvent(_ event: CKSyncEngine.Event, syncEngine: CKSyncEngine) async {
        await handle(event, sync: syncEngine)
    }

    private func handle(_ event: CKSyncEngine.Event, sync: CKSyncEngine) async {
        guard sync === engine else { return }
        do {
            switch event {
            case .stateUpdate(let update):
                try JSONEncoder().encode(update.stateSerialization).write(to: stateURL, options: .atomic)
            case .accountChange(let change):
                if case .signIn(let user) = change.changeType, user.recordName == account { break }
                pause("iCloud account changed. Reconnect to resume.")
            case .fetchedDatabaseChanges(let changes):
                if changes.deletions.contains(where: { $0.zoneID == zone }) { pause("The iCloud workspace was removed.") }
            case .fetchedRecordZoneChanges(let changes):
                if changes.deletions.contains(where: { $0.recordID.zoneID == zone }) {
                    pause("A note was removed outside Sail. Local copies were kept.")
                    return
                }
                for change in changes.modifications { try await receive(change.record) }
            case .sentRecordZoneChanges(let changes):
                for record in changes.savedRecords {
                    let id = record.recordID.recordName
                    guard let sent = inFlight.removeValue(forKey: id) else { continue }
                    try await perform(.init(op: "ack", id: id, fields: sent.fields,
                                            token: NoteRecord.token(record), previous: sent.state.token))
                }
                for failure in changes.failedRecordSaves {
                    inFlight.removeValue(forKey: failure.record.recordID.recordName)
                    if failure.error.code == .serverRecordChanged, let latest = failure.error.serverRecord {
                        try await receive(latest)
                    } else { issue = failure.error.localizedDescription }
                }
            case .sentDatabaseChanges(let changes):
                if let failure = changes.failedZoneSaves.first { issue = failure.error.localizedDescription }
            case .didFetchRecordZoneChanges(let result):
                if let error = result.error { issue = error.localizedDescription }
            default: break
            }
        } catch {
            // Do not advance the persisted change token past a failed local write.
            pause(error.localizedDescription)
        }
    }
}
#endif
