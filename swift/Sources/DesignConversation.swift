#if PERSONAL
import SwiftUI

@MainActor @Observable
final class DesignConversation {
    struct Turn: Identifiable {
        let id = UUID()
        let request: String
        let edits: [SchemaChange]
    }

    var visible = false
    var request = ""
    var scope = DesignScope.automatic
    private(set) var history: [Turn] = []
    private(set) var preview: DesignDraft?
    private(set) var edits: [SchemaChange] = []
    private(set) var progress: String?
    private(set) var issue: String?
    private var work: Task<Void, Never>?
    private var base: [SchemaChange] = []
    var pending: Bool { progress != nil || preview != nil }

    // Bind short follow-ups only to a single field that still exists in this
    // draft. Never turn a pronoun into an implicit deletion.
    func prompt(for draft: DesignDraft) -> String {
        let text = request.trimmingCharacters(in: .whitespacesAndNewlines)
        guard scope != .structure, let turn = history.last, turn.edits.count == 1,
              let last = turn.edits.first, ["labelField", "addField"].contains(last.kind),
              scope == .automatic || scope == .entity(last.entity),
              draft.plan.changes.contains(last), draft.schema[last.entity]?.properties?[last.field] != nil,
              let match = text.range(of: #"(?i)^(rename|relabel|call) (it|that field) (to )?"#, options: .regularExpression)
        else { return text }
        return "Change the display label of \(last.entity).\(last.field) to \(text[match.upperBound...])"
    }

    func start(_ draft: DesignDraft, selected: String?) {
        #if canImport(FoundationModels)
        if #available(macOS 26, iOS 26, *) {
            let text = prompt(for: draft)
            let target = scope
            begin(draft) { report in
                try await DesignGuide(report: report).suggest(text, draft: draft, scope: target, selected: selected)
            }
            return
        }
        #endif
        issue = "Apple Intelligence requires macOS 26 or iOS 26 or later. You can still edit the app manually."
    }

    @discardableResult
    func begin(_ draft: DesignDraft,
               generate: @escaping @MainActor (@escaping (String, DesignDraft) -> Void) async throws -> DesignDraft
    ) -> Task<Void, Never>? {
        guard !pending, !request.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return nil }
        issue = nil
        base = draft.plan.changes
        progress = "Reading your request…"
        work = Task { [self] in
            do {
                try Task.checkCancellation()
                let result = try await generate { [weak self] status, candidate in
                    guard !Task.isCancelled, let self else { return }
                    self.progress = status
                    self.preview = candidate
                    self.edits = Array(candidate.plan.changes.dropFirst(self.base.count))
                }
                try Task.checkCancellation()
                preview = result
                edits = Array(result.plan.changes.dropFirst(base.count))
            } catch {
                guard !Task.isCancelled else { return }
                preview = nil
                edits = []
                issue = error.localizedDescription
            }
            progress = nil
            work = nil
        }
        return work
    }

    func discard() {
        work?.cancel()
        work = nil
        preview = nil
        progress = nil
        issue = nil
        edits = []
    }

    func accept(current: DesignPlan) -> DesignDraft? {
        guard let preview, progress == nil, !edits.isEmpty,
              current.changes == base, current.source == preview.plan.source else { return nil }
        history.append(Turn(request: request, edits: edits))
        request = ""
        discard()
        return preview
    }
}

struct DesignChangeIcon: View {
    let edit: SchemaChange

    var body: some View {
        let removal = edit.kind.hasPrefix("remove") || edit.setting?.operation == "remove"
        let adding = edit.kind.hasPrefix("add") || edit.setting?.operation == "add" || edit.setting?.operation == "append"
        Image(systemName: removal ? "minus.circle.fill" : adding ? "plus.circle.fill" : "pencil.circle.fill")
            .foregroundStyle(removal ? Color.red : adding ? Color.green : Color.blue)
            .accessibilityLabel(removal ? "Removal" : adding ? "Addition" : "Edit")
    }
}

struct DesignChangeLabel: View {
    let edit: SchemaChange
    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 9) {
            DesignChangeIcon(edit: edit)
            VStack(alignment: .leading, spacing: 5) {
                Text(edit.summary).fixedSize(horizontal: false, vertical: true)
                if let setting = edit.setting, setting.operation != "remove" {
                    Text(setting.value).font(.system(.caption, design: .monospaced))
                        .textSelection(.enabled).fixedSize(horizontal: false, vertical: true)
                    if setting.navigate == true { Text("Also add to navigation").font(.caption) }
                }
                if let rules = edit.rules {
                    Text([rules.required ? "Required" : "", rules.unique ? "Unique" : ""]
                        .filter { !$0.isEmpty }.joined(separator: " · ")).font(.caption)
                }
            }
        }
    }
}

struct DesignPanel: View {
    @Bindable var chat: DesignConversation
    let draft: DesignDraft
    let selected: String?
    let accept: () -> Void
    @FocusState private var composing: Bool

    var body: some View {
        VStack(spacing: 0) {
            #if os(macOS)
            if chat.history.isEmpty && !chat.pending {
                VStack(alignment: .leading, spacing: 12) {
                    introduction
                    if let issue = chat.issue {
                        Label(issue, systemImage: "exclamationmark.triangle")
                            .fixedSize(horizontal: false, vertical: true)
                            .padding(12).frame(maxWidth: .infinity, alignment: .leading)
                            .background(.orange.opacity(0.10), in: .rect(cornerRadius: 10))
                    }
                }.frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal, 16).padding(.top, 24)
            } else {
                transcript
                Divider()
            }
            #else
            transcript
            Divider()
            #endif
            controls
        }
        #if os(macOS)
        .onAppear { composing = !chat.pending }
        #else
        .scrollDismissesKeyboard(.interactively)
        #endif
        .onChange(of: draft.schema.keys.sorted(), initial: true) { _, keys in
            if case .entity(let key) = chat.scope, !keys.contains(key) { chat.scope = .automatic }
        }
    }

    private var transcript: some View {
        ScrollViewReader { reader in
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    if chat.history.isEmpty && !chat.pending { introduction }
                    ForEach(chat.history) { turn in
                        bubble(turn.request)
                        DisclosureGroup("Accepted · \(turn.edits.count)") {
                            changes(turn.edits)
                        }.font(.callout)
                    }
                    if chat.pending {
                        bubble(chat.request)
                        changes(chat.edits)
                        if let progress = chat.progress {
                            HStack {
                                ProgressView().controlSize(.small)
                                Text(progress).foregroundStyle(.secondary)
                            }
                        } else {
                            Label(chat.edits.isEmpty ? "No changes to add" : "Ready for review", systemImage: "checkmark.seal")
                                .foregroundStyle(.secondary).font(.callout)
                            if chat.edits.contains(where: { $0.kind.hasPrefix("remove") || $0.setting?.operation == "remove" }) {
                                Text("Removing fields or entities can make data inaccessible in the copy.")
                                    .foregroundStyle(.red).font(.callout)
                            }
                        }
                    }
                    if let issue = chat.issue {
                        Label(issue, systemImage: "questionmark.bubble")
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    Color.clear.frame(height: 1).id("end")
                }.frame(maxWidth: .infinity, alignment: .leading).padding(18)
            }.onChange(of: chat.progress) { _, _ in reader.scrollTo("end", anchor: .bottom) }
                .onChange(of: chat.edits) { _, _ in reader.scrollTo("end", anchor: .bottom) }
                .onChange(of: chat.issue) { _, _ in reader.scrollTo("end", anchor: .bottom) }
        }
    }

    @ViewBuilder private var controls: some View {
        if chat.pending {
            HStack {
                Button(chat.progress == nil ? "Revise" : "Stop") { chat.discard(); composing = true }
                Spacer()
                Button(chat.edits.contains { $0.setting?.path.first == "scripts" } ? "Add reviewed script" : "Add to draft", action: accept).buttonStyle(.borderedProminent)
                    .disabled(chat.progress != nil || chat.edits.isEmpty)
            }.controlSize(.large).padding(16)
        } else {
            composer
        }
    }

    private func bubble(_ text: String) -> some View {
        Text(text).fixedSize(horizontal: false, vertical: true).padding(12)
            .background(.tint.opacity(0.12), in: .rect(cornerRadius: 16))
            .frame(maxWidth: .infinity, alignment: .trailing)
    }

    private func changes(_ edits: [SchemaChange]) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            ForEach(edits.indices, id: \.self) { i in DesignChangeLabel(edit: edits[i]) }
        }.frame(maxWidth: .infinity, alignment: .leading)
    }

    private var scripting: Bool { chat.scope == .configuration(["scripts", "forms"]) }

    private var introduction: some View {
        let empty = draft.schema.isEmpty
        return VStack(alignment: .leading, spacing: 12) {
            Image(systemName: "sparkles").font(.largeTitle).foregroundStyle(.indigo.gradient)
                .accessibilityHidden(true)
            Text(scripting ? "Create a form script" : empty ? "Describe your app" : "Refine your app").font(.title2.bold())
            Text(scripting ? "Name the record type and give the script a title. Review the generated Lua before adding it to your draft." :
                    empty ? "What would you like to keep track of?" :
                    "Choose a target to design a view, refine a field or change how your app works.")
                .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            Button {
                if scripting {
                    let entity = draft.schema.keys.sorted().first ?? "record"
                    chat.request = "Create a Lua form for \(entity) called Quick Entry"
                } else if empty {
                    chat.request = "Create a Book entity (book). Add author (text), published (date) and status (choice: unread, reading, read)."
                } else {
                    if let selected { chat.scope = .entity(selected) }
                    chat.request = "Add a date field called reviewed."
                }
                composing = true
            } label: {
                Label(scripting ? "Try a quick entry form" : empty ? "Try a reading list" : "Try adding a date", systemImage: "arrow.down.left")
            }.buttonStyle(.borderless)
        }
    }

    private var composer: some View {
        VStack(alignment: .leading, spacing: 10) {
            if !draft.schema.isEmpty {
                Picker("Target", selection: $chat.scope) {
                    Text("Automatic").tag(DesignScope.automatic)
                    Text("App structure").tag(DesignScope.structure)
                    if case .configuration(let path) = chat.scope, path.count > 2 {
                        Text(path.joined(separator: " › ")).tag(DesignScope.configuration(path))
                    }
                    ForEach(Array(Set(draft.features.map(\.group))).sorted(), id: \.self) { group in
                        Section(group) {
                            ForEach(draft.features.filter { $0.group == group }) { feature in
                                Text(feature.title).tag(DesignScope.configuration(feature.path))
                            }
                        }
                    }
                    ForEach(draft.schema.keys.sorted(), id: \.self) { key in
                        Text(draft.schema[key]?.label ?? key).tag(DesignScope.entity(key))
                    }
                }.pickerStyle(.menu)
                #if os(macOS)
                .frame(maxWidth: 320, alignment: .leading)
                #endif
            }
            TextField(draft.schema.isEmpty ? "Describe your app…" : "Describe a change…",
                      text: $chat.request, axis: .vertical)
                .textFieldStyle(.plain).lineLimit(3...7).focused($composing).padding(12)
                .background(.background, in: .rect(cornerRadius: 12))
                .overlay { RoundedRectangle(cornerRadius: 12).strokeBorder(.quaternary) }
            HStack {
                Text("On device").font(.caption).foregroundStyle(.secondary)
                Spacer()
                Button("Suggest", systemImage: "arrow.up") {
                    composing = false
                    chat.start(draft, selected: selected)
                }.buttonStyle(.borderedProminent).controlSize(.large)
                    .disabled(chat.request.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    .keyboardShortcut(.return, modifiers: .command)
            }
        }.padding(16)
    }
}
#endif
