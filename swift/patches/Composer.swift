import SwiftUI
import Halyard

public extension EnvironmentValues {
    @Entry var compactNotes = false
}

extension EnvironmentValues {
    @Entry var inlineCreation: Props?
}

extension Navigator {
    var inlineStyle: Props? {
        #if os(macOS)
        guard let style = creationStyle, collection?.path == onView.first?.path,
              let task = onView[safe: 1], task.intent == "task",
              let path = URLComponents(string: task.path),
              path.percentEncodedPath == style["form"]?.stringValue,
              path.queryItems?.contains(where: { $0.name == "copy" }) != true,
              ["automatic", "inline"].contains(style["creation"]?.stringValue ?? "") else { return nil }
        return style
        #else
        return nil
        #endif
    }
}

#if os(macOS)
/// The compact presentation is another view of the task. Its session, input
/// IDs, draft, permissions, conditional visibility and submit queue stay put.
private struct EntryFields {
    let title: FormInput
    let notes: FormInput?
    let quick: [FormInput]

    @MainActor init?(_ context: PageContext, _ style: Props) {
        guard let primary = context.taskSave?.props?["sail.composer"]?.stringValue,
              let inputs = context.resolver?.form("form:save") else { return nil }
        let states = context.presentation("form:save")
        let visible = inputs.filter { !$0.readonly && states[$0.name] != .hidden }
        let key = style["primary"]?.stringValue ?? ""
        let first = key.isEmpty ? primary : "p:" + key
        let texts = visible.filter { $0.props.input == "text" }
        guard let heading = texts.first(where: { $0.name == first }) ?? (key.isEmpty ? texts.first : nil) else { return nil }
        title = heading
        let body = style["notes"]?.stringValue ?? ""
        let field = body.isEmpty || body == "body" ? "content" : "p:" + body
        notes = visible.first { body != "none" && $0.id != heading.id && $0.name == field && ["longtext", "text"].contains($0.type) }
        let notesID = notes?.id
        let other = visible.filter { $0.id != heading.id && $0.id != notesID }
        let names = style["quick"]?.arrayValue?.compactMap(\.stringValue) ?? []
        let buttons = other.filter { ["date", "choice", "relation", "boolean", "text"].contains($0.type) }
        if names.isEmpty {
            quick = Array(buttons.prefix(3))
        } else {
            quick = names.prefix(3).compactMap { key in
                buttons.first { field in ["p:", "r:", "r+:"].contains(where: { prefix in prefix + key == field.name }) }
            }
        }
        // Never leave a required value hidden behind an icon.
        guard other.allSatisfy({ input in
            !(input.required || states[input.name] == .required) ||
                !(queryValues(input.type, input.value(context.typed[input.id])) ?? []).isEmpty
        }) else { return nil }
        if style["creation"]?.stringValue == "automatic" && other.count != quick.count { return nil }
    }
}

struct CreationPresentation<Content: View>: View {
    @ViewBuilder let content: () -> Content
    @Environment(\.inlineCreation) private var style
    @Environment(PageContext.self) private var context
    @State private var expanded = false

    var body: some View {
        if let style {
            let fields = EntryFields(context, style)
            let session = context.session
            let needsForm = session.gone != nil || session.streamError != nil ||
                (session.page != nil && (fields == nil || !session.problems.isEmpty))
            Group {
                if let fields, !expanded {
                    EntryCard(fields: fields, expand: { expanded = true })
                } else { Color.clear.frame(height: 1) }
            }
            .onChange(of: needsForm, initial: true) { _, needed in if needed { expanded = true } }
            .onChange(of: expanded, initial: true) { _, full in
                context.addAnother = !full && style["after"]?.stringValue == "another"
            }
            .sheet(isPresented: $expanded) {
                NavigationStack { content() }
                    .frame(minWidth: 520, minHeight: 480)
                    .environment(\.inlineCreation, nil)
                    .interactiveDismissDisabled()
            }
        } else { content() }
    }
}

private struct EntryCard: View {
    @Environment(PageContext.self) private var context
    @Environment(\.halyardStrings) private var strings
    let fields: EntryFields
    let expand: () -> Void
    @State private var editingNotes = false
    @State private var popover: ID?
    @State private var discard = false
    @FocusState private var focused: Bool

    private func block(_ input: FormInput) -> Block? {
        context.resolver?.formInputs("form:save").first { $0.id == input.id }
    }

    private func submit() {
        if context.canSubmitTask, let action = context.taskSubmit { context.perform(action) }
    }

    private func icon(_ input: FormInput) -> String {
        switch input.type {
        case "date": input.name.contains("start") ? "calendar.badge.clock" : "calendar"
        case "relation": "folder"
        case "choice": "circle.dashed"
        case "boolean": "checkmark.square"
        default: "tag"
        }
    }

    private func action(_ input: FormInput) -> some View {
        let value = input.value(context.typed[input.id])
        let selected = !(queryValues(input.type, value) ?? []).isEmpty
        let summary = context.relationLabels[input.id] ?? input.props.choices.first {
            $0.value == value.stringValue
        }?.label ?? value.stringValue ?? ""
        let hint = summary.isEmpty ? input.label : input.label + " · " + summary
        return Button { popover = input.id } label: {
            HStack(spacing: 3) {
                Image(systemName: icon(input))
                if selected && input.type == "choice" && !summary.isEmpty {
                    Text(verbatim: summary).font(.caption).lineLimit(1)
                }
            }
            .padding(.horizontal, 4).frame(minWidth: 22, minHeight: 24)
            .foregroundStyle(selected ? Color.accentColor : Color.secondary)
            .background(Color.accentColor.opacity(selected ? 0.09 : 0), in: Capsule())
        }
        .help(hint).accessibilityLabel(hint)
        .popover(isPresented: Binding(get: { popover == input.id }, set: { if !$0 { popover = nil } })) {
            if let b = block(input) {
                InputBlock(block: b, input: input).frame(width: 260).padding()
            }
        }
    }

    var body: some View {
        let title = fields.title
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                if let b = block(title) {
                    let control = makeInputControl(context, block: b, input: title, form: "form:save", autosave: false) { $0 }
                    TextField(title.props.placeholder.isEmpty ? title.label : title.props.placeholder, text: control.value)
                        .textFieldStyle(.plain).font(.headline).focused($focused)
                        .onSubmit { submit() }
                }
                Button {
                    if context.typed.isEmpty { context.hooks.cancelTask?() } else { discard = true }
                } label: { Image(systemName: "xmark").foregroundStyle(.secondary) }
                .keyboardShortcut(.cancelAction).help(strings(.cancel)).accessibilityLabel(strings(.cancel))
                .confirmationDialog(strings(.discardChanges), isPresented: $discard) {
                    Button(strings(.discard), role: .destructive) { context.hooks.cancelTask?() }
                    Button(strings(.keepEditing), role: .cancel) {}
                }
            }
            if let notes = fields.notes, let b = block(notes) {
                if editingNotes || context.typed[notes.id] != nil || notes.required || context.presentation("form:save")[notes.name] == .required || !(notes.value(context.typed[notes.id]).stringValue ?? "").isEmpty {
                    InputBlock(block: b, input: notes).environment(\.compactNotes, true)
                } else {
                    Button(notes.name == "content" ? (strings.lang == "nl" ? "Notities" : "Notes") : notes.label) {
                        editingNotes = true
                    }.foregroundStyle(.secondary).frame(maxWidth: .infinity, alignment: .leading)
                }
            }
            HStack(spacing: 4) {
                ForEach(fields.quick, id: \.id) { field in action(field) }
                Spacer(minLength: 4)
                let more = strings.lang == "nl" ? "Volledig formulier" : "Full form"
                Button(action: expand) { Image(systemName: "arrow.up.left.and.arrow.down.right").frame(width: 24, height: 24) }
                    .help(more).accessibilityLabel(more)
                Button { submit() } label: { Image(systemName: "checkmark").fontWeight(.semibold) }
                    .buttonStyle(.borderedProminent).buttonBorderShape(.circle)
                    .keyboardShortcut(.return, modifiers: .command)
                    .disabled(!context.canSubmitTask)
                    .accessibilityLabel(context.taskSubmit?.label ?? "").help(context.taskSubmit?.label ?? "")
            }.padding(.top, 4)
        }
        .buttonStyle(.plain)
        .padding(14).frame(maxWidth: 560)
        .background(.background, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(.quaternary))
        .shadow(color: .black.opacity(0.10), radius: 5, y: 2)
        .padding(10).frame(maxWidth: .infinity)
        .task { focused = true }
    }
}
#endif
