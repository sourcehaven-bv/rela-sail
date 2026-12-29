import Foundation
import FoundationModels

#if FOCUSED
private let focused = true
#else
private let focused = false
#endif

@available(macOS 26, *)
@Generable
private struct EntityStep: Codable {
    @Guide(description: "Singular keys of entities to create or whose fields change. Exclude fields themselves.", .count(0...6))
    var targets: [String]
    @Guide(description: "Existing entity keys explicitly requested for deletion, otherwise empty", .count(0...6))
    var deletions: [String]
}

@available(macOS 26, *)
@Generable
private struct FieldAction: Codable {
    @Guide(description: "Exact field key, lowercase snake_case")
    var key: String
    @Guide(.anyOf(["add", "remove", "relabel"]))
    var action: String
    @Guide(description: "New display label for relabel, otherwise empty")
    var label: String
}

@available(macOS 26, *)
@Generable
private struct FieldStep: Codable {
    @Guide(.count(0...10))
    var fields: [FieldAction]
}

@available(macOS 26, *)
@Generable
private struct TypeStep: Codable {
    @Guide(.anyOf(["string", "integer", "date", "boolean", "enum"]))
    var type: String
}

@available(macOS 26, *)
@Generable
private struct OptionsStep: Codable {
    @Guide(description: "The ordered choice keys in the request, lowercase snake_case", .count(2...12))
    var values: [String]
}

func keyOK(_ key: String) -> Bool {
    key.range(of: "^[a-z][a-z0-9_]{0,39}$", options: .regularExpression) != nil
}

// One ballot per decision key. Missing a key votes for its omission.
private func majority(_ ballots: [Shape]) throws -> Shape {
    var result: Shape = [:]
    for key in Set(ballots.flatMap { $0.keys }) {
        let values = ballots.map { $0[key] }
        guard let winner = values.first(where: { value in values.filter { $0 == value }.count >= 2 })
        else { throw error("No majority for " + key) }
        result[key] = winner
    }
    return result
}

@available(macOS 26, *)
@MainActor func decide<T: Generable & Codable>(
    _ prompt: String, _ draws: Draws, _ trial: inout Attempt,
    ambiguous: (Shape) -> Bool, decode: (T) throws -> Shape
) async throws -> Shape {
    var ballots: [Shape] = []
    var feedback = ""
    var voting = trial.flow == "stageVote" || (trial.flow == "fieldVote" && T.self == FieldStep.self)
    for index in 0..<3 {
        let question = prompt + feedback
        let outputCount = trial.outputs.count
        if !feedback.isEmpty { trial.corrections += 1 }
        do {
            let response: T = try await draws.get(question, index, &trial) {
                let session = LanguageModelSession(model: .default, instructions:
                    focused ? FocusedPrompts.instructions : "You are one step of an app design wizard. Answer only this step. Preserve explicit names. Never invent unrelated changes.")
                return try await session.respond(to: question, generating: T.self).content
            }
            let ballot = try decode(response)
            if trial.flow == "adaptive" && ambiguous(ballot) { voting = true }
            if !voting { return ballot }
            ballots.append(ballot)
            feedback = ""
        } catch {
            trial.failures.append(error.localizedDescription)
            feedback = "\nCorrect this error: " + error.localizedDescription
            if focused && trial.outputs.count > outputCount, let previous = trial.outputs.last {
                feedback = "\nRejected answer: " + previous + feedback + "\nReturn a complete replacement for this step."
            }
        }
    }
    guard voting else { throw error("Step exhausted retries") }
    trial.votes += 1
    do {
        guard ballots.count >= 2 else { throw error("Insufficient valid votes") }
        return try majority(ballots)
    } catch {
        trial.splits += 1
        throw error
    }
}

@available(macOS 26, *)
@MainActor func wizard(_ request: String, _ source: String?, _ schema: DesignSchema,
                        _ draws: Draws, _ trial: inout Attempt) async throws -> DesignPlan {
    let words = Set(request.lowercased().split { !$0.isLetter && $0 != "_" }.map(String.init))
    let existing = schema.keys.sorted()
    let prefix = "Request: \(request)\n"
    let prompts = FocusedPrompts(request: request)
    let entities: Shape
    if trial.flow == "routed" {
        // This arm is limited to field edits on explicitly named existing entities.
        let owners = existing.filter { words.contains($0) }
        guard !owners.isEmpty else { throw error("Select a record type first") }
        entities = Dictionary(uniqueKeysWithValues: owners.map { ($0, "edit") })
    } else {
        entities = try await decide(focused ? prompts.entities(schema) : prefix + """
            Existing entity keys: \(existing). Identify only the entities the request changes.
            A field belongs to an entity and is never an entity itself. Include the owner of any field edits.
            Do not include an entity just because the user wants to keep it unchanged.
            """, draws, &trial, ambiguous: { ballot in
                ballot.keys.contains { !words.contains($0) } ||
                    existing.contains { words.contains($0) && ballot[$0] == nil } ||
                    ballot.values.contains("delete")
            }) { (answer: EntityStep) in
                var actions: Shape = [:]
                for key in answer.targets {
                    guard keyOK(key) else { throw error("Invalid entity key " + key) }
                    actions[key] = "edit"
                }
                for key in answer.deletions {
                    guard schema[key] != nil && actions[key] == nil else { throw error("Invalid entity deletion " + key) }
                    actions[key] = "delete"
                }
                guard !actions.isEmpty else { throw error("Specify an affected entity") }
                return actions
            }
    }
    var plan = DesignPlan(source: source)
    var current = schema
    for entity in entities.keys.sorted() where entities[entity] == "edit" {
        let new = current[entity] == nil
        if new {
            plan.changes.append(SchemaChange(kind: "addEntity", entity: entity, label: entity.capitalized))
            current = try await plan.validate()
        }
        let properties = current[entity]?.properties ?? [:]
        let context = prompts.excerpt(for: entity, owners: Set(existing).union(entities.keys))
        let fields = try await fieldActions(entity, properties, focused ? context : request, new, words, draws, &trial)
        for key in fields.keys.sorted() {
            let action = fields[key]!
            var edit: SchemaChange
            if action == "add" {
                let subject = prefix + "Only consider field \(key) of entity \(entity). "
                let detail = prompts.detail(key, in: context)
                let kind = try await decide(focused ? prompts.type(key, detail: detail) : subject + "Choose its type. Text means string, choice means enum.",
                    draws, &trial, ambiguous: { ballot in
                        let kind = ballot["type"] ?? ""
                        return !words.contains(kind) && !(kind == "string" && words.contains("text"))
                            && !(kind == "enum" && words.contains("choice"))
                    }) { (answer: TypeStep) in ["type": answer.type] }
                guard let type = kind["type"] else { throw error("No type selected") }
                var options = ""
                if type == "enum" {
                    let choices = try await decide(focused ? prompts.options(detail) : subject + "List only its choice values in the requested order.",
                        draws, &trial, ambiguous: { ballot in
                            (ballot["options"] ?? "").split(separator: ",").contains { !words.contains(String($0)) }
                        }) { (answer: OptionsStep) in
                            guard answer.values.allSatisfy(keyOK), Set(answer.values).count == answer.values.count
                            else { throw error("Use distinct lowercase choice keys") }
                            return ["options": answer.values.joined(separator: ",")]
                        }
                    options = choices["options"] ?? ""
                }
                edit = SchemaChange(kind: "addField", entity: entity, field: key,
                                    label: key.replacingOccurrences(of: "_", with: " ").capitalized,
                                    type: type, options: options)
            } else if action == "remove" {
                edit = SchemaChange(kind: "removeField", entity: entity, field: key)
            } else {
                edit = SchemaChange(kind: "labelField", entity: entity, field: key, label: String(action.dropFirst(6)))
            }
            plan.changes.append(edit)
            current = try await plan.validate()
        }
    }
    for key in entities.keys.sorted() where entities[key] == "delete" {
        plan.changes.append(SchemaChange(kind: "removeEntity", entity: key))
    }
    guard !plan.changes.isEmpty else { throw error("No changes proposed.") }
    try await plan.validate()
    return plan
}

@available(macOS 26, *)
@MainActor private func fieldActions(_ entity: String, _ properties: [String: DesignEntity.Field],
                                     _ context: String, _ new: Bool, _ words: Set<String>,
                                     _ draws: Draws, _ trial: inout Attempt) async throws -> Shape {
    #if MIXED
    if trial.flow == "split" || trial.flow == "routed" {
        return try await splitFields(entity, properties.keys.sorted(), context, draws, &trial)
    }
    #endif
    let prompts = FocusedPrompts(request: context)
    let prefix = "Request: \(context)\n"
    var question = focused ? prompts.fields(entity, keys: properties.keys.sorted(), context: context) : prefix + """
        Focus only on the entity named \(entity). Existing fields: \(properties.keys.sorted()).
        List only field changes on \(entity). Omit unchanged fields, automatic title and notes.
        Use relabel to change a display label. Do not list other entities, types or choice values as fields.
        """
    #if MIXED
    if trial.flow == "combined" || trial.flow == "fieldVote" {
        question = combinedQuestion(entity, properties.keys.sorted(), context)
    }
    #endif
    return try await decide(question, draws, &trial, ambiguous: { ballot in
            ballot.isEmpty || ballot.keys.contains { !words.contains($0) } || ballot.values.contains("remove")
        }) { (answer: FieldStep) in
            var actions: Shape = [:]
            for field in answer.fields {
                let key = field.key
                guard keyOK(key), key != "title" else { throw error("Invalid or automatic field " + key) }
                let action = field.action == "relabel" ? "label:" + field.label : field.action
                if let prior = actions[key], prior != action { throw error("Conflicting edits to " + key) }
                guard (properties[key] == nil) == (action == "add") else {
                    throw error("Check existing fields before choosing action for " + key)
                }
                guard action != "label:" else { throw error("Missing display label") }
                actions[key] = action
            }
            guard new || !actions.isEmpty else { throw error("Identify the requested field changes on " + entity) }
            return actions
        }
}
