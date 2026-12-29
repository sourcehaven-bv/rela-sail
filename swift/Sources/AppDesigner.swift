#if PERSONAL
import SwiftUI

struct AppDesigner: View {
    let library: AppLibrary
    let original: LibraryApp?
    @Binding var busy: Bool
    var cancel: () -> Void = {}
    let finish: (LibraryApp) -> Void
    @State private var name = ""
    @State private var plan = DesignPlan()
    @State private var schema: DesignSchema = [:]
    @State private var editing: SchemaChange?
    @State private var problem: String?
    @State private var chat = DesignConversation()
    @State private var ready = false
    @State private var confirming = false

    @State private var symbol: String?
    @State private var accent: AppAccent?
    @State private var undo: [DesignPlan] = []
    @State private var redo: [DesignPlan] = []
    @State private var selected: String?

    var body: some View {
        Group {
            #if os(macOS)
            DesignWorkspace(original: original, name: $name, symbol: $symbol, accent: $accent,
                            selected: $selected, editing: $editing, chat: chat, plan: plan,
                            committed: schema, busy: busy, ready: ready, canUndo: !undo.isEmpty, canRedo: !redo.isEmpty,
                            cancel: cancel, back: { travel(forward: false) }, forward: { travel(forward: true) },
                            apply: { draft in run { try await update(draft) } },
                            accept: accept, install: { run { try await install() } })
            #else
            mobile
            #endif
        }
        .onDisappear { chat.discard() }
        .task {
            guard !ready else { return }
            symbol = original?.customSymbol
            accent = original?.accent
            name = library.uniqueName(original?.name ?? "My app")
            plan.source = original?.file.path(percentEncoded: false)
            do {
                schema = try await plan.validate()
                selected = schema.keys.sorted().first
                ready = true
            } catch { problem = error.localizedDescription }
        }
        .sheet(isPresented: .presenting($editing)) {
            if let editing, editing.kind == "addRelation" {
                RelationshipEditor(source: editing.entity, schema: schema) { change in
                    var next = plan
                    next.changes.append(change)
                    try await update(next)
                    self.editing = nil
                }
            } else if let editing {
                #if os(macOS)
                let index = plan.draftFieldIndex(for: editing)
                let info = schema[editing.entity]?.properties?[editing.field]
                ChangeEditor(change: index.map { plan.changes[$0] } ?? editing,
                             existing: info) { change in
                    var next = plan
                    next.apply(change, replacing: index)
                    try await update(next)
                    self.editing = nil
                }
                #else
                ChangeEditor(change: editing) { change in
                    var next = plan
                    next.changes.append(change)
                    try await update(next)
                    self.editing = nil
                }
                #endif
            }
        }
        .alert("Designer", isPresented: .presenting($problem)) { Button("OK") {} } message: { Text(problem ?? "") }
    }

    private func accept() {
        guard let candidate = chat.accept(current: plan) else { return }
        commit(candidate.plan, revised: candidate.schema)
        #if os(iOS)
        chat.visible = false
        #endif
    }

    #if !os(macOS)
    private var mobile: some View {
        Form {
            Section {
                TextField("App name", text: $name)
            } footer: {
                if let original {
                    Text("Save as a new copy and keep the original \(original.name) unchanged.")
                }
            }
            #if canImport(FoundationModels)
            if #available(macOS 26, iOS 26, *) {
                Section("Apple Intelligence") {
                    Button(schema.isEmpty ? "Describe your app" : "Refine your app", systemImage: "sparkles") {
                        chat.visible = true
                    }
                }
            }
            #endif
            if !undo.isEmpty || !redo.isEmpty {
                Section {
                    Button("Undo", systemImage: "arrow.uturn.backward") { travel(forward: false) }.disabled(undo.isEmpty)
                    Button("Redo", systemImage: "arrow.uturn.forward") { travel(forward: true) }.disabled(redo.isEmpty)
                }
            }
            Section("Entity types") {
                Button("Add entity", systemImage: "plus.square") {
                    editing = SchemaChange(kind: "addEntity", entity: "")
                }
            }
            ForEach(schema.keys.sorted(), id: \.self) { key in
                if let entity = schema[key] { fields(key, entity) }
            }
            if !plan.changes.isEmpty {
                Section("Changes") {
                    ForEach(plan.changes.indices, id: \.self) { i in
                        let change = plan.changes[i]
                        DesignChangeLabel(edit: change)
                    }
                }
            }
        }
        .formStyle(.grouped)
        .disabled(busy || !ready)
        .sheet(isPresented: $chat.visible) {
            NavigationStack {
                DesignPanel(chat: chat, draft: DesignDraft(plan: plan, schema: schema), selected: selected, accept: accept)
                    .navigationTitle("Apple Intelligence")
                    .navigationBarTitleDisplayMode(.inline)
                    .toolbar {
                        ToolbarItem(placement: .cancellationAction) {
                            Button("Close") { chat.visible = false }.disabled(chat.pending)
                        }
                    }
            }.interactiveDismissDisabled(chat.pending)
        }
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(original == nil ? "Create" : "Save copy") { confirming = true }
                    .disabled(busy || plan.changes.isEmpty || name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .overlay { if busy { ProgressView().padding().background(.regularMaterial, in: .rect(cornerRadius: 16)) } }
        .alert("Review changes", isPresented: $confirming) {
            Button("Install app") { run { try await install() } }
            Button("Cancel", role: .cancel) {}
        } message: { Text(plan.changes.map(\.summary).joined(separator: "\n")) }
    }

    private func fields(_ key: String, _ entity: DesignEntity) -> some View {
        let properties = entity.properties ?? [:]
        return Section {
            ForEach(properties.keys.sorted(), id: \.self) { field in
                let info = properties[field]
                Button {
                    editing = SchemaChange(kind: "labelField", entity: key, field: field, label: info?.label ?? field)
                } label: {
                    LabeledContent(info?.label ?? field, value: info?.type ?? field)
                }.buttonStyle(.plain)
            }
            Button("Add field", systemImage: "plus") {
                editing = SchemaChange(kind: "addField", entity: key)
            }
            ForEach(entity.relationships) { link in
                RelationshipRow(link: link, schema: schema)
            }
            Button("Add relationship", systemImage: "link") {
                editing = SchemaChange(kind: "addRelation", entity: key)
            }
        } header: {
            HStack {
                Text(entity.label ?? key)
                Spacer()
                if schema.count > 1 {
                    Button(role: .destructive) {
                        editing = SchemaChange(kind: "removeEntity", entity: key)
                    } label: { Label("Remove entity", systemImage: "trash").labelStyle(.iconOnly) }
                }
            }
        }
    }

    #endif

    private func travel(forward: Bool) {
        guard let next = forward ? redo.last : undo.last else { return }
        run {
            let previous = plan
            try await update(next, remember: false)
            if forward { redo.removeLast(); undo.append(previous) }
            else { undo.removeLast(); redo.append(previous) }
        }
    }

    private func update(_ next: DesignPlan, remember: Bool = true) async throws {
        let revised = try await next.validate()
        commit(next, revised: revised, remember: remember)
    }

    private func commit(_ next: DesignPlan, revised: DesignSchema, remember: Bool = true) {
        if remember {
            undo.append(plan)
            redo.removeAll()
        }
        if let added = next.changes.last(where: { $0.kind == "addEntity" && schema[$0.entity] == nil && revised[$0.entity] != nil }) {
            selected = added.entity
        } else if revised[selected ?? ""] == nil {
            selected = revised.keys.sorted().first
        }
        schema = revised
        plan = next
    }

    private func run(_ work: @escaping @MainActor () async throws -> Void) {
        busy = true
        Task {
            defer { busy = false }
            do { try await work() } catch { problem = error.localizedDescription }
        }
    }

    private func install() async throws {
        let temp = URL.temporaryDirectory.appending(path: UUID().uuidString + ".rela")
        defer { try? FileManager.default.removeItem(at: temp) }
        let finalName = library.uniqueName(name.trimmingCharacters(in: .whitespacesAndNewlines))
        try await plan.validate(to: temp, name: finalName)
        let copy = LibraryApp(name: finalName,
                              icon: original?.icon ?? .document, source: .document,
                              customSymbol: symbol, accent: accent)
        try await library.install(copy, from: temp)
        finish(copy)
    }
}

private struct ChangeEditor: View {
    @State var change: SchemaChange
    #if os(macOS)
    let existing: DesignEntity.Field?
    @FocusState private var focused: Bool
    @State private var removing = false

    private var heading: String {
        switch change.kind {
        case "removeEntity": "Remove entity?"
        case "addEntity": "New entity"
        default: existing == nil ? "New field" : "Edit field"
        }
    }

    private var macEditor: some View {
        VStack(alignment: .leading, spacing: 20) {
            HStack(spacing: 14) {
                Image(systemName: change.kind.hasSuffix("Entity") ? "square.stack.3d.up" : "slider.horizontal.3")
                    .font(.title2).foregroundStyle(.tint).frame(width: 44, height: 44)
                    .background(.tint.opacity(0.1), in: .rect(cornerRadius: 12))
                VStack(alignment: .leading, spacing: 4) {
                    Text(heading).font(.title.bold())
                    Text(change.kind == "addEntity" ? "Includes a title, notes, a list and a form." : change.entity.capitalized)
                        .foregroundStyle(.secondary)
                }
            }
            if change.kind == "removeEntity" {
                Text("Its lists and forms will be removed. Existing records may become inaccessible in the copy.")
            } else {
                Grid(alignment: .leading, horizontalSpacing: 24, verticalSpacing: 16) {
                    GridRow {
                        Text("Label")
                        TextField(change.kind == "addEntity" ? "e.g. Book" : "e.g. Due date", text: $change.label)
                            .focused($focused)
                    }
                    GridRow {
                        Text("Key")
                        if existing != nil {
                            Text(change.field).font(.system(.body, design: .monospaced)).foregroundStyle(.secondary)
                        } else {
                            TextField("Generated from label", text: generatedKey)
                                .font(.system(.body, design: .monospaced)).autocorrectionDisabled()
                        }
                    }
                    if change.kind == "addField" {
                        GridRow {
                            Text("Type")
                            Picker("Type", selection: $change.type) {
                                Text("Text").tag("string")
                                Text("Whole number").tag("integer")
                                Text("Date").tag("date")
                                Text("Yes or no").tag("boolean")
                                Text("Choice").tag("enum")
                            }.labelsHidden()
                        }
                        if change.type == "enum" {
                            GridRow {
                                Text("Choices")
                                TextField("unread, reading, read", text: $change.options, axis: .vertical)
                                    .lineLimit(1...4).autocorrectionDisabled()
                            }
                            GridRow {
                                Color.clear.frame(width: 1, height: 1)
                                Text("Separate two or more lowercase keys with commas.")
                                    .font(.callout).foregroundStyle(.secondary)
                            }
                        }
                    } else if let existing {
                        GridRow {
                            Text("Type")
                            Label(existing.style.name, systemImage: existing.style.symbol)
                                .foregroundStyle(.secondary)
                        }
                    }
                }.textFieldStyle(.roundedBorder).controlSize(.large)
            }
            if let error {
                Label(error, systemImage: "exclamationmark.triangle").foregroundStyle(.red)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Divider()
            HStack {
                if let existing, change.field != "title", existing.required != true {
                    Button("Remove field…", role: .destructive) { removing = true }
                        .confirmationDialog("Remove this field from the design?", isPresented: $removing) {
                            Button("Remove field", role: .destructive) {
                                var removal = change
                                removal.kind = "removeField"
                                submit(removal)
                            }
                        } message: { Text("Existing values may become inaccessible in the copy.") }
                }
                Spacer()
                Button("Cancel") { dismiss() }.keyboardShortcut(.cancelAction)
                if change.kind == "removeEntity" {
                    Button("Remove", role: .destructive) { submit(change) }
                } else {
                    Button(existing == nil ? "Add" : "Done") { submit(change) }
                        .keyboardShortcut(.defaultAction)
                        .disabled(change.label.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }.controlSize(.large)
        }.padding(28).frame(width: 500)
            .onAppear {
                focused = true
                if let existing { change.label = existing.label ?? change.field }
            }
    }
    #endif

    let save: (SchemaChange) async throws -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var error: String?
    @State private var busy = false

    var body: some View {
        #if os(macOS)
        macEditor.disabled(busy).interactiveDismissDisabled(busy)
        #else
        NavigationStack {
            Form {
                if change.kind == "removeEntity" {
                    Text("Remove \(change.entity) and its lists and forms from the copy? Its records may become inaccessible.")
                } else {
                    TextField("Label", text: $change.label)
                    if change.kind == "addEntity" {
                        keyField("Entity key", text: generatedKey)
                    } else if change.kind == "addField" {
                        keyField("Field key", text: generatedKey)
                        Picker("Type", selection: $change.type) {
                            Text("Text").tag("string")
                            Text("Whole number").tag("integer")
                            Text("Date").tag("date")
                            Text("Yes or no").tag("boolean")
                            Text("Choice").tag("enum")
                        }
                        if change.type == "enum" { keyField("Choices, e.g. open,closed", text: $change.options) }
                    } else {
                        LabeledContent("Key", value: change.field)
                        if change.field != "title" {
                            Button("Remove field from copy", role: .destructive) {
                                var removal = change
                                removal.kind = "removeField"
                                submit(removal)
                            }
                        }
                    }
                    if change.kind.hasPrefix("add") {
                        Text("Use lowercase keys such as book or due_date.").font(.caption).foregroundStyle(.secondary)
                    }
                }
                if let error { Text(error).foregroundStyle(.red) }
            }
            .formStyle(.grouped)
            .navigationTitle(change.kind == "addEntity" ? "New entity" : change.entity.capitalized)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(change.kind == "removeEntity" ? "Remove" : "Done") { submit(change) }
                }
            }
        }
        .disabled(busy)
        .interactiveDismissDisabled(busy)
        #endif
    }

    @State private var customKey: String?

    private var generatedKey: Binding<String> {
        Binding(get: { customKey ?? key(change.label) }, set: { customKey = $0 })
    }

    private func key(_ label: String) -> String {
        label.folding(options: .diacriticInsensitive, locale: .current).lowercased()
            .split { !$0.isASCII || (!$0.isLetter && !$0.isNumber) }.joined(separator: "_")
    }

    private func keyField(_ name: String, text: Binding<String>) -> some View {
        LabeledContent(name) {
            TextField(name, text: text)
                .labelsHidden()
                .multilineTextAlignment(.trailing)
                .autocorrectionDisabled()
                #if os(iOS)
                .textInputAutocapitalization(.never)
                #endif
        }
    }

    private func submit(_ value: SchemaChange) {
        var draft = value
        if draft.kind == "addEntity" { draft.entity = generatedKey.wrappedValue }
        if draft.kind == "addField" && draft.field.isEmpty { draft.field = generatedKey.wrappedValue }
        busy = true
        Task {
            defer { busy = false }
            do { try await save(draft) } catch { self.error = error.localizedDescription }
        }
    }
}
#endif
