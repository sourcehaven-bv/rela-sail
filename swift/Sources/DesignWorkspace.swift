#if PERSONAL && os(macOS)
import SwiftUI

struct DesignWorkspace: View {
    let original: LibraryApp?
    @Binding var name: String
    @Binding var symbol: String?
    @Binding var accent: AppAccent?
    @Binding var selected: String?
    @Binding var editing: SchemaChange?
    @Bindable var chat: DesignConversation
    let plan: DesignPlan
    let committed: DesignSchema
    private var schema: DesignSchema { chat.preview?.schema ?? committed }
    private var showing: String? {
        if let selected, schema[selected] != nil { return selected }
        return chat.pending ? schema.keys.sorted().first : nil
    }
    let busy: Bool
    let ready: Bool
    let canUndo: Bool
    let canRedo: Bool
    let cancel: () -> Void
    let back: () -> Void
    let forward: () -> Void
    let apply: (DesignPlan) -> Void
    let accept: () -> Void
    let install: () -> Void

    @State private var filter = ""
    @State private var appearance = false
    @State private var reviewing = false
    @State private var discarding = false
    @State private var preview = true
    @State private var previewValues: [String: String] = [:]
    @State private var columnVisibility = NavigationSplitViewVisibility.all

    private var icon: AppIcon { original?.icon ?? .document }
    private var color: Color { accent?.color ?? icon.tint }
    private var validName: Bool { !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
    private var entities: [String] {
        schema.keys.sorted().filter { key in
            filter.isEmpty || key.localizedCaseInsensitiveContains(filter)
                || schema[key]?.label?.localizedCaseInsensitiveContains(filter) == true
        }
    }

    var body: some View {
        NavigationSplitView(columnVisibility: $columnVisibility) {
            sidebar.navigationSplitViewColumnWidth(min: 194, ideal: 228, max: 320)
        } detail: {
            HStack(spacing: 0) {
                if let selected = showing, let entity = schema[selected] {
                    fieldList(selected, entity)
                    if preview && !chat.visible {
                        Divider()
                        SampleRecord(entity: entity, key: selected, values: $previewValues)
                            .frame(minWidth: 250, idealWidth: 314, maxWidth: 370)
                            .background(.regularMaterial)
                            .transition(.move(edge: .trailing).combined(with: .opacity))
                    }
                } else if chat.visible && schema.isEmpty {
                    Spacer(minLength: 0)
                } else if ready && schema.isEmpty && original == nil {
                    welcome
                } else {
                    ContentUnavailableView(ready ? "Select an entity" : "No schema loaded", systemImage: "square.stack.3d.up")
                }
                if chat.visible {
                    if !schema.isEmpty { Divider() }
                    DesignPanel(chat: chat, draft: DesignDraft(plan: plan, schema: committed),
                                selected: selected, accept: accept)
                        .frame(minWidth: 250, idealWidth: 340, maxWidth: schema.isEmpty ? 520 : 370)
                        .background(.regularMaterial)
                    if schema.isEmpty { Spacer(minLength: 0) }
                }
            }
            .background(Color(nsColor: .textBackgroundColor))
            .navigationTitle("App Designer")
            .toolbar { controls }
        }
        .navigationSplitViewStyle(.balanced)
        .frame(minWidth: 945, minHeight: 575)
        .disabled(busy)
        .overlay {
            if busy { ProgressView().padding(20).background(.regularMaterial, in: .rect(cornerRadius: 16)) }
        }
        .onChange(of: chat.pending) { _, pending in
            if !pending && committed[selected ?? ""] == nil { selected = committed.keys.sorted().first }
        }
        .onChange(of: selected) { _, selection in
            if let selection, !entities.contains(selection) { filter = "" }
        }
        .onChange(of: plan.changes) { _, _ in
            previewValues = previewValues.filter { entry in
                let keys = entry.key.split(separator: ".", maxSplits: 1).map(String.init)
                guard keys.count == 2, let info = schema[keys[0]]?.properties?[keys[1]] else { return false }
                switch info.type {
                case "enum": return info.values?.contains(entry.value) == true
                case "integer": return Int(entry.value) != nil
                case "boolean": return ["true", "false"].contains(entry.value)
                case "date": return Double(entry.value) != nil
                default: return true
                }
            }
        }
        .confirmationDialog("Discard this design?", isPresented: $discarding, titleVisibility: .visible) {
            Button("Discard changes", role: .destructive, action: cancel)
            Button("Keep editing", role: .cancel) {}
        } message: { Text("Your original apps will stay unchanged.") }
        .sheet(isPresented: $reviewing) { review }
    }

    @ToolbarContentBuilder private var controls: some ToolbarContent {
        ToolbarItem(placement: .navigation) {
            Button("My apps", systemImage: "chevron.backward") {
                if plan.changes.isEmpty { cancel() } else { discarding = true }
            }.help("Return to My apps").disabled(chat.pending)
        }
        ToolbarItemGroup {
            Button("Undo", systemImage: "arrow.uturn.backward", action: back)
                .disabled(!canUndo || chat.pending).help("Undo schema change")
            Button("Redo", systemImage: "arrow.uturn.forward", action: forward)
                .disabled(!canRedo || chat.pending).help("Redo schema change")
        }
        ToolbarItem {
            if #available(macOS 26, *) {
                Toggle("Apple Intelligence", systemImage: "sparkles", isOn: $chat.visible)
                    .disabled(!ready || chat.pending).help("Describe a change with Apple Intelligence")
            }
        }
        ToolbarItem {
            Toggle("Preview", systemImage: "sidebar.right", isOn: Binding(
                get: { preview && !chat.visible },
                set: { preview = $0; chat.visible = false }
            ))
                .disabled(schema.isEmpty || chat.pending).help("Show a sample record")
        }
        ToolbarItem(placement: .confirmationAction) {
            Button("Review changes") { reviewing = true }
                .buttonStyle(.borderedProminent)
                .disabled(plan.changes.isEmpty || !validName || !ready || chat.pending)
                .help(validName ? "Review before installing" : "Enter an app name")
        }
    }

    private var sidebar: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack(spacing: 10) {
                Button { appearance.toggle() } label: {
                    AppTile(symbol: symbol ?? icon.symbol, tint: color, side: 42)
                }.buttonStyle(.plain).help("Change icon and color").accessibilityLabel("Change icon and color")
                    .popover(isPresented: $appearance) {
                        AppearancePicker(icon: icon, symbol: $symbol, accent: $accent)
                            .frame(width: 350, height: 480)
                    }
                VStack(alignment: .leading, spacing: 3) {
                    TextField("App name", text: $name)
                        .textFieldStyle(.plain).font(.headline).help("Name your app")
                    Text(original == nil ? "New app" : "Editing a copy").foregroundStyle(.secondary).font(.caption)
                }
            }.padding(.horizontal, 16).padding(.top, 18)
            HStack {
                Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                TextField("Find an entity", text: $filter).textFieldStyle(.plain)
                if !filter.isEmpty {
                    Button("Clear", systemImage: "xmark.circle.fill") { filter = "" }
                        .buttonStyle(.plain).labelStyle(.iconOnly)
                }
            }.padding(7).background(.quaternary.opacity(0.6), in: .rect(cornerRadius: 8)).padding(.horizontal, 12)
            List(selection: $selected) {
                Section("Entities") {
                    ForEach(entities, id: \.self) { key in
                        HStack {
                            Label(schema[key]?.label ?? key, systemImage: "square.stack.3d.up")
                            Spacer()
                            Text("\(schema[key]?.properties?.count ?? 0)").foregroundStyle(.secondary).monospacedDigit()
                        }.padding(.vertical, 4).tag(key)
                    }
                }
            }
            .listStyle(.sidebar)
            .overlay {
                if entities.isEmpty && !filter.isEmpty { ContentUnavailableView.search(text: filter) }
            }
            Divider()
            Button("Add entity", systemImage: "plus", action: addEntity)
                .buttonStyle(.plain).padding(.horizontal, 18).padding(.bottom, 16)
                .disabled(!ready || chat.pending).keyboardShortcut("n", modifiers: [.command, .shift])
        }
    }

    private func addEntity() {
        editing = SchemaChange(kind: "addEntity", entity: "")
    }

    private var welcome: some View {
        ScrollView {
            VStack(spacing: 18) {
                ZStack {
                    ForEach(-1...1, id: \.self) { index in
                        AppTile(symbol: ["calendar", "textformat", "checklist"][index+1],
                                tint: [Color.orange, .indigo, .teal][index+1], side: 72)
                            .rotationEffect(.degrees(Double(index) * 13))
                            .offset(x: CGFloat(index * 62), y: index == 0 ? -9 : 0)
                            .shadow(color: .black.opacity(0.12), radius: 8, y: 5)
                            .zIndex(index == 0 ? 1 : 0)
                    }
                }.frame(height: 110)
                Text("What will you keep track of?").font(.system(size: 28, weight: .bold))
                Text("Start with an entity like Book or Client. Each one gets a list, a form and a space for notes.")
                    .multilineTextAlignment(.center).foregroundStyle(.secondary).frame(maxWidth: 370)
                HStack {
                    if #available(macOS 26, *) {
                        Button("Describe your app", systemImage: "sparkles") { chat.visible = true }
                            .buttonStyle(.borderedProminent)
                    }
                    Button("Add your first entity", systemImage: "plus", action: addEntity)
                }.controlSize(.large)
                HStack { Rectangle().fill(.quaternary).frame(height: 1); Text("Or try a starting point").fixedSize().foregroundStyle(.secondary); Rectangle().fill(.quaternary).frame(height: 1) }
                    .padding(.top, 18)
                HStack(spacing: 14) {
                    ForEach(DesignExample.allCases, id: \.self) { example in
                        Button {
                            if name == "My app" || DesignExample(rawValue: name) != nil {
                                name = example.rawValue
                            }
                            symbol = example.symbol
                            accent = example.accent
                            apply(DesignPlan(changes: example.changes))
                        } label: {
                            VStack(alignment: .leading, spacing: 10) {
                                AppTile(symbol: example.symbol, tint: example.accent.color, side: 36)
                                Text(example.rawValue).font(.headline)
                                Text(example.detail).font(.callout).foregroundStyle(.secondary)
                            }.frame(maxWidth: .infinity, alignment: .leading).padding(16)
                                .background(.quaternary.opacity(0.4), in: .rect(cornerRadius: 14))
                                .overlay { RoundedRectangle(cornerRadius: 14).strokeBorder(.quaternary) }
                                .contentShape(Rectangle())
                        }.buttonStyle(.plain)
                    }
                }
            }.frame(maxWidth: 570).padding(40).frame(maxWidth: .infinity)
        }.defaultScrollAnchor(.center)
    }

    private func fieldList(_ key: String, _ entity: DesignEntity) -> some View {
        let properties = entity.properties ?? [:]
        return VStack(alignment: .leading, spacing: 0) {
            HStack {
                VStack(alignment: .leading, spacing: 6) {
                    Text(entity.label ?? key).font(.system(size: 28, weight: .bold)).lineLimit(2)
                    Text(key).font(.system(.body, design: .monospaced)).foregroundStyle(.secondary)
                }
                Spacer()
                if #available(macOS 26, *), !chat.pending && !chat.visible {
                    Button("Refine", systemImage: "sparkles") {
                        chat.scope = .entity(key)
                        chat.visible = true
                    }.help("Suggest edits for this entity")
                }
                if schema.count > 1 && !chat.pending {
                    Menu {
                        Button("Remove entity…", role: .destructive) {
                            editing = SchemaChange(kind: "removeEntity", entity: key)
                        }
                    } label: { Label("Entity actions", systemImage: "ellipsis.circle") }
                    .menuStyle(.borderlessButton).labelStyle(.iconOnly).fixedSize()
                }
            }.padding(.bottom, 28)
            HStack {
                Text("Fields").font(.title2.bold())
                Text("\(properties.count)").foregroundStyle(.secondary).monospacedDigit()
                Spacer()
                Button("Add field", systemImage: "plus") {
                    editing = SchemaChange(kind: "addField", entity: key)
                }.disabled(chat.pending).keyboardShortcut("f", modifiers: [.command, .shift])
            }.padding(.bottom, 12)
            Divider()
            ScrollView {
                LazyVStack(spacing: 0) {
                    ForEach(entity.fieldKeys, id: \.self) { field in
                        if let info = properties[field] {
                            if chat.pending {
                                HStack {
                                    if let step = chat.edits.last(where: { $0.entity == key && $0.field == field }) {
                                        Image(systemName: step.kind == "addField" ? "plus.circle.fill" : "pencil.circle.fill")
                                            .foregroundStyle(step.kind == "addField" ? Color.green : Color.blue)
                                    }
                                    FieldRow(key: field, info: info)
                                }
                            } else {
                                Button {
                                    editing = SchemaChange(kind: "labelField", entity: key, field: field, label: info.label ?? field)
                                } label: { FieldRow(key: field, info: info) }
                                .buttonStyle(.plain)
                            }
                            Divider()
                        }
                    }
                    HStack {
                        Text("Relationships").font(.title2.bold())
                        Spacer()
                        Button("Add relationship", systemImage: "link") {
                            editing = SchemaChange(kind: "addRelation", entity: key)
                        }.disabled(chat.pending)
                    }.padding(.top, 24).padding(.bottom, 12)
                    Divider()
                    ForEach(entity.relationships) { link in
                        RelationshipRow(link: link, schema: schema)
                        Divider()
                    }
                }
            }.id(key)
            Divider()
            HStack {
                Image(systemName: "checkmark.circle.fill").foregroundStyle(.green)
                Text(chat.pending ? "Suggestion preview" : plan.changes.isEmpty ? "No changes" : "Validated by rela")
                Spacer()
                if !plan.changes.isEmpty && !chat.pending {
                    Button("Changes (\(plan.changes.count))") { reviewing = true }.buttonStyle(.link)
                }
            }.foregroundStyle(.secondary).padding(.vertical, 16)
        }.padding(.horizontal, 26).padding(.top, 28).frame(minWidth: 410, maxWidth: .infinity)
    }

    private var review: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                AppTile(symbol: symbol ?? icon.symbol, tint: color, side: 44)
                VStack(alignment: .leading) {
                    Text(name).font(.title2.bold())
                    Text(original == nil ? "New local app" : "Your original app stays unchanged.").foregroundStyle(.secondary)
                }
            }
            List(plan.changes.indices, id: \.self) { i in
                let change = plan.changes[i]
                DesignChangeLabel(edit: change).padding(.vertical, 5)
            }.clipShape(.rect(cornerRadius: 10))
            HStack {
                Button("Keep editing") { reviewing = false }.keyboardShortcut(.cancelAction)
                Spacer()
                Button(original == nil ? "Create app" : "Install copy") { reviewing = false; install() }
                    .disabled(!validName).keyboardShortcut(.defaultAction)
            }
        }.padding(24).frame(width: 490, height: 400)
    }
}
#endif
