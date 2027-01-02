#if PERSONAL && SAIL_CLOUD
import CloudKit
import SwiftUI

@MainActor @Observable
final class ShareInbox {
    static let shared = ShareInbox()
    var invitation: CKShare.Metadata?
}

#if os(iOS)
final class SharingAppDelegate: NSObject, UIApplicationDelegate {
    func application(_ application: UIApplication, configurationForConnecting session: UISceneSession,
                     options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let config = UISceneConfiguration(name: nil, sessionRole: session.role)
        if session.role == .windowApplication { config.delegateClass = SharingSceneDelegate.self }
        return config
    }
}

final class SharingSceneDelegate: NSObject, UIWindowSceneDelegate {
    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        if let metadata = options.cloudKitShareMetadata { ShareInbox.shared.invitation = metadata }
    }

    func windowScene(_ windowScene: UIWindowScene, userDidAcceptCloudKitShareWith metadata: CKShare.Metadata) {
        ShareInbox.shared.invitation = metadata
    }
}
#else
final class SharingAppDelegate: NSObject, NSApplicationDelegate {
    func application(_ application: NSApplication, userDidAcceptCloudKitShareWith metadata: CKShare.Metadata) {
        ShareInbox.shared.invitation = metadata
    }
}
#endif

struct SharedApps: View {
    let library: AppLibrary
    let finish: (LibraryApp) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var address = ""
    @State private var invitation: CKShare.Metadata?
    @State private var available = [CKShare]()
    @State private var busy = false
    @State private var issue: String?

    var body: some View {
        NavigationStack {
            Form {
                if let invitation {
                    Section {
                        Label(title(invitation.share), systemImage: "person.2")
                            .font(.headline)
                        Text(invitation.participantPermission == .readWrite ? "You can edit records." : "You can view records.")
                        Text("Only join if you trust the owner. Everyone with access can read the records you add. Sail keeps a local copy for offline use.")
                        Button("Join app") { join(invitation) }
                    }
                } else {
                    Section("Invitation link") {
                        TextField("Paste an iCloud link", text: $address)
                            .autocorrectionDisabled()
                            #if os(iOS)
                            .textInputAutocapitalization(.never).keyboardType(.URL)
                            #endif
                        Button("Check invitation") {
                            run {
                                guard let url = URL(string: address.trimmingCharacters(in: .whitespacesAndNewlines)),
                                      url.scheme == "https" else { throw SharingError.invalid }
                                invitation = try await CKContainer.default().shareMetadata(for: url)
                            }
                        }.disabled(address.isEmpty)
                    }
                    if !available.isEmpty {
                        Section("Already accepted in iCloud") {
                            ForEach(available, id: \.recordID) { share in
                                Button(title(share)) {
                                    run {
                                        guard let url = share.url else { throw SharingError.invalid }
                                        invitation = try await CKContainer.default().shareMetadata(for: url)
                                    }
                                }
                            }
                        }
                    }
                }
                if let issue { Text(issue).foregroundStyle(.red) }
            }
            .formStyle(.grouped)
            .disabled(busy)
            .overlay { if busy { ProgressView() } }
            .navigationTitle("Shared with me")
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() }.disabled(busy) } }
        }
        .interactiveDismissDisabled(busy)
        #if os(macOS)
        .frame(width: 450, height: 380)
        #endif
        .onAppear {
            invitation = ShareInbox.shared.invitation
            ShareInbox.shared.invitation = nil
        }
        .task {
            let db = CKContainer.default().sharedCloudDatabase
            guard let zones = try? await db.allRecordZones() else { return }
            for zone in zones {
                if let share = try? await CloudSharing.fetch(zone.zoneID, in: db),
                   (try? ShareGrant.resolve(share)) != nil { available.append(share) }
            }
        }
    }

    private func title(_ share: CKShare) -> String {
        share[CKShare.SystemFieldKey.title] as? String ?? "Shared app"
    }

    private func join(_ metadata: CKShare.Metadata) {
        run { finish(try await CloudSharing.join(metadata, library: library)) }
    }

    private func run(_ action: @escaping @MainActor () async throws -> Void) {
        busy = true
        issue = nil
        Task {
            defer { busy = false }
            do { try await action() }
            catch { issue = error.localizedDescription }
        }
    }
}
#endif
