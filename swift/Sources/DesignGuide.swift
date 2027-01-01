#if PERSONAL
import Foundation
#if canImport(FoundationModels)
import FoundationModels
#endif

enum DesignScope: Hashable {
    case automatic, structure, entity(String), configuration([String])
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

    func capture(_ pattern: String) -> String? {
        guard let regex = try? NSRegularExpression(pattern: pattern, options: [.caseInsensitive]),
              let match = regex.firstMatch(in: request, range: NSRange(request.startIndex..., in: request)),
              let range = Range(match.range(at: 1), in: request) else { return nil }
        return String(request[range])
    }

    var limits: [(String, Int)] {
        let expressions = [
            ("min", #"\b(?:min(?:imum)?|at least)\s*(?:of |is |: )?(-?\d+)\b"#),
            ("max", #"\b(?:max(?:imum)?|at most)\s*(?:of |is |: )?(-?\d+)\b"#),
            ("scale", #"\b(\d+) decimal places\b"#)
        ]
        return expressions.compactMap { key, pattern in
            guard let text = capture(pattern), let value = Int(text) else { return nil }
            return (key, value)
        }
    }

    var explicitTitle: String? {
        capture(#"\b(?:called|named|titled)\s+["“‘']?([\w -]+?)(?=["”’'.,!?]|\s+(?:for|using|on|with|by|grouped|from|showing|in)\b|$)"#)
    }

    func namesField(_ key: String) -> Bool {
        guard key.range(of: "^[a-z][a-z0-9_]{0,39}$", options: .regularExpression) != nil else { return false }
        let name = key.replacingOccurrences(of: "_", with: " ")
        guard mentions(key) || mentions(name) else { return false }
        if ["date", "text", "string", "boolean", "integer", "choice", "enum", "field", "file", "image", "decimal", "markdown", "datetime", "required", "unique", "optional", "url", "email", "picture", "checkbox", "time"].contains(key) {
            let explicit = #"(?i)\b(?:called|named|field)\s+"# + key + #"\b|\b"# + key + #"\s*\("#
            return request.range(of: explicit, options: .regularExpression) != nil
        }
        return true
    }

    // Keep exclusions out of both owner resolution and the model's field prompts.
    // If a negative instruction can't be separated, ask instead of guessing.
    func editRequest(schema: DesignSchema = [:], scope: DesignScope = .automatic) throws -> String {
        let separator = #"(?i)(?:[.;]\s+|\s+(?=without (?:touching|changing|modifying)\b)|,\s*(?=(?:never|not|except|leave|keep)\b)|\s+but\s+|\s+and\s+(?=(?:never|do not|don['’]t|leave|keep)\b))"#
        let parts = request.replacingOccurrences(of: separator, with: "\n", options: .regularExpression)
            .components(separatedBy: "\n")
        var kept: [String] = []
        var exclusions: [DesignTarget] = []
        var bodyReference = false
        for part in parts {
            let text = part.trimmingCharacters(in: .whitespacesAndNewlines)
            let intent = DesignTarget(text)
            if text.range(of: #"(?i)^(?:please\s+)?(?:do not|don['’]t|never|not|except|keep|leave|without (?:touching|changing|modifying))\b"#, options: .regularExpression) != nil {
                exclusions.append(intent)
                bodyReference = intent.words.contains("body")
                continue
            }
            if text.range(of: #"(?i)\b(?:never|without|don['’]t|not|except)\b"#, options: .regularExpression) != nil,
               intent.removing || intent.words.contains("body") {
                throw DesignQuestion(message: "Specify only the field or notes section you want to change.")
            }
            if bodyReference, text.range(of: #"(?i)^(?:enable|disable|hide|show) it\b"#, options: .regularExpression) != nil {
                kept.append(text.replacingOccurrences(of: #"(?i)^(\w+) it\b"#, with: "$1 body", options: .regularExpression))
            } else if !text.isEmpty { kept.append(text) }
            bodyReference = false
        }
        guard !exclusions.isEmpty else { return request }
        guard !kept.isEmpty else { throw DesignQuestion(message: "No changes requested.") }
        let positive = DesignTarget(kept.joined(separator: ". "))
        if positive.removing || positive.bodyToggle == false {
            // A selected entity or a single-entity fallback must not undo an exclusion.
            let owners = positive.resolve(schema, scope: scope, selected: nil) ?? Array(schema.keys)
            for key in owners where exclusions.contains(where: {
                $0.mentions(key, label: schema[key]?.label, plural: schema[key]?.plural)
            }) {
                throw DesignQuestion(message: "Specify one change at a time for " + key + ".")
            }
        }
        return positive.request
    }

    var fieldAddition: String? {
        let start = request.range(of: #"(?i)\b(?:add|include|introduce|create|give|needs?|put|let me mark)\b"#, options: .regularExpression)
        guard let start else { return nil }
        return String(request[start.lowerBound...])
    }

    var namedField: String? {
        // "date and time" names a single type, not two fields.
        let text = request.replacingOccurrences(of: "date and time", with: "datetime", options: .caseInsensitive)
        guard !text.lowercased().contains(" and "), !text.contains(","), !text.contains(". "), !text.contains(";") else { return nil }
        return capture(#"\b(?:called|named|under the key)\s+["‘“']?([a-z][a-z0-9_]*)(?=["’”'.,!?]|\s+(?:to|for|on|in|with)\b|$)"#)?.lowercased()
    }

    // Recover an omitted field only for a single, explicitly named property.
    var creationField: String? {
        guard let range = request.range(of: #"\bwith\s+"#, options: [.regularExpression, .caseInsensitive]) else { return nil }
        let clause = DesignTarget(String(request[range.upperBound...]))
        guard let key = clause.namedField, key != "title", key != "body",
              !clause.words.isDisjoint(with: ["field", "text", "string", "date", "datetime", "integer", "number",
                                             "decimal", "file", "image", "boolean", "email", "url", "tags", "markdown"]) else { return nil }
        return "Add " + clause.request
    }

    var bodyToggle: Bool? {
        guard words.contains("body") || words.isSuperset(of: ["notes", "section"]) else { return nil }
        let body = #"(?:the\s+)?(?:(?:markdown\s+)?body|notes\s+section)\b"#
        func matches(_ pattern: String) -> Bool {
            request.range(of: pattern, options: [.regularExpression, .caseInsensitive]) != nil
        }
        if matches(#"\b(?:disable|hide|remove|turn off|switch off)\s+"# + body)
            || matches(#"\bbody\s+off\b"#) { return false }
        if matches(#"\b(?:enable|show|turn on|switch on)\s+"# + body)
            || matches(#"\b(?:switch|turn)\s+"# + body + #"\s+on\b|\bbody\s+on[.!?]?$"#) { return true }
        return nil
    }

    var removing: Bool { !words.isDisjoint(with: ["remove", "delete", "drop"]) }

    var requestsLink: Bool {
        guard !removing, request.range(of: #"(?i)\b(?:field|called|named)\s+(?:link|relation|relationship)\b"#,
                                      options: .regularExpression) == nil else { return false }
        let text = request.lowercased()
        return !words.isDisjoint(with: ["relationship", "relationships", "relation", "relations", "linked", "connect"])
            || (!words.isDisjoint(with: ["link", "links"]) && !words.contains("field"))
            || ["belongs to", "belong to", "has many", "one-to-many", "many-to-many", "associated with", "point to", "points to", "can reference"].contains { text.contains($0) }
    }

    // Explicit quantities override guesses from the model, including reversed endpoints.
    func explicitLink(keys: [String], schema: DesignSchema) -> SchemaChange? {
        guard keys.count == 2 else { return nil }
        for target in keys {
            let names = [target, schema[target]?.label, schema[target]?.plural].compactMap { $0 }
            for name in names {
                let suffix = NSRegularExpression.escapedPattern(for: name) + #"\b"#
                for quantity in ["one", "a", "an", "a single", "exactly one", "many", "multiple", "several"] {
                    if request.range(of: #"\b(?:to|associated with|reference)\s+"# + quantity + #"\s+"# + suffix,
                                     options: [.regularExpression, .caseInsensitive]) != nil {
                        return .link(from: keys[0] == target ? keys[1] : keys[0], to: target,
                                     many: ["many", "multiple", "several"].contains(quantity), schema: schema)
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

struct DesignFeature: Codable, Sendable, Identifiable {
    let path: [String]
    let title, group, shape, fields, example: String
    let keys: [String]
    var templates: [String: String]? = nil
    var id: String { path.joined(separator: ".") }
}

struct DesignDraft {
    var plan: DesignPlan
    var schema: DesignSchema
    var features: [DesignFeature] = []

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
    @Guide(.anyOf(["string", "integer", "date", "boolean", "enum", "image", "file", "decimal", "datetime", "url", "email", "tags", "textarea", "markdown", "rrule", "currency", "rows", "choices", "external_ref"]))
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
@Generable private struct ViewIntent {
    @Guide(description: "Short view title. Preserve the requested spelling.")
    var title: String
    @Guide(description: "One existing entity key")
    var entity: String
    @Guide(description: "Existing property keys to use, in order. For a board the grouping field, for a calendar the date, for a Gantt the start and end.", .count(0...12))
    var fields: [String]
    @Guide(description: "For a dashboard, existing list key. For Gantt, existing relationship key. Otherwise empty.")
    var source: String
}

@available(macOS 26, iOS 26, *)
extension DesignGuide {
    private func view(_ feature: DesignFeature, request: String, names: String, draft: DesignDraft) async throws -> DesignDraft {
        let kind = feature.path[1]
        let intent = DesignTarget(request)
        let owners = draft.schema.keys.filter { intent.mentions($0, label: draft.schema[$0]?.label, plural: draft.schema[$0]?.plural) }
        let lists = draft.features.first { $0.id == "app.lists" }?.keys ?? []
        let links = draft.features.first { $0.id == "schema.relations" }?.keys ?? []
        report("Choosing fields for \(feature.title)…", draft)
        let patch: SchemaChange.Setting = try await ask("""
            Add a view to an app. Copy entity and field identifiers exactly. Never add a new identifier for a field.
            Use the exact name following called or named. Preserve capitalization.
            Available entities and fields: \(names.prefix(1800))
            Lists: \(lists.prefix(40)). Relationships: \(links.prefix(40)).
            Kind: \(kind). Request: \(request)
            """) { (answer: ViewIntent) in
            let entity = owners.count == 1 ? owners[0] : answer.entity
            guard let props = draft.schema[entity]?.properties else { throw DesignQuestion(message: "Choose an existing entity.") }
            let title = (intent.explicitTitle ?? answer.title).trimmingCharacters(in: .whitespacesAndNewlines)
            guard request.localizedCaseInsensitiveContains(title) || title.lowercased() == feature.title.lowercased() else {
                throw DesignQuestion(message: "Use a view title from the request.")
            }
            let key = title.lowercased().replacingOccurrences(of: "[^a-z0-9]+", with: "_", options: .regularExpression)
                .trimmingCharacters(in: CharacterSet(charactersIn: "_"))
            guard !key.isEmpty, !feature.keys.contains(key) else { throw DesignQuestion(message: "Give the new view a unique name.") }
            var values: [String: Any] = ["label": title, "entity": entity]
            let keys = props.keys.filter { intent.mentions($0, label: props[$0]?.label) }
            switch kind {
            case "lists":
                values["columns"] = answer.fields
            case "kanbans", "calendars":
                let options = props.keys.filter { k in
                    kind == "kanbans" ? props[k]?.values?.isEmpty == false : ["date","datetime"].contains(props[k]?.type ?? "")
                }
                let stated = keys.filter { options.contains($0) }
                let choice = stated.count == 1 ? stated.first : (options.count == 1 ? options.first : answer.fields.first)
                guard let choice, options.contains(choice) else { throw DesignQuestion(message: "Specify a compatible property.") }
                values[kind == "kanbans" ? "column" : "date"] = choice
            case "gantts":
                guard answer.fields.count == 2, links.contains(answer.source) else {
                    throw DesignQuestion(message: "Specify start, end and a hierarchy relationship.")
                }
                values["start"] = answer.fields[0]
                values["end"] = answer.fields[1]
                values["hierarchy"] = answer.source
            default:
                guard lists.contains(answer.source) else { throw DesignQuestion(message: "Specify a list to count.") }
                values["list"] = answer.source
            }
            let data = try JSONSerialization.data(withJSONObject: values, options: [.sortedKeys])
            return SchemaChange.Setting(path: feature.path + [key], operation: "view",
                value: String(decoding: data, as: UTF8.self), navigate: intent.words.contains("hidden") ? nil : true)
        }
        var result = draft
        try await result.append(SchemaChange(kind: "configure", entity: "", setting: patch), request: request)
        return result
    }
}

@available(macOS 26, iOS 26, *)
@Generable private struct ConfigInstruction {
    @Guide(description: "add a key, append to a list, set an option, or remove a named item", .anyOf(["add","append","set","remove"]))
    var operation: String
    @Guide(description: "Only the relative keys below the selected section. No slash, root or section name. Empty to append here.", .count(0...8))
    var keys: [String]
    @Guide(description: "One compact YAML value, without Markdown fences. Empty for removal.")
    var value: String
}

@available(macOS 26, iOS 26, *)
@Generable private struct ScreenPlan {
    @Guide(description: "Copy exact view identifiers including kind: prefix, in user order", .count(1...8))
    var views: [String]
}

@available(macOS 26, iOS 26, *)
@Generable private struct WorkflowPlan {
    var entity: String
    var field: String
    @Guide(description: "All stage values in order, copying exact choice keys", .count(2...12))
    var stages: [String]
}

@available(macOS 26, iOS 26, *)
@Generable private struct TriggerPlan {
    var entity: String
    var field: String
    var becomes: String
    var target: String
    var value: String
}

@available(macOS 26, iOS 26, *)
extension DesignGuide {
    private func tool(_ feature: DesignFeature, request: String, draft: DesignDraft) async throws -> DesignDraft {
        let intent = DesignTarget(request)
        guard let label = intent.explicitTitle, !intent.removing else {
            throw DesignQuestion(message: "Give the new item a name using “called” followed by its title.")
        }
        let key = label.lowercased().replacingOccurrences(of: "[^a-z0-9]+", with: "_", options: .regularExpression)
            .trimmingCharacters(in: CharacterSet(charactersIn: "_"))
        guard key.range(of: "^[a-z][a-z0-9_]{0,39}$", options: .regularExpression) != nil else {
            throw DesignQuestion(message: "Use a short name starting with a letter.")
        }
        let fields = draft.schema.keys.sorted().map { entity in
            let props = draft.schema[entity]?.properties ?? [:]
            return entity + ": " + props.keys.sorted().map { key in
                key + (props[key]?.values.map { " [" + $0.joined(separator: ", ") + "]" } ?? "")
            }.joined(separator: ", ")
        }.joined(separator: "\n")
        let prompt = "Use existing keys only. Definitions:\n\(fields.prefix(1800))\nRequest: \(request)"
        report("Designing \(label)…", draft)
        func json(_ data: [String: Any]) throws -> String {
            String(decoding: try JSONSerialization.data(withJSONObject: data, options: [.sortedKeys]), as: UTF8.self)
        }
        var result = draft
        var edit = SchemaChange.Setting(path: feature.path + [key], operation: "add", value: "", suggested: true)
        var owner = ""
        switch feature.id {
        case "scripts.forms":
            let named = feature.keys.filter { key in
                intent.mentions(key, label: draft.schema[key]?.label, plural: draft.schema[key]?.plural)
            }
            let entity: String
            if named.count == 1, let key = named.first {
                entity = key
            } else {
                guard !named.isEmpty else { throw DesignQuestion(message: "Name the entity to capture.") }
                entity = try await ask("Which named entity does the form create? Choose from \(named).\n" + prompt) { (a: OwnerChoice) in
                    guard named.contains(a.key) else { throw DesignQuestion(message: "Name a single entity to capture.") }
                    return a.key
                }
            }
            guard let source = feature.templates?[entity] else {
                throw DesignQuestion(message: "Choose an entity with a form template.")
            }
            owner = entity
            edit.path = ["scripts", key + ".lua"]
            edit.value = source
        case "sail.screens", "sail.groups":
            let screen = feature.id == "sail.screens"
            let steps = intent.words.contains("steps")
            let tabbed = screen && (steps || !intent.words.isDisjoint(with: ["tabs", "tabbed"]))
            let kinds = ["lists","kanbans","forms","dashboards","calendars","gantts","grids","documents"]
            let sources = draft.features.flatMap { f -> [String] in
                if screen && !tabbed && f.id == "sail.groups" { return f.keys.map { "group:" + $0 } }
                guard let kind = f.path.last, f.path.first == "app", kinds.contains(kind) else { return [] }
                return f.keys.map { String(kind.dropLast()) + ":" + $0 }
            }
            let views: [String] = try await ask("Choose views for a layout. Available identifiers: \(sources.prefix(80)). Request: \(request)") { (a: ScreenPlan) in
                guard a.views.allSatisfy({ sources.contains($0) && $0.split(separator: ":", maxSplits: 1).count == 2 }) else { throw DesignQuestion(message: "Choose only existing views with their prefixes.") }
                return a.views
            }
            let layout = views.enumerated().map { index, view -> [String: Any] in
                var area: [String: Any] = ["id": "area\(index+1)"]
                if view.hasPrefix("group:") { area["use"] = String(view.dropFirst(6)) } else { area["view"] = view }
                if views.count > 1 { area["span"] = ["expanded": 6, "wide": 6] }
                return area
            }
            if tabbed {
                let route = request.localizedCaseInsensitiveContains("after saving") &&
                    intent.words.isDisjoint(with: ["not","never","without","stay"])
                let tabs = views.enumerated().map { index, view -> [String: String] in
                    let pair = view.split(separator: ":", maxSplits: 1)
                    let kind = String(pair[0])
                    let source = String(pair[1])
                    var item = ["id": "tab\(index+1)", "label": source.replacingOccurrences(of: "_", with: " ").capitalized, kind: source]
                    if route, kind == "form", index + 1 < views.count { item["after_save"] = "tab\(index+2)" }
                    return item
                }
                edit.value = try json(["title":label, "mode":steps ? "steps" : "tabs", "tabs":tabs])
            } else if screen {
                edit.value = try json(["title":label, "layout":layout])
            } else {
                edit.value = String(decoding: try JSONSerialization.data(withJSONObject: layout, options: [.sortedKeys]), as: UTF8.self)
            }
        case "flows.flows":
            edit.operation = "compose"
            edit.value = try await ask("Select the subject, watched field and ordered values. Include the starting value.\n" + prompt) { (a: WorkflowPlan) in
                guard let f = draft.schema[a.entity]?.properties?[a.field],
                      a.stages.allSatisfy({ (f.values?.contains($0) ?? true) && intent.mentions($0, label: f.labels?[$0]) })
                else { throw DesignQuestion(message: "Use a real field and only the stated choice keys.") }
                return try json(["entity":a.entity, "label":label, "field":a.field, "stages":a.stages.joined(separator:",")])
            }
        case "flows.triggers":
            edit.operation = "compose"
            edit.value = try await ask("When field becomes a value, set target to value. Copy both literal values exactly.\n" + prompt) { (a: TriggerPlan) in
                guard let props = draft.schema[a.entity]?.properties, props[a.field] != nil, props[a.target] != nil,
                      a.field != a.target, request.contains(a.value), request.contains(a.becomes) else {
                    throw DesignQuestion(message: "Specify two different fields and both exact values.")
                }
                return try json(["entity":a.entity,"label":label,"field":a.field,"becomes":a.becomes,"target":a.target,"value":a.value])
            }
        default: throw DesignQuestion(message: "Choose a design tool.")
        }
        try await result.append(SchemaChange(kind: "configure", entity: owner, setting: edit), request: request)
        if feature.id == "sail.screens", intent.words.contains("menu"), intent.words.isDisjoint(with: ["no","without","hidden","not"]) {
            let item = SchemaChange.Setting(path: ["sail","menu"], operation: "append",
                value: try json(["screen": key, "label": label, "weight": "main"]), suggested: true)
            try await result.append(SchemaChange(kind: "configure", entity: "", setting: item), request: request)
        }
        return result
    }
}

@available(macOS 26, iOS 26, *)
extension DesignGuide {
    private func configure(_ path: [String], request: String, draft: DesignDraft) async throws -> DesignDraft {
        guard let feature = draft.features.first(where: { path.starts(with: $0.path) }) else {
            throw DesignQuestion(message: "Choose a configuration section.")
        }
        if path == feature.path, feature.id == "scripts.forms" ||
            (["sail.screens", "sail.groups", "flows.flows", "flows.triggers"].contains(feature.id)
                && DesignTarget(request).explicitTitle != nil && !DesignTarget(request).removing) {
            return try await tool(feature, request: request, draft: draft)
        }
        let names = draft.schema.keys.sorted().map { key in
            let props = draft.schema[key]?.properties ?? [:]
            return key + ": " + props.keys.sorted().map { field in
                field + " " + (props[field]?.type ?? "") + (props[field]?.values?.joined(separator: ",") ?? "")
            }.joined(separator: ", ")
        }.joined(separator: "\n")
        let words = DesignTarget(request).words
        if path.count == 2, path[0] == "app", ["lists","kanbans","calendars","gantts","dashboards"].contains(path[1]),
           !words.isDisjoint(with: ["create","new","make","add"]), words.isDisjoint(with: ["column","card","update","edit","change"]) {
            return try await view(feature, request: request, names: names, draft: draft)
        }
        let goal = path.joined(separator: " › ")
        let isDetail = path.count == 4 && path.starts(with: ["sail", "types"]) && path[3] == "detail"
        let guidance = isDetail ? """
        You are arranging the record detail for \(path[2]). Use operation set and an empty keys array.
        The value is a YAML sequence of mappings, one per field. Example:
        [{property: status, place: summary, edit: true}, {property: estimate, place: quick, edit: true},
         {property: cost, place: section, section: Finance, collapsed: true, hide_empty: true}]
        Use only actual short properties of \(path[2]), never title, body, images or relations.
        Keep up to three important fields near the title. Use quick below the text. Use section for named groups.
        Give all fields in a section the same collapsed flag. Only use place edit to hide a field if explicitly requested.
        """ : ""
        let prompt = """
        Propose one edit inside \(goal). Preserve keys, use exactly the requested names.
        Selected collection: \(feature.title), shape at section root: \(feature.shape).
        Existing names: \(feature.keys.prefix(60).joined(separator: ", ")).
        Available definitions: \(names.prefix(1800)).
        Options: \(feature.fields). A suffix # means integer, ? boolean, + YAML, @ reference. Omit suffixes in output.
        Value example: \(feature.example)
        For a new named view use add with keys containing just its new lowercase key. Copy the example shape, using actual field names.
        For lists of items use append with no keys. For an existing setting use set with the relative path to that option.
        If already focused on an option, use set with no keys. Never output scripts, commands, secrets, or file paths.
        \(guidance)
        User: \(request)
        """
        var correction = ""
        for attempt in 1...3 {
            try Task.checkCancellation()
            report(attempt == 1 ? "Designing \(feature.title)…" : "Repairing \(feature.title)…", draft)
            let session = LanguageModelSession(model: .default)
            let result = try await session.respond(to: prompt + correction, generating: ConfigInstruction.self).content
            do {
                var keys = result.keys
                if keys.starts(with: path) { keys.removeFirst(path.count) }
                if isDetail && (!keys.isEmpty || result.operation != "set") {
                    throw DesignQuestion(message: "Set the ordered detail layout with no extra keys.")
                }
                if path.count == 2, keys.first == path.last { keys.removeFirst() }
                let destination = path + keys
                guard keys.allSatisfy({ !$0.isEmpty && !$0.contains("/") && $0 != ".." }) else {
                    throw DesignQuestion(message: "Use individual relative keys.")
                }
                let intent = DesignTarget(request)
                if result.operation == "remove" {
                    guard intent.removing, destination.count > 2, let key = destination.last, intent.mentions(key) else {
                        throw DesignQuestion(message: "Name the exact item to remove.")
                    }
                }
                if result.operation == "set", path.count == 2, feature.shape == "map", keys.count < 2 {
                    throw DesignQuestion(message: "Edit one named option or add a new definition.")
                }
                let view = ["lists","kanbans","calendars","gantts","dashboards","grids","sankeys","pages","documents"].contains(feature.path[1])
                let navigate = view && result.operation == "add" && destination.count == 3 && !intent.words.contains("hidden")
                let patch = SchemaChange.Setting(path: destination, operation: result.operation,
                                                 value: result.value, suggested: true, navigate: navigate ? true : nil)
                var revised = draft
                try await revised.append(SchemaChange(kind: "configure", entity: "", setting: patch), request: request)
                report("Review \(feature.title)…", revised)
                return revised
            } catch {
                if attempt == 3 { throw error }
                correction = "\nRejected: \(result.generatedContent.jsonString.prefix(1000))\n\(error.localizedDescription.prefix(550))\nCorrect only this edit."
            }
        }
        throw DesignQuestion(message: "Choose a more specific setting.")
    }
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
        if case .configuration(let path) = scope {
            return try await configure(path, request: request, draft: draft)
        }
        let words = DesignTarget(request).words
        if scope == .automatic, !words.isDisjoint(with: ["create","new","add","build","make"]) {
            let tools = [("lua","scripts.forms"),("workflow","flows.flows"),("trigger","flows.triggers"),
                         ("screen","sail.screens"),("layout","sail.screens"),("tabs","sail.screens"),("steps","sail.screens")]
            if let id = tools.first(where: { words.contains($0.0) })?.1,
               let feature = draft.features.first(where: { $0.id == id }),
               words.contains("lua") || DesignTarget(request).explicitTitle != nil {
                return try await tool(feature, request: request, draft: draft)
            }
        }
        // A notes section is distinct from a user-defined field called Notes.
        let normalized = DesignTarget(request).bodyToggle == nil ? request :
            request.replacingOccurrences(of: #"(?i)\bnotes\s+section\b"#, with: "body", options: .regularExpression)
        let request = try DesignTarget(normalized).editRequest(schema: draft.schema, scope: scope)
        let intent = DesignTarget(request)
        if scope == .automatic, let feature = draft.features.first(where: { feature in
            let word = ["kanbans":"kanban", "calendars":"calendar", "gantts":"gantt",
                        "dashboards":"dashboard", "sankeys":"sankey", "grids":"grid"][feature.path.last ?? ""]
            return word.map { intent.words.contains($0) } ?? false
        }), !intent.words.contains("field") {
            return try await configure(feature.path, request: request, draft: draft)
        }
        if intent.requestsLink {
            var candidate = draft
            if draft.schema.isEmpty {
                let setup = request + "\nCreate the entity types and scalar fields only. Links are handled separately. Never represent a related record as a field."
                candidate = try await draft.batch(setup, generate: DesignAssistant.generate, report: report)
            }
            return try await link(intent, draft: candidate, scope: scope)
        }
        guard let owners = intent.resolve(draft.schema, scope: scope, selected: selected) else {
            var candidate = try await draft.batch(request, generate: DesignAssistant.generate, report: report)
            let changes = candidate.plan.changes.dropFirst(draft.plan.changes.count)
            if changes.count == 1, let created = changes.first, created.kind == "addEntity",
               let addition = intent.creationField {
                try await fields(created.entity, context: addition, draft: &candidate)
            }
            return candidate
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
        if let on = DesignTarget(context).bodyToggle {
            try await draft.append(SchemaChange(kind: "body", entity: entity, body: on), request: context)
            report("Updating the notes section…", draft)
        }
        let prompts = FocusedPrompts(request: context)
        let target = DesignTarget(context)
        let properties = draft.schema[entity]?.properties ?? [:]
        let keys = properties.keys.sorted()
        for key in keys where target.mentions(key, label: properties[key]?.label) {
            if !target.mentions(key), properties[key]?.label?.lowercased() == draft.schema[entity]?.label?.lowercased() { continue }
            let clause = prompts.detail(key, in: context)
            report("Checking \(entity).\(key)…", draft)
            let options = DesignTarget(clause)
            let words = options.words
            if !words.isDisjoint(with: ["required", "mandatory", "optional", "unique"]) || !options.limits.isEmpty {
                for (property, value) in options.limits {
                    let patch = SchemaChange.Setting(path: ["schema", "entities", entity, "properties", key, property],
                                                     operation: "set", value: String(value), suggested: true)
                    try await draft.append(SchemaChange(kind: "configure", entity: "", setting: patch), request: context)
                }
                for (property, enabled) in [("required", !words.contains("optional")), ("unique", true)] {
                    if property == "unique" && !words.contains("unique") { continue }
                    if property == "required" && words.isDisjoint(with: ["required", "mandatory", "optional"]) { continue }
                    let patch = SchemaChange.Setting(path: ["schema", "entities", entity, "properties", key, property],
                                                     operation: "set", value: String(enabled), suggested: true)
                    try await draft.append(SchemaChange(kind: "configure", entity: "", setting: patch), request: context)
                }
                if words.isDisjoint(with: ["rename", "relabel", "label", "show"]) { continue }
            }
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
        let requests = sentences.compactMap { DesignTarget($0).fieldAddition }
        guard !requests.isEmpty else { return }
        report("Finding new fields for \(entity)…", draft)
        let addition = requests.joined(separator: ". ")
        let names: [String]
        if let key = DesignTarget(addition).namedField {
            names = [key.lowercased()]
        } else {
            names = try await ask("""
            Copy the field identifier from the request. Do not copy the record name or a type as another field.
            "Mark a room as booked with a checkbox" -> {"keys":["booked"]}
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
        }
        for key in names {
            report("Choosing a type for \(key)…", draft)
            let detail = prompts.detail(key, in: addition)
            let question = prompts.type(key, detail: detail)
            let type: String
            if let custom = draft.features.first(where: { $0.id == "schema.types" })?.keys.first(where: { name in
                name != key && DesignTarget(detail).mentions(name)
            }) { type = custom }
            else { type = try await fieldType(question, detail: detail, key: key) }
            var options = ""
            if type == "currency" {
                guard let code = detail.components(separatedBy: CharacterSet.letters.inverted).first(where: {
                    $0.range(of: "^[A-Z]{3}$", options: .regularExpression) != nil
                }) else { throw DesignQuestion(message: "Specify a currency code such as EUR.") }
                options = code
            } else if type == "external_ref" {
                guard let system = DesignTarget(detail).capture(#"\bsystem (?:called )?([a-z][a-z0-9_]*)"#) else {
                    throw DesignQuestion(message: "Specify a system key, for example system crm.")
                }
                options = system.lowercased()
            } else if type == "rows" {
                let pattern = #"[a-z][a-z0-9_]*:(?:string|decimal|integer|date|datetime|boolean)\b"#
                let regex = try NSRegularExpression(pattern: pattern)
                options = regex.matches(in: detail, range: NSRange(detail.startIndex..., in: detail))
                    .map { (detail as NSString).substring(with: $0.range) }.joined(separator: ",")
                if options.isEmpty { throw DesignQuestion(message: "Specify columns such as item:string, quantity:integer.") }
            } else if type == "enum" || type == "choices" {
                options = try await ask(prompts.options(detail)) { (answer: ChoiceKeys) in
                    guard Set(answer.values).count == answer.values.count, answer.values.allSatisfy({
                        $0.range(of: "^[a-z][a-z0-9_]{0,39}$", options: .regularExpression) != nil
                    }) else { throw DesignQuestion(message: "Use distinct lowercase choice keys.") }
                    return answer.values.joined(separator: ",")
                }
            }
            var edit = SchemaChange(kind: "addField", entity: entity, field: key,
                                    label: key.replacingOccurrences(of: "_", with: " ").capitalized,
                                    type: type, options: options)
            let clause = addition.components(separatedBy: " and ").first { DesignTarget($0).mentions(key) } ?? detail
            let flags = DesignTarget(clause).words
            let required = !flags.isDisjoint(with: ["required", "mandatory"]) && flags.isDisjoint(with: ["optional", "not"])
            let bounds = Dictionary(uniqueKeysWithValues: DesignTarget(clause).limits)
            if required || flags.contains("unique") || !bounds.isEmpty {
                edit.rules = .init(required: required, unique: flags.contains("unique"),
                                   min: bounds["min"], max: bounds["max"], scale: bounds["scale"])
            }
            try await draft.append(edit, request: context)
            report("Checking changes…", draft)
        }
    }

    private func fieldType(_ prompt: String, detail: String, key: String) async throws -> String {
        let words = DesignTarget(detail).words
        if detail.localizedCaseInsensitiveContains("formatted text") { return "markdown" }
        if detail.localizedCaseInsensitiveContains("date and time") { return "datetime" }
        if words.contains("checkbox") && key != "checkbox" { return "boolean" }
        if words.contains("picture") && key != "picture" { return "image" }
        if words.contains("currency") { return "currency" }
        if words.contains("rows") { return "rows" }
        if words.contains("external_ref") || words.isSuperset(of: ["external", "reference"]) { return "external_ref" }
        if words.contains("multiple") && !words.isDisjoint(with: ["choices", "choice"]) { return "choices" }
        let explicit = ["string","integer","boolean","date","datetime","decimal","file","image","email","url","tags","markdown","textarea","rrule"].filter { words.contains($0) && $0 != key }
        if explicit.count == 1 { return explicit[0] }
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
