import HalyardComponents
import HalyardSettings
import HalyardUI
import SwiftUI

@main
struct SailApp: App {
    #if PERSONAL
    @State private var library = AppLibrary(
        legacyServer: ServerSettings(keychain: KeychainStore(service: "com.sourcehaven.sail.token"),
                                     endpoint: SailConnection.endpoint).server,
        personalExists: FileManager.default.fileExists(atPath: URL.applicationSupportDirectory
            .appending(path: "Sail/Personal/Personal.rela").path(percentEncoded: false)))

    var body: some Scene {
        WindowGroup(for: UUID.self) { $requested in
            LibraryWindow(library: library, requested: requested)
                #if SAIL_CLOUD
                .task { await PersonalWorkspace.shared.restore() }
                #endif
        }
        .defaultSize(width: 1280, height: 900)
        #if os(macOS)
        .commands { SailCommands() }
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
