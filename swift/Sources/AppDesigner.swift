#if PERSONAL
import Foundation
import Halyard
import HalyardComponents
import HalyardUI
import SwiftUI

struct AppDesigner: View {
    let library: AppLibrary
    let original: LibraryApp?
    @Binding var busy: Bool
    var cancel: () -> Void = {}
    let finish: (LibraryApp) -> Void
    @State private var session = DesignSession(capabilities: Renderers.components().caps.joined(separator: ","))
    @State private var revision = 0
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
                    pane("/design").disabled(chat.pending).navigationSplitViewColumnWidth(min: 200, ideal: 246, max: 320)
                } detail: {
                    HStack(spacing: 0) {
                        if path == "/design" {
                            ContentUnavailableView("Design your app", systemImage: "square.stack.3d.up",
                                description: Text("Choose an entity, add a new one or describe your app with Apple Intelligence."))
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
            } else { ProgressView() }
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

    private func pane(_ route: String) -> some View {
        let current = session
        return PagePane(path: route, revision: revision, renderers: renderers(route), showsTitle: !route.hasPrefix("/design/preview/"),
                        load: { try await current.page($0) },
                        submit: { try await current.submit($0) },
                        navigate: { to, _ in navigate(to) })
            .id(route + String(revision))
    }

    // Only the private designer provider can request these local renderers.
    private func renderers(_ route: String) -> Renderers {
        var r = Renderers.components()
        switch route {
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
