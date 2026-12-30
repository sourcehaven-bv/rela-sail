import HalyardComponents
import HalyardSettings
import HalyardUI
import SwiftUI

#if PERSONAL && os(macOS)
private struct SailPreferences: View {
    @AppStorage("compactTables") private var compact = false
    @AppStorage("showFieldCounts") private var counts = true

    var body: some View {
        Form {
            Section("Lists and search") {
                Picker("Row spacing", selection: $compact) {
                    Text("Comfortable").tag(false)
                    Text("Compact").tag(true)
                }
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(["Reserve a boat", "Plan the route", "Pack"], id: \.self) { title in
                        Text(title).frame(maxWidth: .infinity, minHeight: compact ? 24 : 34, alignment: .leading)
                        if title != "Pack" { Divider() }
                    }
                }
                .foregroundStyle(.secondary)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Row spacing preview")
                .accessibilityValue(compact ? "Compact" : "Comfortable")
            }
            Section("App designer") {
                Toggle("Show field counts in the sidebar", isOn: $counts)
            }
            .help("Show how many fields each record type has.")
            Section {
                Button("Restore defaults") { compact = false; counts = true }
                    .disabled(!compact && counts)
            } footer: {
                Text("These settings apply to all Sail windows. To change an app’s name or icon, choose App → App Settings.")
            }
        }
        .formStyle(.grouped)
        .frame(width: 460, height: 410)
    }
}
#endif

@main
struct SailApp: App {
    #if PERSONAL
    @State private var library = AppLibrary(
        legacyServer: ServerSettings(keychain: KeychainStore(service: "com.sourcehaven.sail.token"),
                                     endpoint: SailConnection.endpoint).server,
        personalExists: FileManager.default.fileExists(atPath: URL.applicationSupportDirectory
            .appending(path: "Sail/Personal/Personal.rela").path(percentEncoded: false)))

    var body: some Scene {
        #if os(macOS)
        WindowGroup(for: LibraryWindowRequest.self) { $requested in
            libraryWindow(requested?.appID)
        }
        .defaultSize(width: 1280, height: 900)
        .commands { SailCommands() }
        Settings { SailPreferences() }
        #else
        WindowGroup(for: UUID.self) { $requested in
            libraryWindow(requested)
        }
        .defaultSize(width: 1280, height: 900)
        #endif
    }

    private func libraryWindow(_ requested: UUID?) -> some View {
        LibraryWindow(library: library, requested: requested)
            #if SAIL_CLOUD
            .task { await PersonalWorkspace.shared.restore() }
            #endif
    }
    #else
    @State private var settings = ServerSettings(
        keychain: KeychainStore(service: "com.sourcehaven.sail.token"),
        prompt: "https://sail.example.com",
        endpoint: SailConnection.endpoint)

    var body: some Scene {
        WindowGroup {
            SailWindow(settings: settings)
                .id(settings.revision)
        }
        .defaultSize(width: 1280, height: 900)
        #if os(macOS)
        Settings {
            SettingsView(settings: settings).frame(width: 480)
        }
        #endif
    }
    #endif
}

#if !PERSONAL
private struct SailWindow: View {
    let settings: ServerSettings
    @State private var editing = false
    @State private var requested: String?
    @State private var start: String?
    @State private var session = UUID()

    var body: some View {
        Group {
            serverView
        }
        .sheet(isPresented: $editing) {
            NavigationStack {
                SettingsView(settings: settings)
                    .toolbar {
                        ToolbarItem(placement: .confirmationAction) { Button("Done") { editing = false } }
                    }
            }
            #if os(macOS)
            .frame(minWidth: 480, minHeight: 320)
            #endif
        }
        .onOpenURL { url in
            if settings.server != nil { requested = SailConnection.page(url) }
        }
        .alert("Open link in Sail?", isPresented: Binding(
            get: { requested != nil }, set: { if !$0 { requested = nil } }),
            presenting: requested) { path in
            Button("Open") { start = path; session = UUID() }
            Button("Cancel", role: .cancel) {}
        } message: { _ in
            Text("Opening this page on the current server closes this view. Unsaved changes will be lost.")
        }
    }

    @ViewBuilder private var serverView: some View {
        if let server = settings.server {
            HalyardApp(server: server, renderers: .components(),
                       token: tokenProvider(settings.keychain, server: server),
                       settings: { editing = true }, start: start ?? settings.startPath)
                .environment(\.recordKeysVisible, false)
                .id(session)
        } else {
            NavigationStack {
                VStack {
                    Label("Sail", systemImage: "sailboat.fill").font(.largeTitle.bold())
                    SettingsView(settings: settings)
                }.padding(.top)
            }
        }
    }
}
#endif
