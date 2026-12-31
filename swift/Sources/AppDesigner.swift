#if PERSONAL
import Foundation
import Halyard
import HalyardComponents
import HalyardUI
import SwiftUI

struct AppDesigner: View {
    let library: AppLibrary
    let original: LibraryApp?
    @Environment(\.colorScheme) private var windowScheme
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
                    pane("/design")
                        .disabled(chat.pending)
                        .foregroundStyle(windowScheme == .dark ? Color.white.opacity(0.9) : Color.black.opacity(0.86))
                        .background(Color(nsColor: .windowBackgroundColor))
                        .navigationSplitViewColumnWidth(min: 200, ideal: 260, max: 340)
                } detail: {
                    HStack(spacing: 0) {
                        if path == "/design" {
                            overview
                        } else {
                            VStack(alignment: .leading, spacing: 0) {
                                if !trail.isEmpty && !isAssistant(path) {
                                    Button("Back", systemImage: "chevron.left") { back() }
                                        .buttonStyle(.borderless).padding(.leading).padding(.top)
                                }
                                pane(path)
                            }.frame(minWidth: 345)
                        }
                        if let selected, path.hasPrefix("/design/entity/") || path.hasPrefix("/design/field/") || path.hasPrefix("/design/link/") {
                            Divider()
                            VStack(alignment: .leading, spacing: 0) {
                                Label("Preview", systemImage: "eye").font(.headline).padding(18)
                                Divider()
                                pane("/design/preview/" + selected)
                            }.frame(minWidth: 260, idealWidth: 312, maxWidth: 380).background(.regularMaterial)
                        }
                    }
                }
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Close") { if draft.plan.changes.isEmpty { cancel() } else { discarding = true } }
                    }
                }
                .confirmationDialog("Discard this design?", isPresented: $discarding) {
                    Button("Discard changes", role: .destructive, action: cancel)
                    Button("Keep editing", role: .cancel) {}
                }
                #else
                VStack(spacing: 0) {
                    if path != "/design" {
                        HStack {
                            Button("Back", systemImage: "chevron.left") { back() }
                                .disabled(chat.pending)
                            Spacer()
                        }.padding(.horizontal)
                    }
                    pane(path)
                }
                #endif
            } else if let openingError {
                ContentUnavailableView {
                    Label("Couldn’t open designer", systemImage: "exclamationmark.triangle")
                } description: {
                    Text(openingError)
                } actions: {
                    #if os(macOS)
                    Button("Close", action: cancel)
                    #endif
                }
            } else { DelayedProgress { ProgressView() } }
        }
        .tint(accent?.color ?? .accentColor)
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
        case "/design/appearance": "paintpalette"
        case "/design/config": "slider.horizontal.3"
        case "/design/review": "checklist"
        default:
            if route.hasPrefix("/design/entity/") { "square.stack" }
            else { "square.grid.2x2" }
        }
    }

    private var overview: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                AppTile(symbol: symbol ?? original?.icon.symbol ?? "square.stack.3d.up.fill",
                        tint: accent?.color ?? .accentColor, side: 56)
                Text(name).font(.largeTitle.bold())
                Text(draft.schema.isEmpty ? "Start with a kind of record, like a book or a trip. Add fields for the details you want to keep." :
                        "Choose a record type in the sidebar to change its fields and connections. Your original app stays intact.")
                    .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true).padding(.bottom, 14)
                shortcut("/design/new", "Add entity", "Define a new kind of record", .blue)
                if draft.schema.isEmpty {
                    shortcut("/design/examples", "Start with an example", "Explore Library, Trips or Garden", .orange)
                } else {
                    shortcut("/design/view", "Add a view", "Show your records in a list, board, calendar or timeline", .orange)
                }
                shortcut("/design/assistant", "Apple Intelligence", "Describe the changes you want to make", .purple)
            }
            .frame(maxWidth: 480, alignment: .leading)
            .padding(40).frame(maxWidth: .infinity)
        }
        .navigationTitle("App designer")
    }

    private func shortcut(_ route: String, _ title: String, _ detail: String, _ color: Color) -> some View {
        ActionRow(title: title, detail: detail, symbol: navigationIcon(route), color: color) { navigate(route) }
            .disabled(chat.pending)
    }
    #endif

    private func showsPaneTitle(_ route: String) -> Bool {
        #if os(macOS)
        route == "/design"
        #else
        !route.hasPrefix("/design/preview/")
        #endif
    }

    private func pane(_ route: String) -> some View {
        let current = session
        return PagePane(path: route, revision: route == "/design" ? sidebarRevision : revision,
                        renderers: renderers(route), showsTitle: showsPaneTitle(route),
                        load: { try await current.page($0) },
                        submit: { try await current.submit($0) },
                        navigate: { to, _ in navigate(to) })
            #if os(macOS)
            .environment(\.defaultMinListRowHeight, 36)
            .textFieldStyle(.roundedBorder)
            #endif
    }

    // Only the private designer provider can request these local renderers.
    private func renderers(_ route: String) -> Renderers {
        var r = Renderers.components()
        switch route {
        #if os(macOS)
        case "/design":
            r.block(Baseline.EntryV1.self, ownControls: true) { item in
                if let action = item.actions.first, let to = action.to {
                    Button { item.perform(action) } label: {
                        HStack(spacing: 10) {
                            Image(systemName: self.navigationIcon(to, label: action.label))
                                .foregroundStyle(.tint).frame(width: 19)
                            Text(verbatim: action.label).lineLimit(2)
                            Spacer(minLength: 0)
                            if to.hasPrefix("/design/entity/") {
                                Text(verbatim: item.props.text).font(.caption).foregroundStyle(.secondary)
                            }
                        }
                        .padding(.horizontal, 8).padding(.vertical, 7)
                        .background(self.path == to ? Color.accentColor.opacity(0.14) : .clear, in: .rect(cornerRadius: 7))
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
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
                }.frame(minHeight: 450)
            }
        case "/design/appearance":
            r.block(Baseline.EntryV1.self, ownControls: true) { _ in
                AppearancePicker(icon: original?.icon ?? .document, symbol: $symbol, accent: $accent)
                    .frame(minHeight: 440)
            }
        case "/design/examples":
            r.block(Baseline.EntryV1.self, ownControls: true) { _ in
                VStack(alignment: .leading, spacing: 18) {
                    ForEach(DesignExample.allCases, id: \.self) { example in
                        Button {
                            symbol = example.symbol
                            accent = example.accent
                            append(example.changes)
                        } label: { Label(example.rawValue, systemImage: example.symbol) }
                    }
                }
            }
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

    private func navigate(_ to: String) {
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
                if to.hasPrefix("/design/config/assistant/") {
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
            if to == "/design" || to == "/design/config" || to == "/design/review" {
                trail.removeAll()
            } else if let index = trail.lastIndex(of: to) {
                trail.removeSubrange(index...)
            } else if path != to && path != "/design" && !isAssistant(path) {
                trail.append(path)
            }
            path = to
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
        path == "/design/assistant" || path.hasPrefix("/design/config/assistant/")
    }

    private func back() {
        path = trail.popLast() ?? "/design"
    }

    private func run(_ work: @escaping @MainActor () async throws -> Void) {
        busy = true
        Task {
            defer { busy = false }
            do { try await work() } catch { problem = error.localizedDescription }
        }
    }
}
#endif
