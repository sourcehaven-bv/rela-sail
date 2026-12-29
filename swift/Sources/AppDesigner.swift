#if PERSONAL
import SwiftUI

struct AppDesigner: View {
    let library: AppLibrary
    let original: LibraryApp?
    @Binding var busy: Bool
    let finish: (LibraryApp) -> Void
    @State private var name = ""
    @State private var plan = DesignPlan()
    @State private var schema: DesignSchema = [:]
    @State private var editing: SchemaChange?
    @State private var problem: String?
    @State private var request = ""
    @State private var ready = false
    @State private var confirming = false

    var body: some View {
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
                Section {
                    TextField("Describe what you want to build or change", text: $request, axis: .vertical)
                        .lineLimit(2...6)
                    Button("Suggest changes", systemImage: "sparkles") {
                        run {
                            let next = try await plan.proposing(request, schema: schema, generate: DesignAssistant.generate)
                            try await update(next)
                            request = ""
                        }
                    }.disabled(request.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                } header: { Text("Apple Intelligence") }
            }
            #endif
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
                        Label(change.summary, systemImage: change.kind.hasPrefix("remove") ? "minus.circle" : "checkmark.circle")
                            .foregroundStyle(change.kind.hasPrefix("remove") ? Color.red : Color.primary)
                    }
                    Button("Undo last change", systemImage: "arrow.uturn.backward") {
                        var next = plan
                        next.changes.removeLast()
                        run { try await update(next) }
                    }
                }
            }
        }
        .formStyle(.grouped)
        .disabled(busy || !ready)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(original == nil ? "Create" : "Save copy") { confirming = true }
                    .disabled(busy || plan.changes.isEmpty || name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .overlay { if busy { ProgressView().padding().background(.regularMaterial, in: .rect(cornerRadius: 16)) } }
        .task {
            name = library.uniqueName(original?.name ?? "My app")
            plan.source = original?.file.path(percentEncoded: false)
            do { schema = try await plan.validate(); ready = true }
            catch { problem = error.localizedDescription }
        }
        .sheet(isPresented: .presenting($editing)) {
            if let editing {
                ChangeEditor(change: editing) { change in
                    var next = plan
                    next.changes.append(change)
                    try await update(next)
                    self.editing = nil
                }
            }
        }
        .alert("Review changes", isPresented: $confirming) {
            Button("Install app") { run { try await install() } }
            Button("Cancel", role: .cancel) {}
        } message: { Text(plan.changes.map(\.summary).joined(separator: "\n")) }
        .alert("Designer", isPresented: .presenting($problem)) { Button("OK") {} } message: { Text(problem ?? "") }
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

    private func update(_ next: DesignPlan) async throws {
        schema = try await next.validate()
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
        try await plan.validate(to: temp, name: name)
        let copy = LibraryApp(name: library.uniqueName(name.trimmingCharacters(in: .whitespacesAndNewlines)),
                              icon: original?.icon ?? .document, source: .document,
                              customSymbol: original?.customSymbol, accent: original?.accent)
        try await library.install(copy, from: temp)
        finish(copy)
    }
}

private struct ChangeEditor: View {
    @State var change: SchemaChange
    let save: (SchemaChange) async throws -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var error: String?
    @State private var busy = false

    var body: some View {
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
        #if os(macOS)
        .frame(minWidth: 420, minHeight: 360)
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
        if draft.kind == "addField" { draft.field = generatedKey.wrappedValue }
        busy = true
        Task {
            defer { busy = false }
            do { try await save(draft) } catch { self.error = error.localizedDescription }
        }
    }
}
#endif
