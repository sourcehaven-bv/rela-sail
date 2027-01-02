#if PERSONAL
import HalyardUI
import SwiftUI
import HalyardSettings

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
    @State private var pairing = ""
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
            clearToken = false
            cloud = false
            pairing = ""
            token = ""
            address = ""
            switch page {
            case .create(let template): icon = template; name = library.uniqueName(template.rawValue.capitalized)
            case .install(let url): icon = .document; name = library.uniqueName(url.deletingPathExtension().lastPathComponent)
            case .remote: icon = .remote; name = ""
            case .edit(let app):
                cloud = app.cloudZone != nil && app.syncEnabled != false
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
        switch page {
        case .add:
            setupSheet("Add App") {
                MacAppChoices(templates: { push(.templates) }, design: { design(nil) },
                              install: { importing = true }, connect: { push(.remote) })
            }
        case .templates:
            setupSheet("Choose a Template", detail: "You can change the name, icon and fields later.") {
                MacTemplateChoices { push(.create($0)) }
            }
        case .create:
            setupSheet("New App", saveTitle: "Create App") {
                MacAppIdentity(name: $name, icon: icon, symbol: $customSymbol, accent: $accent)
                creationOptions
            }
        case .install(let file):
            setupSheet("Install App", saveTitle: "Install App") {
                MacAppIdentity(name: $name, icon: icon, symbol: $customSymbol, accent: $accent)
                installDetails(file)
                creationOptions
            }
        case .remote:
            setupSheet("Connect to a Server", detail: "Use an existing online app. You’ll need a network connection.",
                       saveTitle: "Connect") {
                serverDetails
                MacAppIdentity(name: $name, icon: icon, symbol: $customSymbol, accent: $accent,
                               suggestedName: suggestedServerName, focusName: false)
            }
        case .edit:
            setupSheet("App Settings", saveTitle: "Save") {
                MacAppIdentity(name: $name, icon: icon, symbol: $customSymbol, accent: $accent,
                               suggestedName: remote ? suggestedServerName : nil, focusName: true)
                if remote {
                    serverDetails
                } else {
                    creationOptions
                }
            }
        case .hidden:
            setupSheet("Hidden Apps", detail: library.hidden.isEmpty ? nil : "Restore an app to show it in My Apps again.") {
                MacHiddenApps(library: library)
            }
        case .design:
            setupNavigation.frame(minWidth: 480, idealWidth: 520, minHeight: 540)
        }
        #else
        setupNavigation
        #endif
    }

    private func goBack() {
        if let prior = previous.popLast() { page = prior } else { dismiss() }
    }

    private var cancelButton: some View {
        Button(action: goBack) {
            #if os(iOS)
            Label(previous.isEmpty ? "Cancel" : "Back", systemImage: previous.isEmpty ? "xmark" : "chevron.left")
                .labelStyle(.iconOnly)
            #else
            Text(previous.isEmpty ? "Cancel" : "Back")
            #endif
        }
        .disabled(busy)
    }

    #if os(macOS)
    @FocusState private var addressFocused: Bool

    private var suggestedServerName: String {
        guard let host = (try? LibraryApp.server(address))?.host else { return "Use the server name" }
        return library.uniqueName(host, excluding: editing?.id)
    }

    private var serverDetails: some View {
        VStack(alignment: .leading, spacing: 14) {
            VStack(alignment: .leading, spacing: 6) {
                Text("Server address").font(.headline)
                if editing != nil {
                    Text(address).textSelection(.enabled).lineLimit(2).truncationMode(.middle).help(address)
                } else {
                    addressField.focused($addressFocused).accessibilityLabel("Server address")
                }
            }
            VStack(alignment: .leading, spacing: 6) {
                Text("Access token (optional)").font(.headline)
                SecureField(editing == nil ? "Enter a token if your server requires one" : "Leave blank to keep the current token", text: $token)
                    .accessibilityLabel("Access token (optional)")
                    .disabled(clearToken)
                Label("Saved in Keychain on this Mac.", systemImage: "key")
                    .font(.callout).foregroundStyle(.secondary)
                if editing != nil {
                    Toggle("Remove saved token", isOn: $clearToken).toggleStyle(.checkbox).controlSize(.regular)
                }
            }
        }
        .textFieldStyle(.roundedBorder).controlSize(.large)
        .padding(16).libraryPanel()
        .onAppear { addressFocused = editing == nil }
    }

    private func installDetails(_ file: URL) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Label(file.lastPathComponent, systemImage: "doc")
                .font(.headline)
                .lineLimit(2).truncationMode(.middle)
                .help(file.lastPathComponent)
            Text("Sail will install a separate copy on this Mac. The original file stays unchanged.")
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            Divider()
            HStack(alignment: .top, spacing: 10) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .foregroundStyle(.orange).accessibilityLabel("Warning")
                installWarning
                    .fixedSize(horizontal: false, vertical: true)
            }
            Toggle("I trust this app and its source", isOn: $trusted).toggleStyle(.checkbox)
        }
        .padding(16).libraryPanel()
    }

    private func setupSheet(_ title: String, detail: String? = nil, saveTitle: String? = nil,
                            @ViewBuilder content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: 20) {
            VStack(alignment: .leading, spacing: 5) {
                Text(title).font(.title2.bold()).accessibilityAddTraits(.isHeader)
                if let detail { Text(detail).foregroundStyle(.secondary) }
            }
            content().disabled(busy)
            HStack {
                if saveTitle != nil && !remote {
                    let inCloud = cloud
                    Label(inCloud ? "iCloud" : "On this Mac", systemImage: inCloud ? "icloud" : "internaldrive")
                        .foregroundStyle(.secondary)
                }
                Spacer()
                if busy { DelayedProgress { ProgressView().controlSize(.small) } }
                if case .hidden = page {
                    Button("Done") { dismiss() }.keyboardShortcut(.defaultAction)
                } else {
                    cancelButton.keyboardShortcut(.cancelAction)
                }
                if let saveTitle {
                    Button(saveTitle, action: save)
                        .keyboardShortcut(.defaultAction)
                        .buttonStyle(.borderedProminent)
                        .disabled(busy || !canSave)
                }
            }
        }
        .padding(24)
        .frame(width: 520)
        .fixedSize(horizontal: false, vertical: true)
        .libraryBackground()
    }
    #endif

    private var designing: Bool {
        if case .design = page { return true }
        return false
    }

    private var setupNavigation: some View {
        NavigationStack {
            Group {
                switch page {
                case .design(let original):
                    AppDesigner(library: library, original: original, busy: $busy, cancel: goBack, finish: finish)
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
                #else
                default: EmptyView()
                #endif
                }
            }
            .navigationTitle(page.id)
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                if !designing {
                    ToolbarItem(placement: .cancellationAction) { cancelButton }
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
    private var installWarning: Text {
        Text("While open, this app can automatically send data to other services or change and delete its records. If you weren’t expecting this file, verify it with the sender before installing.")
    }

    private var canSave: Bool {
        if case .install = page, !trusted { return false }
        return remote ? !address.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty : !clean.isEmpty
    }

    private var addressField: some View {
        TextField("https://example.com", text: $address)
            .autocorrectionDisabled()
            #if os(iOS)
            .textInputAutocapitalization(.never).keyboardType(.URL)
            #endif
            .onChange(of: address) { _, _ in token = "" }
            .disabled(editing != nil)
    }

    @ViewBuilder private var creationOptions: some View {
        if case .create(let template) = page, let option = template.starter?.example,
           !cloud || pairing.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            setupOption(option.label, isOn: $example, detail: option.detail)
        }
        #if SAIL_CLOUD
        if editing?.isParticipant == true {
            Label("Shared through iCloud", systemImage: "person.2")
            Text("The owner manages your access. Name, icon and color changes stay on this device.")
                .font(.footnote).foregroundStyle(.secondary)
        } else {
            cloudOptions
        }
        #endif
    }

    #if SAIL_CLOUD
    @ViewBuilder private var cloudOptions: some View {
        setupOption("Sync with iCloud", isOn: $cloud,
                    detail: "Sync records and links while this app is open. Files, comments and app settings stay on this device.")
        if cloud {
            if let code = editing?.cloudZone {
                DisclosureGroup("Connect another device") {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("On your other device, open a matching app with the same iCloud account. In App Settings, turn on sync and enter this code to combine records from both devices.")
                            .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                        Text(code).font(.footnote.monospaced()).textSelection(.enabled)
                        Button("Copy pairing code", systemImage: "doc.on.doc") {
                            #if os(macOS)
                            NSPasteboard.general.clearContents()
                            NSPasteboard.general.setString(code, forType: .string)
                            #else
                            UIPasteboard.general.string = code
                            #endif
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.top, 6)
                }
            } else {
                TextField("Pairing code from another device (optional)", text: $pairing)
                Text("Leave blank for a new app. To combine records, enter the code from App Settings on your other device. Use the same iCloud account and app structure.")
                    .font(.footnote).foregroundStyle(.secondary)
            }
        }
    }
    #endif

    @ViewBuilder private func setupOption(_ title: String, isOn: Binding<Bool>, detail: String) -> some View {
        #if os(macOS)
        Toggle(isOn: isOn) {
            VStack(alignment: .leading, spacing: 4) {
                Text(title).font(.headline)
                Text(detail).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .toggleStyle(.switch)
        .accessibilityLabel(title)
        .accessibilityHint(detail)
        .padding(16).libraryPanel()
        #else
        Toggle(isOn: isOn) {
            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                Text(detail).font(.footnote).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            }.padding(.vertical, 4)
        }
        #endif
    }

    #if os(iOS)
    private var form: some View {
        Form {
            Section("Appearance") {
                TextField(remote ? "App name (optional)" : "App name", text: $name)
                    .font(.headline)
                NavigationLink {
                    AppearancePicker(icon: icon, symbol: $customSymbol, accent: $accent)
                        .navigationTitle("Icon and color")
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
                    addressField
                    SecureField(editing == nil ? "Token (optional)" : "New token (leave blank to keep)", text: $token)
                        .disabled(clearToken)
                    if editing != nil { Toggle("Remove saved token", isOn: $clearToken) }
                } header: { Text("Server address") } footer: {
                    Text("Credentials stay in Keychain on this device. This app needs a network connection.")
                }
            } else if case .install(let url) = page {
                Section {
                    Label(url.lastPathComponent, systemImage: "doc")
                    Text("Sail installs a separate copy on this device. The original file stays unchanged.")
                    installWarning
                    Toggle("I trust this app and its source", isOn: $trusted)
                }
                Section("Storage") { creationOptions }
            } else {
                Section {
                    creationOptions
                    if !cloud { Label("Stored on this device", systemImage: "internaldrive") }
                } header: {
                    Text("Storage")
                }
            }
        }
        .formStyle(.grouped)
        .disabled(busy)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(action: save) {
                    if busy { ProgressView() }
                    else { Label(buttonTitle, systemImage: "checkmark").labelStyle(.iconOnly) }
                }
                .buttonStyle(.borderedProminent)
                .disabled(busy || !canSave)
            }
        }
    }

    private var buttonTitle: String {
        switch page {
        case .edit: "Save"
        case .remote: "Connect"
        case .install: "Install app"
        default: "Create app"
        }
    }

    #endif

    private func save() {
        guard canSave, !busy else { return }
        busy = true
        Task {
            defer { busy = false }
            do {
                var app = editing ?? LibraryApp(name: clean, icon: icon, source: remote ? .remote : .document)
                #if SAIL_CLOUD
                if !remote {
                    app.syncEnabled = cloud
                    if cloud && app.cloudZone == nil {
                        let code = pairing.trimmingCharacters(in: .whitespacesAndNewlines)
                        guard let zone = code.isEmpty ? app.id : UUID(uuidString: code) else {
                            throw WorkspaceError(message: "Check the pairing code in App Settings.")
                        }
                        app.cloudZone = zone.uuidString
                        guard !library.entries.contains(where: { $0.cloudZone == app.cloudZone }) else {
                            throw WorkspaceError(message: "Another app on this device already uses this code.")
                        }
                    }
                }
                #endif
                app.name = clean
                app.icon = icon
                app.customSymbol = customSymbol
                app.accent = accent
                if remote {
                    let url = try LibraryApp.server(address)
                    app.endpoint = url
                    if clean.isEmpty { app.name = library.uniqueName(url.host ?? "Remote", excluding: editing?.id) }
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
                case .create(let template): try await library.install(app, template: template, example: example)
                default: library.store(app)
                }
                finish(app)
            } catch { problem = error.localizedDescription }
        }
    }
}
#endif
