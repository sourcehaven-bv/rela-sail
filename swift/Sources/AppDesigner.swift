#if PERSONAL
import Foundation
import Halyard
import HalyardComponents
import HalyardUI
import SwiftUI

struct AppDesigner: View {
    let library: AppLibrary
    let original: LibraryApp?
    @AppStorage("showFieldCounts") private var showFieldCounts = true
    @State private var showsPreview = true
    @Binding var busy: Bool
    var initialRoute = "/design"
    var cancel: () -> Void = {}
    let finish: (LibraryApp) -> Void
    @State private var session = DesignSession(capabilities: Renderers.components().caps.joined(separator: ","))
    @State private var revision = 0
    @State private var sidebarRevision = 0
    @State private var path = "/design"
    @State private var trail: [String] = []
    @State private var selected: String?
    @State private var draft = DesignDraft(plan: DesignPlan(), schema: [:])
    @State private var name = ""
    @State private var initialName = ""

    private var hasChanges: Bool {
        !draft.plan.changes.isEmpty || name != initialName ||
            symbol != original?.customSymbol || accent != original?.accent || chat.pending
    }

    private var designTint: Color { (accent ?? original?.icon.defaultAccent)?.color ?? .accentColor }

    @State private var problem: String?
    @State private var chat = DesignConversation()
    @State private var ready = false
    @State private var openingError: String?
    @State private var discarding = false
    @State private var symbol: String?
    @State private var accent: AppAccent?

    var body: some View {
        Group {
            if ready {
                #if os(macOS)
                NavigationSplitView {
                    VStack(alignment: .leading, spacing: 0) {
                        Button { navigate("/design") } label: {
                            HStack(spacing: 10) {
                                AppTile(symbol: symbol ?? original?.icon.symbol ?? "square.stack.3d.up.fill",
                                        tint: designTint, side: 32)
                                Text(name).font(.headline).lineLimit(2)
                            }.frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
                        }
                        .buttonStyle(DesignerSidebarStyle()).padding(.horizontal, 16).padding(.vertical, 12)
                        .help("Show app overview")
                        pane("/design")
                    }
                    .foregroundStyle(paneLabel)
                    .environment(\.colorScheme, windowEnvironment.colorScheme)
                    .environment(\.designerSelection, sidebarSelection)
                    .disabled(chat.pending)
                    .opacity(chat.pending ? 0.5 : 1)
                    .navigationSplitViewColumnWidth(min: 218, ideal: 248, max: 330)
                } detail: {
                    detail
                        .frame(minWidth: 380, minHeight: 380)
                        .inspector(isPresented: Binding(
                            get: { canPreview && showsPreview },
                            set: { if canPreview { showsPreview = $0 } }
                        )) {
                            if let selected {
                                pane("/design/preview/" + selected)
                                    .environment(\.paneInspectorTitle, "Form preview")
                                    .foregroundStyle(paneLabel)
                                    .buttonStyle(.borderless)
                                    .menuStyle(.borderlessButton)
                                    .environment(\.colorScheme, windowEnvironment.colorScheme)
                                    .inspectorColumnWidth(min: 300, ideal: 334, max: 460)
                            }
                        }
                }
                .toolbar {
                    if path != "/design" {
                        ToolbarItem(placement: .navigation) {
                            Button("Back", systemImage: "chevron.left") { back() }
                                .labelStyle(.iconOnly).keyboardShortcut("[", modifiers: .command)
                                .help("Go back").disabled(chat.pending)
                        }
                    }
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Close") { if hasChanges { discarding = true } else { cancel() } }
                            .help("Close app designer")
                    }
                    if canPreview {
                        ToolbarItem {
                            Toggle("Show Preview", systemImage: "sidebar.right", isOn: $showsPreview)
                                .labelStyle(.iconOnly).help(showsPreview ? "Hide preview" : "Show preview")
                        }
                    }
                }
                .confirmationDialog("Discard this design?", isPresented: $discarding) {
                    Button("Discard changes", role: .destructive, action: cancel)
                    Button("Keep editing", role: .cancel) {}
                }
                #else
                pane(path)
                    .navigationBarTitleDisplayMode(.inline)
                    .toolbar {
                        ToolbarItem(placement: .cancellationAction) {
                            if path == "/design" {
                                Button {
                                    if hasChanges { discarding = true } else { cancel() }
                                } label: { Label("Cancel", systemImage: "xmark") }
                            } else {
                                Button { back() } label: { Label("Back", systemImage: "chevron.left") }
                                    .disabled(chat.pending)
                            }
                        }
                    }
                    .confirmationDialog("Discard this design?", isPresented: $discarding) {
                        Button("Discard changes", role: .destructive, action: cancel)
                        Button("Keep editing", role: .cancel) {}
                    }
                    .interactiveDismissDisabled(hasChanges || path != "/design")
                #endif
            } else if let openingError {
                ContentUnavailableView {
                    Label("Couldn’t open designer", systemImage: "exclamationmark.triangle")
                } description: {
                    Text(openingError)
                } actions: {
                    Button("Close", action: cancel)
                }
            } else { DelayedProgress { ProgressView() } }
        }
        .tint(designTint)
        .disabled(busy)
        .task {
            do {
                symbol = original?.customSymbol
                accent = original?.accent
                try await DocumentCommand(op: "designer-open", path: original?.file.path(percentEncoded: false),
                    destination: session.destination.path(percentEncoded: false), session: session.id,
                    appName: library.uniqueName(original?.name ?? "My app"),
                    temporaryDirectory: URL.temporaryDirectory.path(percentEncoded: false)).execute()
                try await refresh()
                initialName = name
                ready = true
                if initialRoute != "/design" { navigate(initialRoute) }
            } catch { openingError = error.localizedDescription }
        }
        .onDisappear {
            chat.discard()
            let current = session
            Task {
                try? await DocumentCommand(op: "designer-close", session: current.id).execute()
                try? FileManager.default.removeItem(at: current.destination)
            }
        }
        .onChange(of: chat.visible) { _, visible in
            if !visible && isAssistant(path) { back() }
        }
        .alert("Designer", isPresented: .presenting($problem)) { Button("OK") {} } message: { Text(problem ?? "") }
    }

    #if os(macOS)
    // Resolve the label in the window, outside the sidebar and inspector materials.
    @Environment(\.self) private var windowEnvironment
    private var paneLabel: Color { Color(Color.primary.resolve(in: windowEnvironment)) }

    private var canPreview: Bool {
        selected != nil && ["/design/entity/", "/design/field/", "/design/link/"].contains { path.hasPrefix($0) }
    }

    @ViewBuilder private var detail: some View {
        if path == "/design" { overview }
        else {
            VStack(spacing: 0) {
                if let selected, path.hasPrefix("/design/field/") || path.hasPrefix("/design/link/") {
                    HStack(spacing: 6) {
                        Label(draft.schema[selected]?.label ?? selected, systemImage: "square.stack")
                        Image(systemName: "chevron.right").font(.caption2).accessibilityHidden(true)
                        Text(path.hasPrefix("/design/link/") ? "Relationships" : "Fields")
                    }.font(.callout).foregroundStyle(.secondary)
                        .padding(.horizontal, 20).padding(.top, 14)
                        .frame(maxWidth: 660, alignment: .leading)
                }
                pane(path)
            }
        }
    }

    private func presentation(_ route: String) -> PanePresentation {
        if route == "/design" { return .sidebar }
        if route.hasPrefix("/design/preview/") && path != route { return .inspector }
        if isAssistant(route) || route == "/design/examples" { return .canvas }
        return .settings
    }

    private var sidebarSelection: String {
        if canPreview, let selected { return "/design/entity/" + selected }
        if isAssistant(path) { return "/design/assistant" }
        return trail.first ?? path
    }

    private func navigationIcon(_ route: String, label: String = "") -> String {
        if route.hasPrefix("/design/config/studio/") {
            switch label {
            case "Lua scripts": return "chevron.left.forwardslash.chevron.right"
            case "Automations": return "bolt"
            default: return "rectangle.3.group"
            }
        }
        return switch route {
        case "/design/new": "plus.circle"
        case "/design/assistant": "sparkles"
        case "/design/examples": "square.grid.2x2"
        case "/design/view": "rectangle.split.3x1"
        case "/design/settings": "gearshape"
        case "/design/config": "slider.horizontal.3"
        case "/design/review": "checklist"
        default:
            if route.hasPrefix("/design/entity/") { "square.stack" }
            else { "square.grid.2x2" }
        }
    }

    private var overview: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 22) {
                HStack(spacing: 16) {
                    AppTile(symbol: symbol ?? original?.icon.symbol ?? "square.stack.3d.up.fill",
                            tint: designTint, side: 56)
                    VStack(alignment: .leading, spacing: 4) {
                        Text(name).font(.largeTitle.bold()).lineLimit(2)
                        if let original {
                            Text("Editing a copy of \(original.name)").foregroundStyle(.secondary)
                        }
                    }
                }
                Text(draft.schema.isEmpty
                     ? "Start with a record type, like a book or a trip. Add fields for the details you want to keep."
                     : "Choose a record type in the sidebar to edit its fields and relationships.")
                    .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                ChoiceGroup {
                    shortcut("/design/new", "Add entity", "Define a new kind of record.")
                    ChoiceDivider()
                    if draft.schema.isEmpty {
                        shortcut("/design/examples", "Start with an example", "Explore Library, Trips or Garden.")
                    } else {
                        shortcut("/design/view", "Add a view", "Choose a list, board, calendar or timeline.")
                    }
                    ChoiceDivider()
                    shortcut("/design/assistant", "Apple Intelligence", "Describe the changes you want to make.")
                }
                if !draft.schema.isEmpty && hasChanges && !chat.pending {
                    ChoiceGroup {
                        shortcut("/design/review", "Review changes", "Check your edits before saving a new app.")
                    }
                }
            }
            .frame(maxWidth: 500, alignment: .leading)
            .padding(32).frame(maxWidth: .infinity)
        }
        .libraryBackground()
        .navigationTitle("App Designer")
    }

    private func shortcut(_ route: String, _ title: String, _ detail: String) -> some View {
        AppChoice(title, detail, symbol: navigationIcon(route)) { navigate(route) }
            .disabled(chat.pending)
    }
    #endif

    private func pane(_ route: String) -> some View {
        let current = session
        #if os(macOS)
        let fromSidebar = route == "/design"
        #else
        let fromSidebar = false
        #endif
        return PagePane(path: route, revision: route == "/design" ? sidebarRevision : revision,
                        renderers: renderers(route), showsTitle: false,
                        load: { try await current.page($0) },
                        submit: { try await current.submit($0) },
                        navigate: { to, _ in navigate(to, fromSidebar: fromSidebar) })
            #if os(macOS)
            .environment(\.panePresentation, presentation(route))
            .environment(\.paneFormWidth, studioPath(route).first == "scripts" ? .infinity : 660)
            .environment(\.defaultMinListRowHeight, route == "/design" ? 30 : 38)
            .textFieldStyle(.roundedBorder)
            #else
            .environment(\.panePresentation, .settings)
            #endif
    }

    private func studioPath(_ route: String) -> [String] {
        guard route.hasPrefix("/design/config/studio/") else { return [] }
        var encoded = String(route.split(separator: "/").last ?? "")
            .replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        while !encoded.count.isMultiple(of: 4) { encoded.append("=") }
        guard let data = Data(base64Encoded: encoded) else { return [] }
        return (try? JSONDecoder().decode([String].self, from: data)) ?? []
    }

    // Only the private designer provider can request these local renderers.
    private func renderers(_ route: String) -> Renderers {
        var r = Renderers.components()
        let studio = studioPath(route)
        if studio.count == 3, studio.first == "detail" {
            let fields = draft.schema[studio[1]]?.properties ?? [:]
            let labels = fields.mapValues { $0.label ?? "" }
            r.formControl("order") { control in
                AnyView(DetailOrder(control: control, labels: labels))
            }
            let name = fields[studio[2]]?.label ?? studio[2]
            r.formControl("place") { control in
                AnyView(DetailPlacement(control: control, name: name))
            }
        }
        if studio.first == "presentation" {
            r.formControl("layout") { AnyView(ListPresentationControl(control: $0)) }
            r.formControl("symbol") { AnyView(RowIconChoice(control: $0)) }
            if studio.count == 3 {
                let values = (draft.schema[studio[1]]?.properties ?? [:])[studio[2]]?.values ?? ["true", "false"]
                for key in values {
                    r.formControl("symbol_" + key) { AnyView(RowIconChoice(control: $0)) }
                }
            }
        }
        r.formControl("key") { control in
            guard !control.required, control.siblingText("label") != nil else { return nil }
            let source = route.hasPrefix("/design/link/") ? String(route.dropFirst("/design/link/".count)) : nil
            return AnyView(AutomaticKey(control: control, source: source))
        }
        if route == "/design/settings" {
            r.formControl("name") { control in
                AnyView(VStack(alignment: .leading, spacing: 16) {
                    Text("App name").font(.headline)
                    control.textField(TextField("App name", text: control.value).labelsHidden())
                    Divider()
                    AppearancePicker(icon: original?.icon ?? .document, symbol: $symbol, accent: $accent)
                        .frame(maxWidth: .infinity)
                        #if os(macOS)
                        .frame(height: 440)
                        #else
                        .frame(minHeight: 580)
                        #endif
                }.padding(.vertical, 6))
            }
        }
        if studio.first == "scripts", studio.count == 3, ["new", "edit"].contains(studio[1]) {
            r.formControl("code") { AnyView(ScriptEditor(control: $0)) }
        }
        if studio.count == 3, studio[0] == "automation", ["flow", "trigger"].contains(studio[1]) {
            let fields = draft.schema[studio[2]]?.properties
            r.formControl("stages") { control in
                AnyView(WorkflowStages(control: control, field: fields?[control.siblingText("field") ?? ""]))
            }
            for (name, source) in [("becomes", "field"), ("value", "target")] {
                r.formControl(name) { control in
                    AnyView(AutomationValue(control: control, field: fields?[control.siblingText(source) ?? ""]))
                }
            }
        }
        switch route {
        #if os(macOS)
        case "/design":
            r.block(Baseline.EntryV1.self, ownControls: true) { item in
                if let action = item.actions.first, let to = action.to {
                    DesignerSidebarButton(destination: to) { item.perform(action) } label: {
                        HStack(spacing: 10) {
                            Image(systemName: self.navigationIcon(to, label: action.label))
                                .foregroundStyle(.tint).frame(width: 19)
                            Text(verbatim: action.label).lineLimit(2)
                            Spacer(minLength: 0)
                            if showFieldCounts && to.hasPrefix("/design/entity/") {
                                Text(verbatim: item.props.text).font(.caption).foregroundStyle(.secondary)
                            }
                        }
                        .padding(.horizontal, 8).padding(.vertical, 7)
                    }
                    .help(item.props.text)
                } else {
                    Text(verbatim: item.name ?? "")
                }
            }
        #endif
        case _ where isAssistant(route):
            r.block(Baseline.EntryV1.self, ownControls: true) { _ in
                DesignPanel(chat: chat, draft: draft, selected: selected) {
                    if let result = chat.accept(current: draft.plan) { append(result.plan.changes) }
                }
                #if os(macOS)
                .frame(maxWidth: 680, minHeight: 440, alignment: .topLeading)
                .frame(maxWidth: .infinity)
                #else
                .frame(minHeight: 450)
                #endif
            }
        case "/design/examples":
            r.block(Baseline.EntryV1.self, ownControls: true) { _ in
                VStack(alignment: .leading, spacing: 18) {
                    ForEach(DesignExample.allCases, id: \.self) { example in
                        #if os(macOS)
                        ActionRow(title: example.rawValue, detail: example.detail, symbol: example.symbol, color: example.accent.color) {
                            symbol = example.symbol
                            accent = example.accent
                            append(example.changes)
                        }
                        #else
                        Button {
                            symbol = example.symbol
                            accent = example.accent
                            append(example.changes)
                        } label: {
                            HStack(spacing: 12) {
                                AppTile(symbol: example.symbol, tint: example.accent.color, side: 40)
                                VStack(alignment: .leading, spacing: 3) {
                                    Text(example.rawValue).font(.headline)
                                    Text(example.detail).font(.subheadline).foregroundStyle(.secondary)
                                }
                                Spacer()
                                Image(systemName: "plus.circle").foregroundStyle(.tint)
                            }
                            .frame(minHeight: 44).contentShape(Rectangle())
                        }.buttonStyle(.plain)
                        #endif
                    }
                }
            }
        #if os(macOS)
        case _ where route.hasPrefix("/design/entity/") || route.hasPrefix("/design/view") ||
                     route.hasPrefix("/design/config") || route.hasPrefix("/design/review"):
            r.block(Baseline.EntryV1.self, ownControls: true) { item in
                DesignerDestination(item: item, route: route, changes: self.draft.plan.changes)
            }
        #endif
        default: break
        }
        return r
    }

    private func append(_ changes: [SchemaChange]) {
        run {
            try await DocumentCommand(op: "designer-accept", session: session.id,
                                      body: JSONEncoder().encode(changes)).execute()
            try await refresh()
            trail = []
            path = "/design/review"
        }
    }

    private func navigate(_ to: String, fromSidebar: Bool = false) {
        guard !chat.pending else { return }
        run {
            try await refresh()
            if to == "/design/done" {
                let copy = LibraryApp(name: library.uniqueName(name), icon: original?.icon ?? .document,
                                      source: .document, customSymbol: symbol, accent: accent)
                try await library.install(copy, from: session.destination)
                finish(copy)
                return
            }
            if isAssistant(to) {
                if to == "/design/assistant/script" {
                    chat.scope = .configuration(["scripts", "forms"])
                } else if to.hasPrefix("/design/config/assistant/") {
                    var key = String(to.split(separator: "/").last ?? "").replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
                    while !key.count.isMultiple(of: 4) { key.append("=") }
                    if let data = Data(base64Encoded: key) {
                        chat.scope = .configuration(try JSONDecoder().decode([String].self, from: data))
                    }
                } else { chat.scope = .automatic }
                chat.visible = true
            }
            if ["/design/entity/", "/design/field/", "/design/link/", "/design/preview/"].contains(where: { to.hasPrefix($0) }) {
                selected = String(to.split(separator: "/")[2])
            }
            if fromSidebar || to == "/design" || to == "/design/config" || to == "/design/review" {
                trail.removeAll()
            } else if let index = trail.lastIndex(of: to) {
                trail.removeSubrange(index...)
            } else if path != to && path != "/design" && !isAssistant(path) {
                trail.append(path)
            }
            // Icon and color are library metadata, outside the schema change list.
            if path == "/design/settings", to == "/design", original != nil, hasChanges {
                path = "/design/review"
            } else {
                path = to
            }
        }
    }

    private func refresh() async throws {
        let state: DesignSession.State = try await session.read("designer-read")
        let plan = DesignPlan(source: original?.file.path(percentEncoded: false), changes: state.changes)
        // Navigation alone should keep the sidebar and its scroll position.
        if name != state.name || draft.plan.changes != state.changes { sidebarRevision += 1 }
        name = state.name
        draft = DesignDraft(plan: plan, schema: state.schema, features: state.features)
        if draft.schema[selected ?? ""] == nil { selected = draft.schema.keys.sorted().first }
        revision += 1
    }

    private func isAssistant(_ path: String) -> Bool {
        path == "/design/assistant" || path == "/design/assistant/script" || path.hasPrefix("/design/config/assistant/")
    }

    private func back() {
        let leavingAssistant = isAssistant(path)
        path = trail.popLast() ?? "/design"
        if leavingAssistant { chat.visible = false }
    }

    private func run(_ work: @escaping @MainActor () async throws -> Void) {
        busy = true
        Task {
            defer { busy = false }
            do { try await work() } catch { problem = error.localizedDescription }
        }
    }
}

#if os(macOS)
private extension EnvironmentValues {
    @Entry var designerSelection = ""
}

// Navigation briefly disables the editor while it reads the draft. Keep
// the buttons disabled for all input methods without dimming the entire
// sidebar between frames. A sustained assistant operation still dims it.
private struct DesignerSidebarStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.opacity(configuration.isPressed ? 0.65 : 1)
    }
}

private struct DesignerSidebarButton<Label: View>: View {
    @Environment(\.designerSelection) private var selection
    let destination: String
    let action: () -> Void
    @ViewBuilder let label: () -> Label

    var body: some View {
        Button(action: action) {
            label()
                .background(.tint.opacity(selection == destination ? 0.18 : 0), in: .rect(cornerRadius: 7))
                .contentShape(Rectangle())
        }
        .buttonStyle(DesignerSidebarStyle())
        .accessibilityAddTraits(selection == destination ? .isSelected : [])
    }
}

private struct DesignerDestination: View {
    let item: BlockItem<Baseline.EntryV1>
    let route: String
    let changes: [SchemaChange]

    var body: some View {
        if let action = item.actions.first, let to = action.to {
            let field = to.hasPrefix("/design/field/")
            let adding = (field && to.split(separator: "/").count == 3) || to.hasPrefix("/design/link/")
                || to.hasPrefix("/design/config/create/") || to.hasPrefix("/design/config/add/")
            let catalog = route == "/design/config" || route.hasPrefix("/design/config/browse/")
            let change = route == "/design/review" && to.hasPrefix("/design/review/")
            Button { item.perform(action) } label: {
                HStack(spacing: 10) {
                    if adding {
                        Image(systemName: "plus.circle").foregroundStyle(.tint)
                    } else if change, let index = Int(to.dropFirst("/design/review/".count)), changes.indices.contains(index) {
                        DesignChangeIcon(edit: changes[index])
                    } else if route == "/design/view" {
                        Image(systemName: "square.stack").foregroundStyle(.tint)
                    }
                    if (field && !adding) || (catalog && !adding && !item.props.text.isEmpty && item.props.text.count <= 25) {
                        Text(verbatim: action.label)
                        Spacer(minLength: 10)
                        Text(verbatim: item.props.text).foregroundStyle(.secondary).font(.callout)
                            .multilineTextAlignment(.trailing)
                    } else {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(verbatim: action.label).foregroundStyle(adding ? AnyShapeStyle(.tint) : AnyShapeStyle(.primary))
                            if !item.props.text.isEmpty {
                                Text(verbatim: item.props.text).font(.callout).foregroundStyle(.secondary)
                            }
                        }
                        Spacer(minLength: 8)
                    }
                    if !adding {
                        Image(systemName: "chevron.right").font(.caption.bold())
                            .foregroundStyle(.tertiary).accessibilityHidden(true)
                    }
                }.padding(.vertical, 3).contentShape(Rectangle())
            }.buttonStyle(.plain)
        } else {
            VStack(alignment: .leading, spacing: 4) {
                if route == "/design/review" {
                    Label(item.name ?? "", systemImage: "doc.on.doc").font(.headline)
                } else if let name = item.name {
                    Text(verbatim: name).font(.headline)
                }
                if !item.props.text.isEmpty {
                    Text(verbatim: item.props.text)
                        .font(item.props.text.contains("\n") ? .system(.callout, design: .monospaced) : .body)
                        .foregroundStyle(.secondary).textSelection(.enabled)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }
}
#endif
#endif
