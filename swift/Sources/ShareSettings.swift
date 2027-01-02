#if PERSONAL && SAIL_CLOUD
import CloudKit
import SwiftUI

struct ShareSettings: View {
    let app: LibraryApp
    @Environment(\.dismiss) private var dismiss
    @State private var share: CKShare?
    @State private var email = ""
    @State private var role = ShareGrant.viewer
    @State private var busy = false
    @State private var issue: String?
    @State private var stopping = false
    @State private var invited = false

    private var participants: [CKShare.Participant] {
        share?.participants.filter { $0.role != .owner && $0.acceptanceStatus != .removed } ?? []
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Label(app.name, systemImage: app.symbol).font(.headline)
                    if app.isParticipant {
                        Text(share?.currentUserParticipant?.permission == .readWrite ? "Can edit" : "View only")
                    } else {
                        Text("You own this app. People you invite can see all records and links. Editors can also add, change and delete them.")
                        Text("The initial design is included. Later design changes, files, scripts and comments stay on your device.")
                            .foregroundStyle(.secondary)
                    }
                }
                if !app.isParticipant {
                    Section("Invite someone") {
                        TextField("Apple Account email", text: $email)
                            .autocorrectionDisabled()
                            #if os(iOS)
                            .textInputAutocapitalization(.never).keyboardType(.emailAddress)
                            #endif
                        Picker("Access", selection: $role) {
                            Text("View only").tag(ShareGrant.viewer)
                            Text("Can edit").tag(ShareGrant.editor)
                        }
                        Button("Add person", systemImage: "person.badge.plus") { invite() }
                            .disabled(!email.contains("@"))
                    }
                    if let url = share?.url, !participants.isEmpty {
                        Section {
                            ShareLink(item: url) { Label("Send invitation link", systemImage: "square.and.arrow.up") }
                        } footer: {
                            Text(invited ? "Person added. Send them the link to open this app in Sail." : "Only invited Apple Accounts can join with this link.")
                        }
                    }
                    if let share, !participants.isEmpty {
                        Section("People with access") {
                            ForEach(participants, id: \.self) { person in
                                HStack {
                                    VStack(alignment: .leading) {
                                        Text(displayName(person))
                                        Text(person.acceptanceStatus == .pending ? "Invited" : "Joined")
                                            .font(.caption).foregroundStyle(.secondary)
                                    }
                                    Spacer()
                                    Menu(person.permission == .readWrite ? "Can edit" : "View only") {
                                        Button("View only") { update(share, person, .readOnly) }
                                        Button("Can edit") { update(share, person, .readWrite) }
                                        Divider()
                                        Button("Remove access", role: .destructive) { update(share, person, nil) }
                                    }.fixedSize()
                                }
                            }
                        }
                    }
                }
                if let issue {
                    Section {
                        Text(issue).foregroundStyle(.red)
                        Button("Reload") { load() }
                    }
                }
                if share != nil {
                    Button(app.isParticipant ? "Leave shared app" : "Stop sharing", role: .destructive) { stopping = true }
                }
            }
            .formStyle(.grouped)
            .disabled(busy)
            .overlay { if busy { ProgressView().padding().background(.regularMaterial, in: .rect(cornerRadius: 16)) } }
            .navigationTitle("Sharing")
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() }.disabled(busy) } }
            .confirmationDialog(app.isParticipant ? "Leave this app?" : "Stop sharing with everyone?", isPresented: $stopping) {
                Button(app.isParticipant ? "Leave" : "Stop sharing", role: .destructive) { stop() }
            } message: { Text("Access will end. Copies already downloaded may remain on other devices.") }
        }
        .interactiveDismissDisabled(busy)
        #if os(macOS)
        .frame(width: 490, height: 560)
        #endif
        .onAppear { load() }
    }

    private func displayName(_ person: CKShare.Participant) -> String {
        let user = person.userIdentity
        if let email = user.lookupInfo?.emailAddress { return email }
        if let name = user.nameComponents { return name.formatted() }
        return "Participant " + String((user.userRecordID?.recordName ?? "").suffix(6))
    }

    private func perform(_ action: @escaping @MainActor () async throws -> Void) {
        guard !busy else { return }
        busy = true
        issue = nil
        Task {
            defer { busy = false }
            do { try await action() }
            catch { issue = error.localizedDescription }
        }
    }

    private func load() {
        perform {
            guard let zoneName = app.cloudZone else { throw SharingError.invalid }
            let container = CKContainer.default()
            if let zone = app.sharedZone {
                try app.verifyAccount(try await container.userRecordID().recordName)
                share = try await CloudSharing.fetch(zone, in: container.sharedCloudDatabase)
            } else if FileManager.default.fileExists(atPath: app.accountFile.path) {
                try app.verifyAccount(try await container.userRecordID().recordName)
                do {
                    share = try await CloudSharing.fetch(.init(zoneName: zoneName), in: container.privateCloudDatabase)
                } catch let error as CKError where error.code == .unknownItem || error.code == .zoneNotFound {
                    share = nil
                }
            }
        }
    }

    private func invite() {
        perform {
            let address = email.trimmingCharacters(in: .whitespacesAndNewlines)
            let person = try await CKContainer.default().shareParticipant(forEmailAddress: address)
            let current = try await CloudSharing.prepare(app)
            guard let id = person.userIdentity.userRecordID, id != current.owner.userIdentity.userRecordID,
                  !current.participants.contains(where: { $0.userIdentity.userRecordID == id && $0.acceptanceStatus != .removed })
            else { throw WorkspaceError(message: "Check the Apple Account address and whether this person already has access.") }
            person.permission = role == .editor ? .readWrite : .readOnly
            current.addParticipant(person)
            try await save(current)
            email = ""
            invited = true
        }
    }

    private func update(_ current: CKShare, _ person: CKShare.Participant, _ permission: CKShare.ParticipantPermission?) {
        perform {
            guard let copy = current.copy() as? CKShare, let id = person.userIdentity.userRecordID,
                  let target = copy.participants.first(where: { $0.userIdentity.userRecordID == id && $0.role != .owner })
            else { throw SharingError.invalid }
            if let permission { target.permission = permission }
            else { copy.removeParticipant(target) }
            try await save(copy)
        }
    }

    private func save(_ current: CKShare) async throws {
        let container = CKContainer.default()
        try app.verifyAccount(try await container.userRecordID().recordName)
        guard !app.isParticipant, current.publicPermission == .none,
              let saved = try await container.privateCloudDatabase.save(current) as? CKShare else { throw SharingError.invalid }
        share = saved
    }

    private func stop() {
        perform {
            guard let share else { return }
            let container = CKContainer.default()
            try app.verifyAccount(try await container.userRecordID().recordName)
            let db = app.isParticipant ? container.sharedCloudDatabase : container.privateCloudDatabase
            _ = try await db.deleteRecord(withID: share.recordID)
            if app.isParticipant {
                try? FileManager.default.removeItem(at: app.cachedGrant)
                CloudWorkspace.shared(app).invalidateAccess(app)
            }
            dismiss()
        }
    }
}
#endif
