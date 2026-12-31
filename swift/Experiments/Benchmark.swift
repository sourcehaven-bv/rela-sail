import Foundation
import FoundationModels

@available(macOS 26, *)
@Generable
private struct Single {
    var edit: ProposedEdit
    @Guide(description: "True if the request is complete after this edit")
    var complete: Bool
}

@available(macOS 26, *)
@Generable
private struct Pair {
    @Guide(.count(1...2))
    var edits: [ProposedEdit]
    @Guide(description: "True if the request is complete after these edits")
    var complete: Bool
}

enum Flow: String, CaseIterable, Codable {
    case structured, flat, single, pair
}

struct Scenario {
    let name: String
    let request: String
    let source: String?
    let expected: [SchemaChange]
}

struct Trial: Codable {
    let round: Int
    let scenario: String
    let flow: Flow
    var calls = 0
    var outputs: [String] = []
    var failures: [String] = []
    var corrections = 0
    var complete = false
    var edits: [SchemaChange] = []
    var seconds = 0.0
    var expected: [String: String] = [:]
    var initial: [String: String] = [:]
    var actual: [String: String]?
}

func snapshot(_ schema: DesignSchema) -> [String: String] {
    var data: [String: String] = [:]
    for (entity, info) in schema {
        data[entity] = info.label ?? ""
        for (key, field) in info.properties ?? [:] {
            data[entity + "." + key] = [field.type ?? "", field.label ?? "",
                (field.values ?? []).joined(separator: ","), field.required == true ? "required" : ""].joined(separator: "|")
        }
    }
    return data
}

func parse(_ text: String) throws -> [SchemaChange] {
    try text.split(whereSeparator: \.isNewline).map { raw in
        let p = raw.components(separatedBy: "|").map { $0.trimmingCharacters(in: .whitespaces) }
        switch (p[0], p.count) {
        case ("ENTITY", 3): return SchemaChange(kind: "addEntity", entity: p[1], label: p[2])
        case ("FIELD", 5), ("FIELD", 6):
            return SchemaChange(kind: "addField", entity: p[1], field: p[2], label: p[4], type: p[3], options: p.count == 6 ? p[5] : "")
        case ("LABEL", 4): return SchemaChange(kind: "labelField", entity: p[1], field: p[2], label: p[3])
        case ("DROP_FIELD", 3): return SchemaChange(kind: "removeField", entity: p[1], field: p[2])
        case ("DROP_ENTITY", 2): return SchemaChange(kind: "removeEntity", entity: p[1])
        default: throw WorkspaceError(message: "Invalid instruction: " + raw)
        }
    }
}

#if !WIZARD
@main
#endif
struct Benchmark {
    @MainActor static func scenarios(_ dir: URL) async throws -> [Scenario] {
        let tasks = dir.appending(path: "Tasks.rela")
        try await DocumentCommand(op: "create", path: tasks.path, template: "tasks").execute()
        let library = dir.appending(path: "Library.rela")
        let seed = try parse("ENTITY|book|Book\nENTITY|writer|Writer\nFIELD|book|genre|string|Genre")
        try await DesignPlan(changes: seed).validate(to: library)
        return try [
            Scenario(name: "create", request: "Create a Book entity (book). Add author (text), published (date) and status (choice: unread, reading, read). Use the exact keys given.",
                     source: nil, expected: parse("ENTITY|book|Book\nFIELD|book|author|string|Author\nFIELD|book|published|date|Published\nFIELD|book|status|enum|Status|unread,reading,read")),
            Scenario(name: "extend", request: "Add an integer field called effort to task. Keep all existing fields and entities.",
                     source: tasks.path, expected: parse("FIELD|task|effort|integer|Effort")),
            Scenario(name: "remove", request: "Remove genre from book and delete the writer entity. Keep book.",
                     source: library.path, expected: parse("DROP_FIELD|book|genre\nDROP_ENTITY|writer")),
            Scenario(name: "mixed", request: "Change the display label of book.genre to Category without changing its key. Add a boolean field signed to book and a date field born to writer. Keep everything else.",
                     source: library.path, expected: parse("LABEL|book|genre|Category\nFIELD|book|signed|boolean|Signed\nFIELD|writer|born|date|Born"))
        ]
    }

    @MainActor static func main() async throws {
        guard #available(macOS 26, *), SystemLanguageModel.default.isAvailable else {
            throw WorkspaceError(message: "On-device model unavailable")
        }
        let dir = URL.temporaryDirectory.appending(path: UUID().uuidString)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: false)
        defer { try? FileManager.default.removeItem(at: dir) }
        let cases = try await scenarios(dir)
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys, .withoutEscapingSlashes]
        for round in 0..<3 {
            for j in cases.indices {
                let scenario = cases[(j + round) % cases.count]
                let initial = try await DesignPlan(source: scenario.source).validate()
                let expected = try await DesignPlan(source: scenario.source, changes: scenario.expected).validate()
                for k in Flow.allCases.indices {
                    let flow = Flow.allCases[(j + k + round) % Flow.allCases.count]
                    var trial = Trial(round: round + 1, scenario: scenario.name, flow: flow)
                    trial.initial = snapshot(initial)
                    trial.expected = snapshot(expected)
                    await run(scenario, initial, dir, &trial)
                    FileHandle.standardOutput.write(try encoder.encode(trial) + Data([10]))
                }
            }
        }
    }

    @available(macOS 26, *)
    @MainActor static func run(_ scenario: Scenario, _ initial: DesignSchema, _ dir: URL, _ trial: inout Trial) async {
        let start = ContinuousClock.now
        var plan = DesignPlan(source: scenario.source)
        var schema = initial
        var feedback = ""
        var stalled = 0
        let incremental = trial.flow == .single || trial.flow == .pair
        let flatSyntax = """

        Return only one pipe-separated instruction per line. No markdown or quotes. Use this grammar:
        ENTITY|entity|Label
        FIELD|entity|field|type|Label
        FIELD|entity|field|enum|Label|option1,option2
        LABEL|entity|field|New label
        DROP_FIELD|entity|field
        DROP_ENTITY|entity
        Types: string, integer, date, boolean, enum. Keys and options use lowercase snake_case.
        """
        while trial.calls < 7 && stalled < 3 && !trial.complete {
            trial.calls += 1
            if !feedback.isEmpty { trial.corrections += 1 }
            let count = plan.changes.count
            let shape = schema.keys.sorted().map { key in
                let fields = schema[key]?.properties ?? [:]
                return key + ": " + fields.keys.sorted().map { $0 + " " + (fields[$0]?.type ?? "") }.joined(separator: ", ")
            }.joined(separator: "\n")
            var prompt = "Existing schema (empty means new app)\n\(shape)\nRequest\n\(scenario.request)"
            if incremental {
                let limit = trial.flow == .single ? "one edit" : "one or two edits"
                prompt += "\nAlready applied: " + plan.changes.map(\.summary).joined(separator: "; ")
                prompt += "\nReturn only the next \(limit). Never repeat applied changes. Set complete only when all requested changes have been made."
            }
            prompt += feedback
            var raw = ""
            var errors: [String] = []
            do {
                let edits: [SchemaChange]
                let done: Bool
                if trial.flow == .structured {
                    edits = try await DesignAssistant.generate(prompt)
                    done = true
                } else {
                    let session = LanguageModelSession(model: .default, instructions: DesignAssistant.instructions + (trial.flow == .flat ? flatSyntax : ""))
                    if trial.flow == .flat {
                        raw = try await session.respond(to: prompt).content
                        edits = try parse(raw)
                        done = true
                    } else if trial.flow == .single {
                        let step = try await session.respond(to: prompt, generating: Single.self).content
                        edits = [step.edit.change]
                        done = step.complete
                    } else {
                        let step = try await session.respond(to: prompt, generating: Pair.self).content
                        edits = step.edits.map(\.change)
                        done = step.complete
                    }
                }
                if raw.isEmpty {
                    raw = String(decoding: try JSONEncoder().encode(edits), as: UTF8.self)
                    if incremental { raw += " complete=\(done)" }
                }
                guard !edits.isEmpty else { throw WorkspaceError(message: "No changes proposed.") }
                for group in incremental ? edits.map({ [$0] }) : [edits] {
                    var candidate = plan
                    candidate.changes += group
                    do {
                        let revised = try await candidate.validate()
                        if incremental && snapshot(revised) == snapshot(schema) {
                            throw WorkspaceError(message: "No change. This edit is already applied.")
                        }
                        schema = revised
                        plan = candidate
                    } catch {
                        errors.append((incremental ? group[0].summary + ": " : "") + error.localizedDescription)
                    }
                }
                trial.complete = done && errors.isEmpty
            } catch { errors.append(error.localizedDescription) }
            trial.outputs.append(raw)
            trial.failures += errors
            feedback = ""
            if !errors.isEmpty {
                feedback = incremental ? "\nRejected edits: " : "\nRejected changes: \(raw)\n"
                feedback += errors.joined(separator: "\n")
                feedback += incremental ? "\nCorrect remaining changes." : "\nReturn a corrected complete plan."
            }
            stalled = plan.changes.count == count ? stalled + 1 : 0
        }
        trial.edits = plan.changes
        if !plan.changes.isEmpty {
            do {
                let file = dir.appending(path: UUID().uuidString + ".rela")
                try await plan.validate(to: file)
                trial.actual = snapshot(try await DesignPlan(source: file.path).validate())
            } catch { trial.failures.append(error.localizedDescription) }
        }
        let elapsed = start.duration(to: .now).components
        trial.seconds = Double(elapsed.seconds) + Double(elapsed.attoseconds) / 1e18
    }
}
