#if PERSONAL
import HalyardUI
import SwiftUI

struct PersonalView: View {
    @Environment(\.scenePhase) private var phase
    private let workspace = PersonalWorkspace.shared
    @State private var draft: PersonalNote?
    @State private var query = ""
    @State private var archived = false
    @State private var confirmSync = false


    private var visible: [PersonalNote] {
        workspace.notes.filter { note in
            (note.fields["archive"] == (archived ? "yes" : "no") || note.state.conflicts != nil)
                && (query.isEmpty || ["title", "text"].contains { note.fields[$0]?.localizedCaseInsensitiveContains(query) == true })
        }.sorted { ($0.fields["title"] ?? "").localizedStandardCompare($1.fields["title"] ?? "") == .orderedAscending }
    }

    var body: some View {
        NavigationStack {
            List {
                Section {
                    if !workspace.ready {
                        if workspace.opening {
                            DelayedProgress { ProgressView("Opening workspace…") }
                        } else {
                            Button("Open workspace") { Task { await workspace.open() } }
                        }
                    }
                    ForEach(visible) { note in
                        Button { draft = note } label: {
                            HStack {
                                VStack(alignment: .leading, spacing: 4) {
                                    Text(note.fields["title"] ?? "").font(.headline)
                                    if let body = note.fields["text"], !body.isEmpty {
                                        Text(body).foregroundStyle(.secondary).lineLimit(2)
                                    }
                                }
                                Spacer()
                                if note.state.conflicts != nil {
                                    Label("Review", systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
                                } else if note.pending && workspace.connected {
                                    Image(systemName: "icloud.and.arrow.up").accessibilityLabel("Waiting to upload")
                                }
                            }
                            .padding(.vertical, 5)
                            .contentShape(Rectangle())
                        }.buttonStyle(.plain)
                    }
                } footer: {
                    if let issue = workspace.issue { Text(issue).foregroundStyle(.orange).textSelection(.enabled) }
                }
            }
            .overlay {
                if workspace.ready && visible.isEmpty && workspace.issue == nil {
                    if query.isEmpty {
                        ContentUnavailableView(archived ? "No archived notes" : "No notes", systemImage: "note.text",
                            description: Text(archived ? "Notes you archive appear here." : "Create a note to get started."))
                    } else {
                        ContentUnavailableView.search(text: query)
                    }
                }
            }
            .searchable(text: $query, prompt: "Search notes")
            .navigationTitle(archived ? "Archive" : "Notes")
            .toolbar {
                ToolbarItem {
                    Menu {
                        Toggle("Show archive", isOn: $archived)
                        #if SAIL_CLOUD
                        if workspace.connected {
                            Button("Sync now") { Task { await workspace.refresh() } }
                        } else {
                            Button("Connect iCloud…") { confirmSync = true }
                        }
                        #endif
                    } label: {
                        Label(workspace.connected ? "iCloud" : "On this device",
                              systemImage: workspace.connected ? "icloud" : "internaldrive")
                    }
                }
                ToolbarItem(placement: .primaryAction) {
                    Button("New note", systemImage: "square.and.pencil") {
                        draft = PersonalNote()
                    }
                    #if os(macOS)
                    .labelStyle(.titleAndIcon)
                    .buttonStyle(.borderedProminent)
                    #endif
                    .disabled(!workspace.ready).keyboardShortcut("n")
                }
            }
            .sheet(item: $draft) { note in NoteEditor(note: note) }
            .task { await workspace.open() }
            #if SAIL_CLOUD
            .confirmationDialog("Sync all personal notes with your private iCloud account?", isPresented: $confirmSync) {
                Button("Connect iCloud") { Task { await workspace.connect() } }
            }
            .onChange(of: phase) { _, value in
                if value == .active { Task { await workspace.resume() } }
            }
            #if targetEnvironment(simulator)
            // Simulator push delivery can be unavailable. Only poll while notes are visible.
            .task(id: phase) {
                guard phase == .active else { return }
                while !Task.isCancelled {
                    do { try await Task.sleep(for: .seconds(20)) } catch { return }
                    if workspace.connected { await workspace.refresh() }
                }
            }
            #endif
            #endif
        }
    }
}

private struct NoteEditor: View {
    let note: PersonalNote
    @Environment(\.dismiss) private var dismiss
    @State private var title: String
    @State private var text: String
    @State private var archived: Bool
    @State private var useRemote = Set<String>()
    @State private var failure: String?
    @State private var saving = false

    init(note: PersonalNote) {
        self.note = note
        _title = State(initialValue: note.fields["title"] ?? "")
        _text = State(initialValue: note.fields["text"] ?? "")
        _archived = State(initialValue: note.fields["archive"] == "yes")
    }

    var body: some View {
        NavigationStack {
            Group {
                if let conflicts = note.state.conflicts {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 24) {
                            VStack(alignment: .leading, spacing: 8) {
                                Text(conflicts.contains("title") ? "Choose a version" : title)
                                    .font(.title2.bold())
                                Text(conflicts.count == 1
                                     ? "This note changed on two devices. Choose which version to keep."
                                     : "This note changed on two devices. Choose a version for each field.")
                                    .foregroundStyle(.secondary)
                            }
                            ForEach(conflicts, id: \.self) { key in
                                VStack(alignment: .leading, spacing: 12) {
                                    Text(key == "text" ? "Note text" : key.capitalized)
                                        .font(.headline)
                                    choice(key, remote: false)
                                    choice(key, remote: true)
                                }
                            }
                            if let failure { Text(failure).foregroundStyle(.orange) }
                            Label("Your selection will sync across your devices when you save.",
                                  systemImage: "arrow.triangle.2.circlepath")
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                        }
                        .frame(maxWidth: 600, alignment: .leading)
                        .padding(22)
                        .frame(maxWidth: .infinity)
                    }
                    #if os(iOS)
                    .navigationBarTitleDisplayMode(.inline)
                    #endif
                } else {
                    #if os(macOS)
                    VStack(alignment: .leading, spacing: 14) {
                        TextField("Note title", text: $title)
                            .textFieldStyle(.plain).font(.title2.bold())
                        Divider()
                        TextEditor(text: $text)
                            .font(.body).scrollContentBackground(.hidden)
                            .accessibilityLabel("Note text")
                            .frame(minHeight: 180)
                        Divider()
                        Toggle("Archived", isOn: $archived).toggleStyle(.checkbox)
                        recovery
                    }
                    .padding(22)
                    #else
                    Form {
                        TextField("Title", text: $title)
                        TextEditor(text: $text).frame(minHeight: 180)
                        Toggle("Archived", isOn: $archived)
                        recovery
                    }
                    .formStyle(.grouped)
                    #endif
                }
            }
            .disabled(saving)
            .navigationTitle(note.state.conflicts == nil ? (note.fields["title"]?.isEmpty == false ? "Edit Note" : "New Note") : "Resolve Changes")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button { dismiss() } label: {
                        #if os(iOS)
                        Label("Cancel", systemImage: "xmark").labelStyle(.iconOnly)
                        #else
                        Text("Cancel")
                        #endif
                    }.disabled(saving)
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button { save(copy: false) } label: {
                        #if os(iOS)
                        Label("Save", systemImage: "checkmark").labelStyle(.iconOnly)
                        #else
                        Text("Save")
                        #endif
                    }
                    .disabled(saving || title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
        .interactiveDismissDisabled()
        #if os(macOS)
        .frame(minWidth: 480, idealWidth: 560, minHeight: 400, idealHeight: note.state.conflicts == nil ? 440 : 540)
        #endif
    }

    @ViewBuilder private var recovery: some View {
        if let failure {
            Label(failure, systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
            Button("Save as new note") { save(copy: true) }
        }
    }

    private var deviceIcon: String {
        #if os(macOS)
        "desktopcomputer"
        #else
        UIDevice.current.userInterfaceIdiom == .pad ? "ipad" : "iphone"
        #endif
    }

    private func choice(_ key: String, remote: Bool) -> some View {
        let selected = useRemote.contains(key) == remote
        let local = note.fields[key] ?? ""
        let cloud = note.state.base?[key] ?? ""
        let value = remote ? cloud : local
        let shape = RoundedRectangle(cornerRadius: 16, style: .continuous)
        return Button {
            if remote { useRemote.insert(key) } else { useRemote.remove(key) }
        } label: {
            VStack(alignment: .leading, spacing: 12) {
                HStack {
                    Label(remote ? "iCloud" : "This device", systemImage: remote ? "icloud" : deviceIcon)
                        .labelStyle(.titleAndIcon)
                        .font(.subheadline.weight(.semibold))
                    Spacer()
                    Image(systemName: selected ? "checkmark.circle.fill" : "circle")
                        .font(.title3)
                        .accessibilityHidden(true)
                }
                .foregroundStyle(selected ? Color.accentColor : Color.secondary)
                if key == "archive" {
                    Text(value == "yes" ? "Archived" : "In Notes")
                } else if value.isEmpty {
                    Text("Empty").italic().foregroundStyle(.secondary)
                } else {
                    Text(Self.comparison(value, other: remote ? local : cloud))
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .foregroundStyle(.primary)
            .multilineTextAlignment(.leading)
            .padding(16)
            .background(selected ? Color.accentColor.opacity(0.07) : Color.primary.opacity(0.035), in: shape)
            .overlay(shape.strokeBorder(selected ? Color.accentColor : Color.secondary.opacity(0.3),
                                        lineWidth: selected ? 2 : 1))
            .contentShape(shape)
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }

    // Emphasize the differing words without splitting a time, name or emoji.
    private static func comparison(_ value: String, other: String) -> AttributedString {
        let words = value.split(whereSeparator: { $0.isWhitespace })
        let alternate = other.split(whereSeparator: { $0.isWhitespace })
        let prefix = zip(words, alternate).prefix(while: { $0 == $1 }).count
        let suffix = zip(words.dropFirst(prefix).reversed(), alternate.dropFirst(prefix).reversed())
            .prefix(while: { $0 == $1 }).count
        let changed = words.dropFirst(prefix).dropLast(suffix)
        guard let first = changed.first, let last = changed.last, changed.count < words.count else {
            return AttributedString(value)
        }
        var emphasis = AttributedString(value[first.startIndex..<last.endIndex])
        emphasis.inlinePresentationIntent = .stronglyEmphasized
        return AttributedString(value[..<first.startIndex]) + emphasis + AttributedString(value[last.endIndex...])
    }

    private func save(copy: Bool) {
        saving = true
        let command = note.state.conflicts == nil
            ? PersonalCommand(op: "save", id: copy ? PersonalNote().id : note.id,
                fields: ["title": title, "text": text, "archive": archived ? "yes" : "no"],
                expected: copy || note.fields["title"] == "" ? nil : note.fields)
            : PersonalCommand(op: "resolve", id: note.id, token: note.state.token, remote: Array(useRemote))
        Task {
            defer { saving = false }
            do { try await PersonalWorkspace.shared.perform(command); dismiss() }
            catch { failure = error.localizedDescription }
        }
    }
}
#endif
