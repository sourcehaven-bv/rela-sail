import Foundation
import FoundationModels

extension WizardBenchmark {
    @MainActor static func mixedScenarios(_ dir: URL) async throws -> [Scenario] {
        let cases = try await Benchmark.scenarios(dir)
        let tasks = cases[1].source
        let library = cases[3].source
        return try [
            cases[3],
            Scenario(name: "same", request: "On book change the label of genre to Shelf and add pages (integer).",
                source: library, expected: parse("LABEL|book|genre|Shelf\nFIELD|book|pages|integer|Pages")),
            Scenario(name: "reverse", request: "On task add a boolean field called urgent. Show task.deadline as Finish by, keeping the key.",
                source: tasks, expected: parse("FIELD|task|urgent|boolean|Urgent\nLABEL|task|deadline|Finish by")),
            Scenario(name: "two", request: "Relabel project.start to Kickoff and project.deadline to Handover. Add a text field client to project.",
                source: tasks, expected: parse("LABEL|project|start|Kickoff\nLABEL|project|deadline|Handover\nFIELD|project|client|string|Client")),
            Scenario(name: "keep", request: "On book keep genre unchanged and add acquired (date).",
                source: library, expected: parse("FIELD|book|acquired|date|Acquired")),
            Scenario(name: "only", request: "Change the display label of task.status to Progress. Keep its choices and key.",
                source: tasks, expected: parse("LABEL|task|status|Progress"))
        ]
    }
}

func combinedQuestion(_ entity: String, _ keys: [String], _ context: String) -> String {
    """
    Return a complete list of field actions for one record type. Read all clauses, even when they request different actions.
    First list changes to existing keys. Use relabel with the exact new display text for a name change, remove for deletion.
    Then list every new field as add with an empty label. Keep unchanged fields out of the list.
    Examples:
    "Change car.make to Manufacturer. Add seats (integer) to car." -> {"fields":[{"key":"make","action":"relabel","label":"Manufacturer"},{"key":"seats","action":"add","label":""}]}
    "Add email (text) to pet. Show pet.name as Pet Name." -> {"fields":[{"key":"name","action":"relabel","label":"Pet Name"},{"key":"email","action":"add","label":""}]}
    "Keep pet.age and add owner (text)" -> {"fields":[{"key":"owner","action":"add","label":""}]}
    "Relabel car.color to Paint" -> {"fields":[{"key":"color","action":"relabel","label":"Paint"}]}
    Record type: \(entity)
    Existing keys: \(keys)
    User excerpt: \(context)
    """
}

@available(macOS 26, *)
@Generable
private struct ExistingAction: Codable {
    @Guide(.anyOf(["keep", "relabel", "remove"]))
    var action: String
    @Guide(description: "Exact new display text for relabel, empty otherwise")
    var label: String
}

@available(macOS 26, *)
@Generable
private struct Additions: Codable {
    @Guide(description: "Only explicitly requested new field keys in lowercase snake_case", .count(0...10))
    var keys: [String]
}

@available(macOS 26, *)
@MainActor func splitFields(_ entity: String, _ keys: [String], _ context: String,
                            _ draws: Draws, _ trial: inout Attempt) async throws -> Shape {
    let words = Set(context.lowercased().split { !$0.isLetter && !$0.isNumber && $0 != "_" }.map(String.init))
    var actions: Shape = [:]
    for key in keys where key != "title" && words.contains(key) {
        let clause = FocusedPrompts(request: context).detail(key, in: context)
        let decision = try await decide("""
            Decide only what happens to the existing field \(entity).\(key). The key stays fixed.
            "Show car.make as Brand" -> {"action":"relabel","label":"Brand"}
            "Change the label of pet.name to Pet Name" -> {"action":"relabel","label":"Pet Name"}
            "Keep pet.name unchanged" -> {"action":"keep","label":""}
            "Delete pet.age" -> {"action":"remove","label":""}
            User excerpt: \(clause)
            """, draws, &trial, ambiguous: { _ in false }) { (answer: ExistingAction) in
                switch answer.action {
                case "relabel":
                    guard !answer.label.isEmpty, clause.contains(answer.label) else {
                        throw error("Copy the new display text exactly from the excerpt.")
                    }
                    return [key: "label:" + answer.label]
                case "remove": return [key: "remove"]
                default: return [:]
                }
            }
        actions[key] = decision[key]
    }
    var additionContext = context
    if trial.flow == "routed" {
        // Ask for additions only when the user explicitly requested them.
        let sentences = context.replacingOccurrences(of: ". ", with: "\n").components(separatedBy: "\n")
        let requests = sentences.compactMap { sentence -> String? in
            guard let start = sentence.range(of: #"(?i)\b(add|include|introduce|create)\b"#, options: .regularExpression)
            else { return nil }
            return String(sentence[start.lowerBound...])
        }
        guard !requests.isEmpty else {
            guard !actions.isEmpty else { throw error("No recognized field edit") }
            return actions
        }
        additionContext = requests.joined(separator: ". ")
    }
    let additions = try await decide("""
        Extract only new fields being added to \(entity). A display name for an existing key is not a new field.
        "Relabel car.paint to Color. Add seats (integer)." -> {"keys":["seats"]}
        "Show car.make as Brand" -> {"keys":[]}
        "Add address (text) and phone (text)" -> {"keys":["address","phone"]}
        Existing keys: \(keys)
        User excerpt: \(additionContext)
        """, draws, &trial, ambiguous: { _ in false }) { (answer: Additions) in
            var added: Shape = [:]
            for key in answer.keys {
                guard keyOK(key), !keys.contains(key), words.contains(key) else {
                    throw error("Only return explicit new keys. Exclude \(key). Use [] when nothing is added.")
                }
                added[key] = "add"
            }
            return added
        }
    actions.merge(additions) { first, _ in first }
    guard !actions.isEmpty else { throw error("No field changes for " + entity) }
    return actions
}
