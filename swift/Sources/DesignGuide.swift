#if PERSONAL
import Foundation
#if canImport(FoundationModels)
import FoundationModels
#endif

enum DesignScope: Hashable {
    case automatic, structure, entity(String)
}

struct DesignQuestion: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

struct DesignTarget {
    let request: String
    let words: Set<String>

    init(_ request: String) {
        self.request = request
        words = Set(request.lowercased().split { !$0.isLetter && !$0.isNumber && $0 != "_" }.map(String.init))
    }

    func mentions(_ key: String, label: String? = nil, plural: String? = nil) -> Bool {
        [key, label, plural].compactMap { $0?.lowercased() }.contains { name in
            guard !name.isEmpty else { return false }
            let pattern = "\\b" + NSRegularExpression.escapedPattern(for: name) + "\\b"
            return request.range(of: pattern, options: [.regularExpression, .caseInsensitive]) != nil
        }
    }

    func namesField(_ key: String) -> Bool {
        guard key.range(of: "^[a-z][a-z0-9_]{0,39}$", options: .regularExpression) != nil else { return false }
        let name = key.replacingOccurrences(of: "_", with: " ")
        guard mentions(key) || mentions(name) else { return false }
        if ["date", "text", "string", "boolean", "integer", "choice", "enum", "field"].contains(key) {
            let explicit = #"(?i)\b(?:called|named|field)\s+"# + key + #"\b|\b"# + key + #"\s*\("#
            return request.range(of: explicit, options: .regularExpression) != nil
        }
        return true
    }

    var removing: Bool { !words.isDisjoint(with: ["remove", "delete", "drop"]) }

    var requestsLink: Bool {
        guard !removing, request.range(of: #"(?i)\b(?:field|called|named)\s+(?:link|relation|relationship)\b"#,
                                      options: .regularExpression) == nil else { return false }
        let text = request.lowercased()
        return !words.isDisjoint(with: ["relationship", "relationships", "relation", "relations", "linked", "connect"])
            || (!words.isDisjoint(with: ["link", "links"]) && !words.contains("field"))
            || ["belongs to", "belong to", "has many", "one-to-many", "many-to-many"].contains { text.contains($0) }
    }

    // Explicit quantities override guesses from the model, including reversed endpoints.
    func explicitLink(keys: [String], schema: DesignSchema) -> SchemaChange? {
        guard keys.count == 2 else { return nil }
        for target in keys {
            let names = [target, schema[target]?.label, schema[target]?.plural].compactMap { $0 }
            for name in names {
                let suffix = NSRegularExpression.escapedPattern(for: name) + #"\b"#
                for quantity in ["one", "a", "an", "many", "multiple"] {
                    if request.range(of: #"\bto\s+"# + quantity + #"\s+"# + suffix,
                                     options: [.regularExpression, .caseInsensitive]) != nil {
                        return .link(from: keys[0] == target ? keys[1] : keys[0], to: target,
                                     many: quantity == "many" || quantity == "multiple", schema: schema)
                    }
                }
            }
        }
        return nil
    }

    // nil means a structural request. An empty list requires clarification.
    func resolve(_ schema: DesignSchema, scope: DesignScope, selected: String?) -> [String]? {
        guard !schema.isEmpty, scope != .structure else { return nil }
        if case .entity(let key) = scope { return schema[key] == nil ? [] : [key] }
        let named = schema.keys.sorted().filter { mentions($0, label: schema[$0]?.label, plural: schema[$0]?.plural) }
        if !words.isDisjoint(with: ["entity", "entities", "table", "tables"]) &&
            (removing || !words.isDisjoint(with: ["add", "create", "new"])) { return nil }
        if !named.isEmpty { return named }
        if schema.count == 1 { return Array(schema.keys) }
        if let selected, schema[selected] != nil, !words.isDisjoint(with: ["this", "it", "here", "these"]) {
            return [selected]
        }
        return []
    }
}

struct DesignDraft {
    var plan: DesignPlan
    var schema: DesignSchema

    // A repeat is safe only when the current definition agrees with the edit.
    @discardableResult
    mutating func append(_ edit: SchemaChange, request: String) async throws -> Bool {
        try Task.checkCancellation()
        let entity = schema[edit.entity]
        let field = entity?.properties?[edit.field]
        let target = DesignTarget(request)
        switch edit.kind {
        case "addEntity" where entity?.label == edit.label: return false
        case "addField" where field != nil:
            let options = edit.options.components(separatedBy: ",").map { $0.trimmingCharacters(in: .whitespaces) }
            if field?.label == edit.label && field?.type == edit.type &&
                (edit.type != "enum" || field?.values == options) { return false }
        case "labelField" where field?.label == edit.label: return false
        case "removeEntity", "removeField":
            let whole = edit.kind == "removeEntity"
            let key = whole ? edit.entity : edit.field
            let label = whole ? entity?.label : field?.label
            guard target.removing, target.mentions(key, label: label, plural: whole ? entity?.plural : nil) else {
                throw DesignQuestion(message: "Name the item you want to remove explicitly.")
            }
            if (whole ? entity == nil : field == nil), plan.changes.contains(where: {
                $0.kind == edit.kind && $0.entity == edit.entity && (whole || $0.field == edit.field)
            }) { return false }
        default: break
        }
        var next = plan
        next.changes.append(edit)
        let revised = try await next.validate()
        try Task.checkCancellation()
        schema = revised
        plan = next
        return true
    }

    @MainActor func batch(_ request: String, generate: (String) async throws -> [SchemaChange],
                          report: (String, DesignDraft) -> Void) async throws -> DesignDraft {
        let shape = schema.keys.sorted().map { key in
            let fields = schema[key]?.properties ?? [:]
            return key + ": " + fields.keys.sorted().map { $0 + " " + (fields[$0]?.type ?? "") }.joined(separator: ", ")
        }.joined(separator: "\n")
        let prompt = "Existing schema (empty means new app)\n\(shape)\nRequest\n\(request)"
        var feedback = ""
        for attempt in 1...3 {
            try Task.checkCancellation()
            report(attempt == 1 ? "Designing your app…" : "Correcting the proposal…", self)
            let edits = try await generate(prompt + feedback)
            var draft = self
            do {
                for edit in edits {
                    if try await draft.append(edit, request: request) { report("Checking changes…", draft) }
                }
                guard draft.plan.changes != plan.changes else { throw DesignQuestion(message: "No new changes were proposed.") }
                return draft
            } catch {
                try Task.checkCancellation()
                if attempt == 3 { throw error }
                let previous = String(decoding: try JSONEncoder().encode(edits), as: UTF8.self)
                feedback = "\nRejected changes: \(previous)\n\(error.localizedDescription)\nReturn a corrected complete plan."
            }
        }
        throw DesignQuestion(message: "Try a smaller change.")
    }
}

#if canImport(FoundationModels)
@available(macOS 26, iOS 26, *)
@Generable private struct ExistingDecision {
    @Guide(.anyOf(["keep", "relabel", "remove"]))
    var action: String
    @Guide(description: "Exact new display text for relabel, empty otherwise")
    var label: String
}

@available(macOS 26, iOS 26, *)
@Generable private struct FieldKeys {
    @Guide(description: "Only explicitly requested new field keys in lowercase snake_case", .count(0...10))
    var keys: [String]
}

@available(macOS 26, iOS 26, *)
@Generable private struct FieldKind {
    @Guide(.anyOf(["string", "integer", "date", "boolean", "enum", "image", "file", "decimal", "datetime", "url", "email", "tags", "textarea", "markdown", "rrule"]))
    var type: String
}

@available(macOS 26, iOS 26, *)
@Generable private struct ChoiceKeys {
    @Guide(description: "The ordered choice keys in the request, lowercase snake_case", .count(2...12))
    var values: [String]
}

@available(macOS 26, iOS 26, *)
@Generable private struct LinkChoice {
    @Guide(description: "Existing key of the entity with the picker")
    var source: String
    @Guide(description: "Existing key of the record chosen in that picker")
    var target: String
    @Guide(description: "True only if each source may select multiple targets")
    var many: Bool
}

@available(macOS 26, iOS 26, *)
@Generable private struct OwnerChoice {
    @Guide(description: "One existing record key or empty when uncertain")
    var key: String
}

@available(macOS 26, iOS 26, *)
@MainActor
struct DesignGuide {
    let report: (String, DesignDraft) -> Void

    // Each answer has a narrow output type. Validation feedback is local to this step.
    private func ask<T: Generable, Answer>(_ prompt: String, decode: (T) throws -> Answer) async throws -> Answer {
        var feedback = ""
        for index in 0..<3 {
            try Task.checkCancellation()
            let session = LanguageModelSession(model: .default, instructions: FocusedPrompts.instructions)
            let answer = try await session.respond(to: prompt + feedback, generating: T.self).content
            try Task.checkCancellation()
            do { return try decode(answer) }
            catch {
                if index == 2 { throw error }
                feedback = "\nRejected: \(answer.generatedContent.jsonString)\n\(error.localizedDescription)\nCorrect this step."
            }
        }
        throw DesignQuestion(message: "Try describing the field differently.")
    }

    func suggest(_ request: String, draft: DesignDraft, scope: DesignScope, selected: String?) async throws -> DesignDraft {
        try DesignAssistant.checkAvailability()
        let intent = DesignTarget(request)
        if intent.requestsLink {
            var candidate = draft
            if draft.schema.isEmpty {
                let setup = request + "\nCreate the entity types and scalar fields only. Links are handled separately. Never represent a related record as a field."
                candidate = try await draft.batch(setup, generate: DesignAssistant.generate, report: report)
            }
            return try await link(intent, draft: candidate, scope: scope)
        }
        guard let owners = intent.resolve(draft.schema, scope: scope, selected: selected) else {
            return try await draft.batch(request, generate: DesignAssistant.generate, report: report)
        }
        guard !owners.isEmpty else {
            report("Finding the record type…", draft)
            let keys = draft.schema.keys.sorted()
            let prompt = "Which record type does this change? Choose only from \(keys), or empty if uncertain.\n\(request)"
            let choice = try await ask(prompt) { (answer: OwnerChoice) in answer.key }
            let hint = draft.schema[choice].map { "Did you mean \($0.label ?? choice)?" } ?? "Which entity should change?"
            throw DesignQuestion(message: hint + " Choose the target below or select App structure for a new entity.")
        }
        var candidate = draft
        let prompts = FocusedPrompts(request: request)
        for owner in owners {
            let context = owners.count == 1 ? request : prompts.excerpt(for: owner, owners: Set(owners))
            try await fields(owner, context: context, draft: &candidate)
        }
        guard candidate.plan.changes != draft.plan.changes else {
            throw DesignQuestion(message: "No changes found. Name a field to relabel or remove, or ask to add one.")
        }
        return candidate
    }

    private func link(_ intent: DesignTarget, draft: DesignDraft, scope: DesignScope) async throws -> DesignDraft {
        let schema = draft.schema
        var keys = schema.keys.sorted().filter { intent.mentions($0, label: schema[$0]?.label, plural: schema[$0]?.plural) }
        var context = ""
        if case .entity(let key) = scope, schema[key] != nil {
            if !keys.contains(key) { keys.append(key) }
            context = "Selected entity is \(key)."
        }
        guard keys.count == 2 else {
            throw DesignQuestion(message: "Name two existing entities, for example “Link each book to one author”. Add missing entities first.")
        }
        report("Choosing the relationship…", draft)
        let prompt = """
            Define one relationship using both keys \(keys). \(context)
            Each task belongs to one project → source task, target project, many false.
            Each book links to multiple authors → source book, target author, many true.
            A project has many tasks and each task has one project → source task, target project, many false.
            Use exact keys. Request: \(intent.request)
            """
        let edit: SchemaChange
        if let explicit = intent.explicitLink(keys: keys, schema: schema) {
            edit = explicit
        } else {
            edit = try await ask(prompt) { (answer: LinkChoice) in
                guard Set([answer.source, answer.target]) == Set(keys) else {
                    throw DesignQuestion(message: "Use both keys \(keys) exactly once.")
                }
                return SchemaChange.link(from: answer.source, to: answer.target, many: answer.many, schema: schema)
            }
        }
        if let relation = edit.relation, let owner = schema[edit.entity],
           owner.relationships.contains(where: { $0.targets?.contains(relation.target) == true }) {
            throw DesignQuestion(message: "These entities are already linked. Use Add relationship for a distinct role.")
        }
        var candidate = draft
        try await candidate.append(edit, request: intent.request)
        return candidate
    }

    private func fields(_ entity: String, context: String, draft: inout DesignDraft) async throws {
        let prompts = FocusedPrompts(request: context)
        let target = DesignTarget(context)
        let properties = draft.schema[entity]?.properties ?? [:]
        let keys = properties.keys.sorted()
        for key in keys where target.mentions(key, label: properties[key]?.label) {
            let clause = prompts.detail(key, in: context)
            report("Checking \(entity).\(key)…", draft)
            let change: SchemaChange? = try await ask("""
                Decide only what happens to the existing field \(entity).\(key). The key stays fixed.
                "Show car.make as Brand" -> {"action":"relabel","label":"Brand"}
                "Change the label of pet.name to Pet Name" -> {"action":"relabel","label":"Pet Name"}
                "Keep pet.name unchanged" -> {"action":"keep","label":""}
                "Delete pet.age" -> {"action":"remove","label":""}
                User excerpt: \(clause)
                """) { (answer: ExistingDecision) in
                    switch answer.action {
                    case "relabel":
                        guard !answer.label.isEmpty, clause.contains(answer.label) else {
                            throw DesignQuestion(message: "Copy the new display text exactly from the excerpt.")
                        }
                        return SchemaChange(kind: "labelField", entity: entity, field: key, label: answer.label)
                    case "remove":
                        guard DesignTarget(clause).removing else { throw DesignQuestion(message: "Removal was not requested.") }
                        return SchemaChange(kind: "removeField", entity: entity, field: key)
                    default: return nil
                    }
                }
            if let change {
                try await draft.append(change, request: context)
                report("Checking changes…", draft)
            }
        }

        let sentences = context.replacingOccurrences(of: ". ", with: "\n").components(separatedBy: "\n")
        let requests = sentences.compactMap { sentence -> String? in
            guard let start = sentence.range(of: #"(?i)\b(add|include|introduce|create)\b"#, options: .regularExpression)
            else { return nil }
            return String(sentence[start.lowerBound...])
        }
        guard !requests.isEmpty else { return }
        report("Finding new fields for \(entity)…", draft)
        let addition = requests.joined(separator: ". ")
        let names = try await ask("""
            Extract only new fields being added to \(entity). A display name for an existing key is not a new field.
            "Relabel car.paint to Color. Add seats (integer)." -> {"keys":["seats"]}
            "Show car.make as Brand" -> {"keys":[]}
            "Add address (text) and phone (text)" -> {"keys":["address","phone"]}
            Existing keys: \(keys)
            User excerpt: \(addition)
            """) { (answer: FieldKeys) in
                guard !answer.keys.isEmpty, answer.keys.allSatisfy({ key in
                    DesignTarget(addition).namesField(key)
                }) else { throw DesignQuestion(message: "Return only the requested keys. Exclude type words such as date and integer.") }
                return answer.keys
            }
        for key in names {
            report("Choosing a type for \(key)…", draft)
            let detail = prompts.detail(key, in: addition)
            let question = prompts.type(key, detail: detail)
            let type = try await fieldType(question, detail: detail, key: key)
            var options = ""
            if type == "enum" {
                options = try await ask(prompts.options(detail)) { (answer: ChoiceKeys) in
                    guard Set(answer.values).count == answer.values.count, answer.values.allSatisfy({
                        $0.range(of: "^[a-z][a-z0-9_]{0,39}$", options: .regularExpression) != nil
                    }) else { throw DesignQuestion(message: "Use distinct lowercase choice keys.") }
                    return answer.values.joined(separator: ",")
                }
            }
            let edit = SchemaChange(kind: "addField", entity: entity, field: key,
                                    label: key.replacingOccurrences(of: "_", with: " ").capitalized,
                                    type: type, options: options)
            try await draft.append(edit, request: context)
            report("Checking changes…", draft)
        }
    }

    private func fieldType(_ prompt: String, detail: String, key: String) async throws -> String {
        let words = DesignTarget(detail).words
        func sample() async throws -> String { try await ask(prompt) { (answer: FieldKind) in answer.type } }
        let first = try await sample()
        if words.contains(first) || (first == "enum" && words.contains("choice")) ||
            (first == "string" && words.contains("text")) { return first }
        let second = try await sample()
        if first == second { return first }
        let third = try await sample()
        guard third == first || third == second else {
            throw DesignQuestion(message: "Specify a type for \(key), such as image, text, decimal, date or choice.")
        }
        return third
    }
}
#endif
#endif
