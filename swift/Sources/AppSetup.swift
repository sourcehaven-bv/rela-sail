#if PERSONAL
import HalyardUI
import SwiftUI
import HalyardSettings

#if os(macOS)
struct MacAppChoices: View {
    let templates: () -> Void
    let design: () -> Void
    let install: () -> Void
    let connect: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 22) {
            choiceGroup("Create on this Mac") {
                AppChoice("Choose a template", "Try Tasks, Notes or another ready-made app.",
                          symbol: "square.grid.2x2", action: templates)
                Divider().padding(.leading, 60)
                AppChoice("Start from scratch", "Choose what to track and which fields to include.",
                          symbol: "square.and.pencil", action: design)
            }
            choiceGroup("Use an existing app") {
                AppChoice("Install from a file…", "Copy a .rela file into your library.",
                          symbol: "doc.badge.plus", action: install)
                Divider().padding(.leading, 60)
                AppChoice("Connect to a server…", "Use an online app with a server address.",
                          symbol: "network", action: connect)
            }
        }
    }

    private func choiceGroup(_ title: String, @ViewBuilder rows: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).font(.headline).padding(.leading, 4).accessibilityAddTraits(.isHeader)
            VStack(spacing: 0, content: rows)
                .background(.background, in: .rect(cornerRadius: 12))
                .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(.primary.opacity(0.06)).allowsHitTesting(false))
        }
    }
}

private struct AppChoice: View {
    let title: String
    let detail: String
    let symbol: String
    let action: () -> Void
    @State private var hovered = false

    init(_ title: String, _ detail: String, symbol: String, action: @escaping () -> Void) {
        self.title = title
        self.detail = detail
        self.symbol = symbol
        self.action = action
    }

    var body: some View {
        Button(action: action) {
            HStack(spacing: 14) {
                Image(systemName: symbol).font(.system(size: 20)).frame(width: 30)
                    .foregroundStyle(Color.accentColor).accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 4) {
                    Text(title).font(.headline)
                    Text(detail).foregroundStyle(.secondary)
                }
                .multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                Spacer()
                Image(systemName: "chevron.right").font(.caption.bold())
                    .foregroundStyle(.tertiary).accessibilityHidden(true)
            }
            .padding(.horizontal, 16).padding(.vertical, 13)
            .contentShape(Rectangle())
            .background(Color.accentColor.opacity(hovered ? 0.08 : 0), in: .rect(cornerRadius: 10))
        }
        .buttonStyle(.plain)
        .onHover { hovered = $0 }
    }
}
#endif

struct AppSetup: View {
    let library: AppLibrary
    let design: (LibraryApp?) -> Void
    let finish: (LibraryApp) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var page: SetupPage
    @State private var previous: [SetupPage] = []
    @State private var name = ""
    @State private var example = false
    @State private var customSymbol: String?
    @State private var accent: AppAccent?
    @State private var icon: AppIcon = .document
    @State private var address = ""
    @State private var token = ""
    @State private var cloud = false
    @State private var importing = false
    @State private var busy = false
    @State private var problem: String?
    @State private var trusted = false
    @State private var clearToken = false

    init(library: AppLibrary, initial: SetupPage, design: @escaping (LibraryApp?) -> Void, finish: @escaping (LibraryApp) -> Void) {
        self.library = library
        self.design = design
        self.finish = finish
        _page = State(initialValue: initial)
    }

    private func push(_ next: SetupPage) {
        previous.append(page)
        page = next
    }

    var body: some View {
        setupContent
        .onChange(of: page.id, initial: true) { _, _ in
            example = false
            customSymbol = nil
            accent = nil
            trusted = false
            cloud = false
            token = ""
            address = ""
            switch page {
            case .create(let template): icon = template; name = library.uniqueName(template.rawValue.capitalized)
            case .install(let url): icon = .document; name = library.uniqueName(url.deletingPathExtension().lastPathComponent)
            case .remote: icon = .remote; name = ""
            case .edit(let app):
                customSymbol = app.customSymbol
                accent = app.accent
                icon = app.icon; name = app.name; address = app.endpoint?.absoluteString ?? ""
            default: break
            }
        }
        .fileImporter(isPresented: $importing, allowedContentTypes: [.relaDocument]) { result in
            do { push(.install(try result.get())) } catch { problem = error.localizedDescription }
        }
        .alert("Sail", isPresented: .presenting($problem)) { Button("OK") {} } message: { Text(problem ?? "") }
        .interactiveDismissDisabled(busy)
    }

    @ViewBuilder private var setupContent: some View {
        #if os(macOS)
        if case .add = page {
            VStack(alignment: .leading, spacing: 20) {
                Text("Add App").font(.title2.bold()).accessibilityAddTraits(.isHeader)
                MacAppChoices(templates: { push(.templates) }, design: { design(nil) },
                              install: { importing = true }, connect: { push(.remote) })
                HStack {
                    Spacer()
                    Button("Cancel", role: .cancel) { dismiss() }
                        .keyboardShortcut(.cancelAction)
                }
            }
            .padding(24)
            .frame(width: 520)
            .fixedSize(horizontal: false, vertical: true)
            .background(Color.primary.opacity(0.04).background(.background))
        } else {
            setupNavigation.frame(minWidth: 480, idealWidth: 520, minHeight: 540)
        }
        #else
        setupNavigation
        #endif
    }

    private var setupNavigation: some View {
        NavigationStack {
            Group {
                switch page {
                case .design(let original):
                    AppDesigner(library: library, original: original, busy: $busy, finish: finish)
                #if !os(macOS)
                case .add:
                    ScrollView {
                        VStack(spacing: 12) {
                            ActionRow(title: "Create an app", detail: "Start with a template", symbol: "sparkles", color: .teal) { push(.templates) }
                            ActionRow(title: "Design an app", detail: "Start from scratch", symbol: "square.and.pencil", color: .orange) {
                                push(.design(nil))
                            }
                            ActionRow(title: "Install an app", detail: AppIcon.document.description, symbol: "folder.fill", color: .blue) { importing = true }
                            ActionRow(title: "Connect to a server", detail: AppIcon.remote.description, symbol: "network", color: .indigo) { push(.remote) }
                        }.padding(20)
                    }
                #endif
                case .templates:
                    ScrollView {
                        VStack(spacing: 12) {
                            ForEach(AppIcon.templates, id: \.self) { template in
                                ActionRow(title: template.rawValue.capitalized, detail: template.description,
                                          symbol: template.symbol, color: template.tint) { push(.create(template)) }
                            }
                        }.padding(20)
                    }
                case .hidden:
                    List(library.hidden) { app in
                        HStack {
                            app.tile(34)
                            Text(app.name)
                            Spacer()
                            Button("Restore") {
                                var restored = app
                                restored.hidden = false
                                library.store(restored)
                                finish(restored)
                            }
                        }
                    }
                default: form
                }
            }
            .navigationTitle(page.id)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(previous.isEmpty ? "Cancel" : "Back") {
                        if let prior = previous.popLast() { page = prior } else { dismiss() }
                    }.disabled(busy)
                }
            }
        }
    }

    private var editing: LibraryApp? {
        if case .edit(let app) = page { return app }
        return nil
    }
    private var remote: Bool {
        if case .remote = page { return true }
        return editing?.source == .remote
    }
    private var clean: String { name.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var canSave: Bool {
        if case .install = page, !trusted { return false }
        return remote ? !address.isEmpty : !clean.isEmpty
    }

    private var form: some View {
        Form {
            Section("Appearance") {
                TextField(remote ? "App name (optional)" : "App name", text: $name)
                    .font(.headline)
                NavigationLink {
                    AppearancePicker(icon: icon, symbol: $customSymbol, accent: $accent)
                } label: {
                    HStack(spacing: 14) {
                        AppTile(symbol: customSymbol ?? icon.symbol, tint: (accent ?? icon.defaultAccent).color, side: 46)
                        VStack(alignment: .leading) {
                            Text("Icon and color")
                            Text((accent ?? icon.defaultAccent).rawValue.capitalized)
                                .font(.subheadline).foregroundStyle(.secondary)
                        }
                    }.padding(.vertical, 4)
                }
            }
            if remote {
                Section {
                    TextField("https://example.com", text: $address)
                        .autocorrectionDisabled()
                        #if os(iOS)
                        .textInputAutocapitalization(.never).keyboardType(.URL)
                        #endif
                        .onChange(of: address) { _, _ in token = "" }
                        .disabled(editing != nil)
                    SecureField(editing == nil ? "Token (optional)" : "New token (leave blank to keep)", text: $token)
                        .disabled(clearToken)
                    if editing != nil { Toggle("Remove saved token", isOn: $clearToken) }
                } header: { Text("Server address") } footer: {
                    Text("Credentials stay in Keychain on this device. This app needs a network connection.")
                }
            } else if case .install(let url) = page {
                Section {
                    Label(url.lastPathComponent, systemImage: "doc")
                    Text("Sail installs a separate copy on this device. Apps can run scripts and background jobs with Sail’s permissions.")
                    Toggle("I trust this app and its source", isOn: $trusted)
                }
            } else if editing?.source == .personal {
                Section {
                    Label(PersonalWorkspace.shared.connected ? "Connected to iCloud" : "On this device", systemImage: "icloud")
                    Text("Use the storage menu in Notes to manage sync.")
                }
            } else {
                Section {
                    if case .create(.tasks) = page {
                        Toggle("Include example project", isOn: $example)
                        Text("Explore three linked tasks on the board, calendar and timeline.")
                            .font(.footnote).foregroundStyle(.secondary)
                    }
                    #if SAIL_CLOUD
                    if case .create(.notes) = page, !library.hasPersonal {
                        Toggle("Use iCloud Notes", isOn: $cloud)
                        Text("Open your private Sail notes across devices. One shared notes app is available per iCloud account.")
                            .font(.footnote).foregroundStyle(.secondary)
                    }
                    #endif
                    if !cloud { Label("Stored on this device", systemImage: "internaldrive") }
                } header: {
                    Text("Storage")
                }
            }
            #if os(iOS)
            Section {
                Button { save() } label: {
                    HStack {
                        if busy { DelayedProgress { ProgressView().controlSize(.small) } }
                        Text(buttonTitle).frame(maxWidth: .infinity)
                    }
                }
                .buttonStyle(.borderedProminent).controlSize(.large).disabled(!canSave)
            }
            #endif
        }.formStyle(.grouped).disabled(busy)
        #if os(macOS)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(buttonTitle, action: save).disabled(busy || !canSave)
            }
        }
        #endif
    }

    private var buttonTitle: String {
        switch page {
        case .edit: "Save"
        case .remote: "Connect"
        case .install: "Install app"
        default: cloud ? "Open iCloud Notes" : "Create app"
        }
    }

    private func save() {
        busy = true
        Task {
            defer { busy = false }
            do {
                var app = editing ?? LibraryApp(name: clean, icon: icon, source: remote ? .remote : cloud ? .personal : .document)
                app.name = clean
                app.icon = icon
                app.customSymbol = customSymbol
                app.accent = accent
                if remote {
                    let url = try LibraryApp.server(address)
                    app.endpoint = url
                    if clean.isEmpty { app.name = library.uniqueName(url.host ?? "Remote") }
                }
                guard !library.entries.contains(where: { $0.id != app.id && $0.name.localizedCaseInsensitiveCompare(app.name) == .orderedSame }) else {
                    throw WorkspaceError(message: "An app already uses that name. Choose another name.")
                }
                if let url = app.endpoint, clearToken || !token.isEmpty {
                    guard app.keychain.set(clearToken ? nil : token, for: Origin(url)) else {
                        throw WorkspaceError(message: "Couldn’t update the token in Keychain.")
                    }
                }
                switch page {
                case .install(let file): try await library.install(app, from: file)
                case .create(let template) where !cloud: try await library.install(app, template: template, example: example)
                default: library.store(app)
                }
                #if SAIL_CLOUD
                if cloud {
                    await PersonalWorkspace.shared.open()
                    if !PersonalWorkspace.shared.connected { await PersonalWorkspace.shared.connect() }
                }
                #endif
                finish(app)
            } catch { problem = error.localizedDescription }
        }
    }
}
#endif
