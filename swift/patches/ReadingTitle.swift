import SwiftUI
import Halyard
import HalyardUI

/// A computed title or a read-only record has no inline text action.
struct ReadingTitle: View {
    let item: LensItem<Components.ItemV1>
    @State private var draft: String?
    @State private var original = ""
    @State private var saving = false
    @FocusState private var focused: Bool

    var body: some View {
        let title = item.page.title
        #if os(macOS)
        if let subject = item.page.subject,
           let block = item.page.blocks.first(where: { $0.id == subject }),
           let key = block.class, let field = item.page.classes?[key]?.edit?.first,
           let action = item.fieldActions(subject, field.string).first(where: { actionEdit($0)?.input == .text }) {
            if draft != nil {
                if title != original && !saving {
                    Text("This title changed. Press Escape to load the latest version.").font(.callout).foregroundStyle(.secondary)
                }
                TextField(action.label, text: Binding(get: { draft ?? title }, set: { draft = $0; item.setDirty($0 != original) }))
                    .textFieldStyle(.plain)
                    .focused($focused)
                    .disabled(saving)
                    .onAppear { focused = true }
                    .onExitCommand { finish() }
                    .onSubmit { keep(action, subject, field) }
                    .onChange(of: focused) { _, now in if !now { keep(action, subject, field) } }
            } else {
                Button {
                    original = title
                    draft = title
                } label: { Text(verbatim: title) }
                .buttonStyle(.plain).help(action.label)
            }
        } else { Text(verbatim: title).textSelection(.enabled) }
        #else
        Text(verbatim: title).textSelection(.enabled)
        #endif
    }

    private func finish() {
        draft = nil
        item.setDirty(false)
    }

    private func keep(_ action: Action, _ subject: ID, _ field: ID) {
        guard !saving, let text = draft else { return }
        guard text != original else { finish(); return }
        guard item.page.title == original else { return }
        saving = true
        Task { @MainActor in
            let result = await item.submit(action, subject: subject, field: field, values: ["value": .string(text)])
            if EditState(result) == .idle { finish() }
            saving = false
        }
    }
}
