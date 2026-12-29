#if PERSONAL
import SwiftUI

struct RelationshipRow: View {
    let link: DesignEntity.Link
    let schema: DesignSchema

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: link.incoming ? "arrow.down.left" : "arrow.up.right")
                .foregroundStyle(.tint)
                .accessibilityLabel(link.incoming ? "Incoming" : "Outgoing")
            VStack(alignment: .leading, spacing: 3) {
                Text(link.label ?? link.key).fontWeight(.medium)
                Text((link.targets ?? []).map { schema[$0]?.label ?? $0 }.joined(separator: ", "))
                    .font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
            Text(link.many ? "Many" : "One").font(.callout).foregroundStyle(.secondary)
        }
        .padding(.vertical, 8)
    }
}

struct RelationshipEditor: View {
    let source: String
    let schema: DesignSchema
    let save: (SchemaChange) async throws -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var target = ""
    @State private var many = false
    @State private var label = ""
    @State private var inverse = ""
    @State private var key = ""
    @State private var saving = false
    @State private var problem: String?

    private var destination: String {
        target.isEmpty ? (schema.keys.sorted().first { $0 != source } ?? source) : target
    }

    var body: some View {
        let defaults = SchemaChange.link(from: source, to: destination, many: many, schema: schema)
        let from = schema[source]?.label ?? source
        let to = schema[destination]?.label ?? destination
        NavigationStack {
            Form {
                Section {
                    LabeledContent("From", value: from)
                    Picker("To", selection: Binding(get: { destination }, set: { target = $0 })) {
                        ForEach(schema.keys.sorted(), id: \.self) { name in
                            Text(schema[name]?.label ?? name).tag(name)
                        }
                    }
                    Picker("Selection", selection: $many) {
                        Text("One").tag(false)
                        Text("Many").tag(true)
                    }.pickerStyle(.segmented)
                } footer: {
                    Text("Each \(from) can link to \(many ? "multiple records" : "one record") of type \(to). The link is optional.")
                }
                Section("Labels") {
                    LabeledContent("On \(from)") {
                        TextField("Picker label", text: $label, prompt: Text(defaults.label))
                    }
                    LabeledContent("Reverse on \(to)") {
                        TextField("Reverse label", text: $inverse, prompt: Text(defaults.relation?.inverse ?? ""))
                    }
                }
                Section {
                    LabeledContent("Key") {
                        TextField("Relationship key", text: $key, prompt: Text(defaults.relation?.key ?? ""))
                            .fontDesign(.monospaced)
                            #if os(iOS)
                            .textInputAutocapitalization(.never).autocorrectionDisabled()
                            #endif
                    }
                } footer: {
                    Text("Leave blank to use the suggested names. Give each relationship a unique key.")
                }
                if let problem { Text(problem).foregroundStyle(.red) }
            }
            .formStyle(.grouped)
            .multilineTextAlignment(.trailing)
            .navigationTitle("Add relationship")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Add") {
                        var edit = defaults
                        if !label.isEmpty { edit.label = label }
                        if !inverse.isEmpty { edit.relation?.inverse = inverse }
                        if !key.isEmpty { edit.relation?.key = key }
                        saving = true
                        Task {
                            defer { saving = false }
                            do { try await save(edit) }
                            catch { problem = error.localizedDescription }
                        }
                    }
                }
            }
        }
        .disabled(saving)
        .interactiveDismissDisabled(saving)
        #if os(macOS)
        .frame(width: 480, height: 490)
        #endif
    }
}
#endif
