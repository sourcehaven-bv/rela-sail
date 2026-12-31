#if PERSONAL && os(macOS)
import SwiftUI
import HalyardUI

struct LibraryCommandContext {
    let actions: [HostCommand]
    let requiresPage: Bool
}

private struct LibraryCommandsKey: FocusedValueKey { typealias Value = LibraryCommandContext }
extension FocusedValues {
    var libraryCommands: LibraryCommandContext? {
        get { self[LibraryCommandsKey.self] }
        set { self[LibraryCommandsKey.self] = newValue }
    }
}

/// Read both sets from the foreground scene. Only the host assigns shortcuts.
struct SailCommands: Commands {
    @FocusedValue(\.collectionLayout) private var layout
    @FocusedValue(\.libraryCommands) private var scene
    @FocusedValue(\.halyardCommands) private var page

    private var library: [HostCommand]? {
        guard let scene, !scene.requiresPage || page != nil else { return nil }
        return scene.actions
    }

    private var actions: [ApplicationCommand] {
        guard library?.isEmpty == false else { return [] }
        return (page?.actions ?? []).filter { $0.source != .host }
    }

    private var creates: [ApplicationCommand] { actions.filter { $0.role == "create" } }
    private var records: [ApplicationCommand] { actions.filter { $0.role != "create" && $0.source != .application } }

    @ViewBuilder private func local(_ id: String, _ key: KeyboardShortcut? = nil) -> some View {
        if let item = library?.first(where: { $0.id == id }) {
            Button(item.title, action: item.run).keyboardShortcut(key)
        }
    }

    var body: some Commands {
        CommandGroup(replacing: .newItem) {
            ForEach(creates) { item in
                Button(item.title, action: item.run)
                    .keyboardShortcut(item.id == creates.first?.id ? KeyboardShortcut("n") : nil)
            }
            if !creates.isEmpty { Divider() }
            Button("New App…") { library?.first { $0.id == "design" }?.run() }
                .keyboardShortcut("n", modifiers: [.command, .shift])
                .disabled(library?.isEmpty != false)
            local("templates")
            local("install", KeyboardShortcut("o"))
            local("connect")
        }
        CommandGroup(after: .toolbar) {
            if let layout { CollectionPicker(layout).pickerStyle(.inline) }
            Button("Jump to…") { page?.find(false) }.keyboardShortcut("k").disabled(page == nil || library?.isEmpty != false)
            Button("Show Commands…") { page?.find(true) }
                .keyboardShortcut("p", modifiers: [.command, .shift]).disabled(page == nil || library?.isEmpty != false)
        }
        CommandMenu("Go") {
            local("library", KeyboardShortcut("l", modifiers: [.command, .shift]))
            Button("Home") { page?.home() }.disabled(page == nil || library?.isEmpty != false)
            Divider()
            ForEach(library?.isEmpty == false ? page?.destinations ?? [] : []) { item in
                Button(action: item.run) {
                    if item.selected { Label(item.title, systemImage: "checkmark") }
                    else { Text(verbatim: item.title) }
                }
            }
        }
        CommandMenu("Record") {
            if records.isEmpty { Button("No Actions Available") {}.disabled(true) }
            ForEach(records) { item in
                Button(item.title, action: item.run)
                    .keyboardShortcut(item.role == "edit" && item.id == records.first(where: { $0.role == "edit" })?.id
                        ? KeyboardShortcut("e", modifiers: [.command, .option]) : nil)
            }
        }
        CommandMenu("App") {
            ForEach(actions.filter { $0.source == .application && $0.role != "create" }) { item in
                Button(item.title, action: item.run)
            }
            Divider()
            local("settings", KeyboardShortcut(",", modifiers: [.command, .option]))
            local("structure", KeyboardShortcut("e", modifiers: [.command, .shift]))
            local("view")
            local("configuration")
            local("assistant")
            Divider()
            local("duplicate")
            local("export")
            local("window")
            if library?.contains(where: { $0.id == "settings" }) != true {
                Button("No App Selected") {}.disabled(true)
            }
        }
    }
}
#endif
