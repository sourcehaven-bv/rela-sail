#if PERSONAL
import HalyardComponents
import HalyardSettings
import HalyardUI
import SwiftUI
import UniformTypeIdentifiers

enum SetupPage: Identifiable {
    case add, design(LibraryApp?), templates, create(AppIcon), install(URL), remote, edit(LibraryApp), hidden
    var id: String {
        switch self {
        case .add: "Add app"
        case .design: "Design app"
        case .templates: "Choose a template"
        case .create: "New app"
        case .install: "Install app"
        case .remote: "Connect to a server"
        case .edit: "App settings"
        case .hidden: "Hidden apps"
        }
    }
}

extension LibraryApp {
    @MainActor @ViewBuilder var sourceLabel: some View {
        switch source {
        case .remote: Label(endpoint?.host ?? "Remote", systemImage: "network")
        case .document where isParticipant: Label("Shared with me", systemImage: "person.2")
        case .document where cloudZone != nil && syncEnabled != false: Label("iCloud", systemImage: "icloud")
        #if os(macOS)
        default: Text("On this Mac")
        #else
        default: Label("On device", systemImage: "internaldrive")
        #endif
        }
    }
}

struct LibraryWindow: View {
    let library: AppLibrary
    @Environment(\.openWindow) private var openWindow
    @Environment(\.supportsMultipleWindows) private var multipleWindows
    @State private var tabSwitcher = false
    @State private var selected: UUID?
    @State private var setup: SetupPage?
    @State private var designing = false
    @State private var designSource: LibraryApp?
    @State private var validating = false

    @State private var documentSession: String?
    @State private var designRoute = "/design"

    private func design(_ app: LibraryApp?, route: String = "/design") {
        #if os(macOS)
        setup = nil
        guard !copying else { return }
        copying = true
        Task {
            defer { copying = false }
            do {
                if let app { try await closeCurrentDocument(app) }
                designRoute = route
                designSource = app
                designing = true
            } catch { problem = error.localizedDescription }
        }
        #else
        setup = .design(app)
        #endif
    }
    @State private var importing = false
    @State private var problem: String?
    @State private var link: String?
    @State private var start: String?
    @State private var session = UUID()
    @State private var export: RelaFile?
    @State private var filename = ""
    @State private var exporting = false
    @State private var copying = false
    #if os(macOS)
    @State private var duplicateID: UUID?
    #endif
    @State private var hiding: LibraryApp?
    #if SAIL_CLOUD
    @State private var sharing: LibraryApp?
    @State private var inbox = false
    @Environment(\.scenePhase) private var sharePhase
    private var active: Bool { sharePhase == .active }

    private var sharedAppsButton: some View {
        Button("Shared with me", systemImage: "person.2") { inbox = true }
    }

    @ViewBuilder private func shareButton(_ app: LibraryApp) -> some View {
        if app.cloudZone != nil && app.syncEnabled != false {
            Button(app.isParticipant ? "Sharing details…" : "Share app…", systemImage: "person.2") {
                sharing = app
            }
        }
    }
    #endif

    init(library: AppLibrary, requested: UUID?) {
        self.library = library
        _selected = State(initialValue: requested ?? library.last)
    }

    private var current: LibraryApp? { library.apps.first { $0.id == selected } }

    private func show(_ app: LibraryApp?, path: String? = nil) {
        start = path
        selected = app?.id
        library.remember(selected)
        session = UUID()
    }

    #if os(macOS)
    private var commands: [HostCommand] {
        guard !designing, setup == nil, !importing, !exporting, !copying, hiding == nil,
              problem == nil, link == nil, library.loadError == nil else { return [] }
        var result = [
            HostCommand("design", "New App…") { design(nil) },
            HostCommand("templates", "New from Template…") { setup = .templates },
            HostCommand("install", "Install App…") { importing = true },
            HostCommand("connect", "Connect to Server…") { setup = .remote }
        ]
        guard let app = current else { return result }
        result += [
            HostCommand("library", "My Apps") { show(nil) },
            HostCommand("settings", "App Settings…") { setup = .edit(app) }
        ]
        if multipleWindows {
            result.append(HostCommand("window", "Open in New Window") { openInNewWindow(app) })
        }
        if app.source == .document && !app.isParticipant {
            result += [
                HostCommand("structure", "Edit App Structure…") { design(app) },
                HostCommand("view", "Add View…") { design(app, route: "/design/view") },
                HostCommand("configuration", "Configure App…") { design(app, route: "/design/config") },
                HostCommand("assistant", "Edit with Apple Intelligence…") { design(app, route: "/design/assistant") },
                HostCommand("duplicate", "Duplicate App") { copyApp(app, duplicate: true) },
                HostCommand("export", "Export App…") { copyApp(app, duplicate: false) }
            ]
        }
        return result
    }
    #endif

    var body: some View {
        Group {
            if let error = library.loadError {
                ContentUnavailableView("Library unavailable", systemImage: "exclamationmark.triangle", description: Text(error))
            } else if designing {
                AppDesigner(library: library, original: designSource, busy: $validating, initialRoute: designRoute,
                            cancel: { designing = false }) { app in
                    designing = false
                    show(app)
                }
            } else if let app = current {
                #if os(macOS)
                content(app).id(session).tint(app.tint)
                    .environment(\.libraryTab, (app.name, app.symbol, AnyView(switcher(app))))
                #else
                VStack(spacing: 0) {
                    if !tabSwitcher {
                        switcher(app)
                            .padding(.horizontal, 16)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        Divider()
                    }
                    content(app).id(session).tint(app.tint)
                        .environment(\.libraryTab, (app.name, app.symbol, AnyView(switcher(app))))
                        .onPreferenceChange(LibraryTabsVisible.self) { tabSwitcher = $0 }
                }
                #endif
            } else if library.apps.isEmpty {
                welcome
            } else {
                grid
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        #if os(macOS)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            if let duplicateID, let copy = library.apps.first(where: { $0.id == duplicateID }) {
                HStack(spacing: 12) {
                    copy.tile(28)
                    Text("Added **\(copy.name)** to My Apps").lineLimit(2)
                    Spacer()
                    Button("Open") { show(copy) }
                    Button("Dismiss", systemImage: "xmark.circle.fill") { self.duplicateID = nil }
                        .buttonStyle(.plain).labelStyle(.iconOnly).foregroundStyle(.secondary)
                }
                .padding(.horizontal, 18).padding(.vertical, 10)
                .background(.bar)
                .overlay(alignment: .top) { Divider() }
                .task(id: duplicateID) {
                    do { try await Task.sleep(for: .seconds(8)) } catch { return }
                    self.duplicateID = nil
                }
            }
        }
        .onChange(of: selected) { duplicateID = nil }
        .disabled(copying)
        .environment(\.nativeCommandMenus, true)
        .environment(\.hostCommands, commands)
        .focusedSceneValue(\.libraryCommands, LibraryCommandContext(
            actions: commands, requiresPage: current?.source == .document || current?.source == .remote))
        #endif
        #if SAIL_CLOUD
        .sheet(item: $sharing) { app in ShareSettings(app: app) }
        .sheet(isPresented: $inbox) {
            SharedApps(library: library) { app in
                inbox = false
                show(app)
            }
        }
        .onChange(of: active && ShareInbox.shared.invitation != nil && setup == nil && sharing == nil, initial: true) {
            if active && ShareInbox.shared.invitation != nil && setup == nil && sharing == nil { inbox = true }
        }
        #endif
        .sheet(item: $setup) { page in
            AppSetup(library: library, initial: page, design: { design($0) }) { app in
                setup = nil
                if case .edit = page, current?.id != app.id { return }
                show(app)
            }
        }
        .fileImporter(isPresented: $importing, allowedContentTypes: [.relaDocument]) { result in
            do { setup = .install(try result.get()) } catch { problem = error.localizedDescription }
        }
        .fileExporter(isPresented: $exporting, document: export, contentType: .relaDocument,
                      defaultFilename: filename) { result in
            export = nil
            if case .failure(let error) = result, (error as? CocoaError)?.code != .userCancelled {
                problem = error.localizedDescription
            }
        }
        .onOpenURL { url in
            if url.isFileURL, url.pathExtension.lowercased() == "rela" { setup = .install(url) }
            else if current?.source == .remote { link = SailConnection.page(url) }
            else if SailConnection.page(url) != nil { problem = "Open the matching remote app before following this link." }
        }
        .alert("Open link in \(current?.name ?? "Sail")?", isPresented: .presenting($link)) {
            Button("Open") { show(current, path: link) }
            Button("Cancel", role: .cancel) {}
        } message: { Text("Unsaved changes in this window will be lost.") }
        .alert("Hide \(hiding?.name ?? "app")?", isPresented: .presenting($hiding), presenting: hiding) { app in
            Button("Hide app") {
                var hidden = app
                hidden.hidden = true
                library.store(hidden)
                if selected == app.id { show(nil) }
            }
            Button("Cancel", role: .cancel) {}
        } message: { _ in Text("Your data stays in place. Restore the app from Hidden apps in the library.") }
        .alert("Sail", isPresented: .presenting($problem)) { Button("OK") {} } message: { Text(problem ?? "") }
        .overlay { if copying { DelayedProgress { ProgressView().padding().background(.regularMaterial, in: .rect(cornerRadius: 16)) } } }
    }

    @ViewBuilder private func content(_ app: LibraryApp) -> some View {
        switch app.source {
        case .document: DocumentHost(app: app, activeSession: $documentSession)
        case .remote:
            if let server = app.endpoint {
                HalyardApp(server: server, renderers: .components(), token: tokenProvider(app.keychain, server: server),
                           start: start)
                    .environment(\.collectionScope, app.id.uuidString)
                    .environment(\.recordKeysVisible, false)
            }
        }
    }

    private func openInNewWindow(_ app: LibraryApp) {
        #if os(macOS)
        openWindow(value: LibraryWindowRequest(appID: app.id))
        #else
        openWindow(value: app.id)
        #endif
    }

    private func switcher(_ app: LibraryApp) -> some View {
        HStack(spacing: 9) {
            #if os(macOS)
            app.tile(30)
            #endif
            Menu {
                #if SAIL_CLOUD
                shareButton(app)
                #endif
                #if os(macOS)
                let destinations = library.switchDestinations(from: app.id)
                if !destinations.isEmpty {
                    ForEach(destinations) { other in
                        Button { show(other) } label: {
                            Label { Text(other.name) } icon: { other.menuIcon }
                        }
                    }
                    Divider()
                }
                if multipleWindows {
                    Button("Open \(app.name) in New Window", systemImage: "macwindow.badge.plus") {
                        openInNewWindow(app)
                    }
                }
                Button("My Apps", systemImage: "square.grid.2x2") { show(nil) }
                #else
                let destinations = library.switchDestinations(from: app.id)
                if !destinations.isEmpty {
                    ForEach(destinations) { other in
                        Button { show(other) } label: {
                            Label(other.name, systemImage: other.symbol)
                        }
                    }
                    Divider()
                }
                Button("My apps", systemImage: "square.grid.2x2") { show(nil) }
                    .keyboardShortcut("l", modifiers: [.command, .shift])
                #endif
            } label: {
                HStack(spacing: 9) {
                    #if os(iOS)
                    app.tile(27)
                    #endif
                    Text(app.name).font(.headline).lineLimit(1)
                    #if os(iOS)
                    Image(systemName: "chevron.down").font(.caption.bold()).foregroundStyle(.secondary)
                    #endif
                }.frame(minHeight: 44).contentShape(Rectangle())
            }
            .menuStyle(.borderlessButton)
            #if os(iOS)
            .menuIndicator(.hidden)
            #endif
            .fixedSize(horizontal: false, vertical: true)
            .tint(.primary)
            #if os(macOS)
            Spacer()
            #endif
        }
        #if os(macOS)
        .padding(.horizontal, 14)
        .padding(.vertical, 6)
        #endif
    }

    #if os(macOS)
    private var welcome: some View {
        GeometryReader { window in
            ScrollView {
                VStack(spacing: 0) {
                    Image(systemName: "sailboat.fill")
                        .font(.system(size: 49)).foregroundStyle(.teal.gradient)
                        .accessibilityHidden(true)
                    Text("Welcome to Sail").font(.system(size: 28, weight: .bold)).padding(.top, 12)
                    Text("Create an app on this Mac or use one you already have.")
                        .foregroundStyle(.secondary).multilineTextAlignment(.center).padding(.top, 6)

                    MacAppChoices(templates: { setup = .templates }, design: { design(nil) },
                                  install: { importing = true }, connect: { setup = .remote })
                    .padding(.top, 30)
                    #if SAIL_CLOUD
                    sharedAppsButton.padding(.top)
                    #endif
                    if !library.hidden.isEmpty {
                        Button("Hidden apps") { setup = .hidden }.padding(.top)
                    }
                }
                .frame(maxWidth: 460)
                .padding(24)
                .frame(maxWidth: .infinity, minHeight: window.size.height)
            }
        }
        .libraryBackground()
    }

    #else
    private var welcome: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Image(systemName: "sailboat.fill")
                    .font(.system(size: 44)).foregroundStyle(.teal.gradient)
                    .padding(.bottom, 12)
                Text("Welcome to Sail").font(.largeTitle.bold())
                Text("Choose how to add your first app.").foregroundStyle(.secondary).padding(.bottom, 18)
                choices
                #if SAIL_CLOUD
                sharedAppsButton.padding(.top)
                #endif
                if !library.hidden.isEmpty { Button("Hidden apps") { setup = .hidden }.padding(.top) }
            }
            .frame(maxWidth: 480).padding(.horizontal, 22).padding(.vertical, 64)
            .frame(maxWidth: .infinity)
        }
        .background(LinearGradient(colors: [.teal.opacity(0.10), .clear], startPoint: .topLeading, endPoint: .center))
    }

    private var choices: some View {
        Group {
            ActionRow(title: "Create an app", detail: "Start with a template", symbol: "sparkles", color: .teal) { setup = .templates }
            ActionRow(title: "Design an app", detail: "Start from scratch", symbol: "square.and.pencil", color: .orange) { design(nil) }
            ActionRow(title: "Install an app", detail: AppIcon.document.description, symbol: "folder.fill", color: .blue) { importing = true }
            ActionRow(title: "Connect to a server", detail: AppIcon.remote.description, symbol: "network", color: .indigo) { setup = .remote }
        }
    }

    #endif

    #if os(iOS)
    private var addAppButton: some View {
        Button("Add app", systemImage: "plus") { setup = .add }
            .buttonStyle(.borderedProminent).buttonBorderShape(.capsule)
    }
    #endif

    private var grid: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                #if !os(macOS)
                ViewThatFits(in: .horizontal) {
                    HStack {
                        Text("My apps").font(.largeTitle.bold()).fixedSize()
                        Spacer()
                        addAppButton.fixedSize()
                    }
                    VStack(alignment: .leading, spacing: 12) {
                        Text("My apps").font(.largeTitle.bold())
                        addAppButton
                    }
                }
                #endif
                #if SAIL_CLOUD
                sharedAppsButton
                #endif
                LazyVGrid(columns: [GridItem(tileSize, spacing: 14)], spacing: 14) {
                    ForEach(library.apps) { app in
                        #if os(macOS)
                        MacAppTile(app: app, open: { show(app) }) {
                            app.sourceLabel
                        } actions: {
                            actions(app)
                        }
                        #else
                        Button { show(app) } label: {
                            VStack(alignment: .leading, spacing: 9) {
                                app.tile(46).padding(.bottom, 9)
                                Text(app.name).font(.headline).lineLimit(2, reservesSpace: true)
                                app.sourceLabel.font(.caption).foregroundStyle(.secondary).lineLimit(1)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(16).panel()
                        }
                        .buttonStyle(.plain)
                        .contextMenu { actions(app) }
                        .overlay(alignment: .topTrailing) {
                            Menu { actions(app) } label: {
                                Image(systemName: "ellipsis").frame(width: 44, height: 44)
                            }
                            .menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize()
                            .accessibilityLabel("Manage " + app.name).tint(.secondary)
                        }
                        #endif
                    }
                }
                if !library.hidden.isEmpty { Button("Hidden apps") { setup = .hidden } }
            }
            #if os(macOS)
            .frame(maxWidth: 1040).padding(28)
            #else
            .frame(maxWidth: 1024).padding(20)
            #endif
            .frame(maxWidth: .infinity)
        }
        #if os(macOS)
        .libraryBackground()
        .navigationTitle("My Apps")
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button("Add App", systemImage: "plus") { setup = .add }
                    .labelStyle(.titleAndIcon)
                    .buttonStyle(.borderedProminent)
                    .tint(.accentColor)
            }
        }
        #endif
    }

    private var tileSize: GridItem.Size {
        #if os(macOS)
        .adaptive(minimum: 244)
        #else
        .adaptive(minimum: 150, maximum: 260)
        #endif
    }

    @ViewBuilder private func actions(_ app: LibraryApp) -> some View {
        if multipleWindows {
            Button("Open in New Window", systemImage: "macwindow.badge.plus") { openInNewWindow(app) }
        }
        #if SAIL_CLOUD
        shareButton(app)
        #endif
        Button("App Settings…", systemImage: "gearshape") { setup = .edit(app) }
        if app.source == .document && !app.isParticipant {
            Button("Edit App Structure…", systemImage: "square.and.pencil") { design(app) }
            Button("Duplicate App", systemImage: "plus.square.on.square") { copyApp(app, duplicate: true) }
            Button("Export App…", systemImage: "square.and.arrow.up") { copyApp(app, duplicate: false) }
        }
        Button("Hide app", systemImage: "eye.slash") { hiding = app }
    }

    // A standalone SQLite copy requires a completed close. Only release
    // this scene's handle. Rela still guards against another active reader.
    private func closeCurrentDocument(_ app: LibraryApp) async throws {
        guard app.id == current?.id, let id = documentSession else { return }
        try await DocumentCommand(op: "close", session: id).execute()
        if documentSession == id { documentSession = nil }
    }

    private func copyApp(_ app: LibraryApp, duplicate: Bool) {
        guard !copying else { return }
        copying = true
        Task {
            defer { copying = false }
            do {
                let reopen = current?.id == app.id && documentSession != nil
                defer { if reopen { session = UUID() } }
                try await closeCurrentDocument(app)
                if duplicate {
                    let copy = LibraryApp(name: library.uniqueName(app.name), icon: app.icon, source: .document,
                                          customSymbol: app.customSymbol, accent: app.accent)
                    try await library.install(copy, from: app.file)
                    #if os(macOS)
                    duplicateID = copy.id
                    #endif
                } else {
                    let tmp = URL.temporaryDirectory.appending(path: UUID().uuidString + ".rela")
                    defer { try? FileManager.default.removeItem(at: tmp) }
                    try await DocumentCommand(op: "copy", path: app.file.path(percentEncoded: false),
                                              destination: tmp.path(percentEncoded: false)).execute()
                    export = try RelaFile(data: Data(contentsOf: tmp))
                    filename = app.name + ".rela"
                    exporting = true
                }
            } catch { problem = error.localizedDescription }
        }
    }
}

extension Binding where Value == Bool {
    static func presenting<T: Sendable>(_ item: Binding<T?>) -> Binding<Bool> {
        Binding<Bool>(get: { item.wrappedValue != nil }, set: { if !$0 { item.wrappedValue = nil } })
    }
}

private struct RelaFile: FileDocument {
    static var readableContentTypes: [UTType] { [.relaDocument] }
    let data: Data
    init(data: Data) { self.data = data }
    init(configuration: ReadConfiguration) throws {
        guard let bytes = configuration.file.regularFileContents else { throw CocoaError(.fileReadCorruptFile) }
        data = bytes
    }
    func fileWrapper(configuration: WriteConfiguration) throws -> FileWrapper { FileWrapper(regularFileWithContents: data) }
}

private struct DocumentHost: View {
    #if SAIL_GALLERY
    @Environment(\.galleryRoute) private var initialRoute
    #else
    private let initialRoute: String? = nil
    #endif
    @Environment(\.libraryTab) private var library
    let app: LibraryApp
    @Binding var activeSession: String?
    @Environment(\.scenePhase) private var phase
    @State private var choice: SyncConflict?
    private var workspace: CloudWorkspace { CloudWorkspace.shared(app) }
    private var syncing: Bool { app.cloudZone != nil && app.syncEnabled != false }
    @State private var base: URL?
    @State private var problem: String?
    @State private var retry = UUID()

    var body: some View {
        Group {
            if let base {
                HalyardApp(server: base, renderers: .components(), start: initialRoute)
                    .environment(\.collectionScope, app.id.uuidString)
                    .environment(\.recordKeysVisible, false)
            } else if let problem {
                ContentUnavailableView {
                    Label("Couldn’t open app", systemImage: "exclamationmark.triangle")
                } description: { Text(problem) } actions: {
                    Button("Try again") { retry = UUID() }
                    #if os(macOS)
                    library?.menu.fixedSize()
                    #endif
                }
            } else { DelayedProgress { ProgressView("Opening \(app.name)…") } }
        }
        .safeAreaInset(edge: .top) {
            if let activeSession {
                if workspace.grant == "viewer" {
                    Label("View only", systemImage: "eye").font(.caption).foregroundStyle(.secondary).padding(5)
                }
                if workspace.grant != "viewer", let conflict = workspace.conflicts.first {
                    Button("Resolve changes (\(workspace.conflicts.count))") { choice = conflict }
                        .padding(8)
                } else if syncing, let issue = workspace.issue {
                    HStack {
                        Text(issue).font(.callout)
                        Button("Retry") { Task { await workspace.refresh(app, session: activeSession, force: true) } }
                    }.padding(8)
                }
            }
        }
        .sheet(item: $choice) { conflict in
            if let activeSession { SyncReview(choice: conflict, workspace: workspace, session: activeSession) }
        }
        .task(id: "\(activeSession ?? "")-\(phase == .active)-\(app.cloudZone ?? "")-\(syncing)") {
            guard phase == .active, let activeSession, syncing else { return }
            while !Task.isCancelled {
                await workspace.refresh(app, session: activeSession)
                try? await Task.sleep(for: .seconds(5))
            }
        }
        .onChange(of: workspace.accessRevision) {
            choice = nil
            base = nil
            retry = UUID()
        }
        .task(id: retry) {
            let id = UUID().uuidString.lowercased()
            problem = nil
            do {
                let grant = try await workspace.authorize(app)
                try Task.checkCancellation()
                try await DocumentCommand(op: "open", path: app.file.path(percentEncoded: false), session: id, grant: grant).execute()
                defer { Task.detached { _ = try? DocumentCommand(op: "close", session: id).run() } }
                try Task.checkCancellation()
                base = URL(string: "https://\(id).sail.invalid/api/halyard")
                activeSession = id
                defer {
                    if activeSession == id { activeSession = nil; base = nil }
                }
                // Keep this window’s handle alive until SwiftUI cancels its task.
                for await _ in AsyncStream<Void>(bufferingPolicy: .bufferingNewest(1), { _ in }) {}
            } catch is CancellationError {} catch { problem = error.localizedDescription }
        }
    }
}

extension View {
    func panel() -> some View {
        background(.primary.opacity(0.035), in: .rect(cornerRadius: 18))
            .overlay(RoundedRectangle(cornerRadius: 18).strokeBorder(.secondary.opacity(0.18)))
            .contentShape(.rect(cornerRadius: 18))
    }
}

#if os(macOS)
private struct MacAppTile<Source: View, Actions: View>: View {
    let app: LibraryApp
    let open: () -> Void
    @ViewBuilder let source: () -> Source
    @ViewBuilder let actions: () -> Actions
    @State private var hovered = false

    var body: some View {
        HStack(spacing: 0) {
            Button(action: open) {
                HStack(spacing: 12) {
                    app.tile(44)
                    VStack(alignment: .leading, spacing: 4) {
                        Text(app.name).font(.headline).lineLimit(2)
                        source().font(.callout).foregroundStyle(.secondary).lineLimit(1)
                    }
                    .multilineTextAlignment(.leading)
                    Spacer(minLength: 4)
                }
                .padding(.leading, 16).padding(.vertical, 16)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .help(app.name)
            Menu { actions() } label: {
                Label("Manage " + app.name, systemImage: "ellipsis.circle")
                    .labelStyle(.iconOnly).font(.title3)
            }
            .menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize()
            .padding(.trailing, 14)
            .help("Manage " + app.name)
        }
        .libraryPanel(radius: 14, highlighted: hovered)
        .onHover { hovered = $0 }
        .contextMenu { actions() }
    }
}

#endif

struct ActionRow: View {
    @State private var hovered = false
    let title: String
    let detail: String
    let symbol: String
    let color: Color
    let action: () -> Void
    var body: some View {
        Button(action: action) {
            HStack(spacing: 14) {
                Image(systemName: symbol).font(.title3.weight(.semibold))
                    .foregroundStyle(color).frame(width: 44, height: 44)
                    .background(color.opacity(0.12), in: .rect(cornerRadius: 13))
                VStack(alignment: .leading, spacing: 4) {
                    Text(title).font(.headline)
                    Text(detail).font(.subheadline).foregroundStyle(.secondary)
                }
                Spacer()
                Image(systemName: "chevron.right").font(.caption.bold()).foregroundStyle(.secondary)
            }
            .multilineTextAlignment(.leading).padding(15).panel()
            #if os(macOS)
            .overlay {
                RoundedRectangle(cornerRadius: 18)
                    .strokeBorder(color.opacity(hovered ? 0.6 : 0), lineWidth: 1.5)
            }
            .onHover { hovered = $0 }
            #endif
        }.buttonStyle(.plain)
    }
}
#endif
