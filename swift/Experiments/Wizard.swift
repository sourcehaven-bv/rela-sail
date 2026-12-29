import Foundation
import FoundationModels

typealias Shape = [String: String]

struct Sample: Codable {
    let output: String
    let seconds: Double
}

struct Attempt: Codable {
    let round: Int
    let scenario: String
    let flow: String
    let initial: Shape
    let expected: Shape
    var outputs: [String] = []
    var failures: [String] = []
    var corrections = 0
    var ignored = 0
    var votes = 0
    var splits = 0
    var seconds = 0.0
    var calls = 0
    var fresh = 0
    var complete = false
    var actual: Shape?
}

func seconds(since start: ContinuousClock.Instant) -> Double {
    let t = start.duration(to: .now).components
    return Double(t.seconds) + Double(t.attoseconds) / 1e18
}

func error(_ message: String) -> WorkspaceError { WorkspaceError(message: message) }

// Share only identical requests at the same sample index in this case and round.
// Attribute the original inference time to every consumer.
@MainActor final class Draws {
    private var cache: [String: Sample] = [:]
    var replayTime = 0.0

    func get<T: Codable>(_ prompt: String, _ index: Int, _ result: inout Attempt,
                         _ generate: () async throws -> T) async throws -> T {
        let key = "\(T.self) \(index) " + prompt
        result.calls += 1
        if let sample = cache[key] {
            replayTime += sample.seconds
            result.outputs.append(sample.output)
            return try JSONDecoder().decode(T.self, from: Data(sample.output.utf8))
        }
        let start = ContinuousClock.now
        result.fresh += 1
        let value = try await generate()
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys]
        let output = String(decoding: try encoder.encode(value), as: UTF8.self)
        cache[key] = Sample(output: output, seconds: seconds(since: start))
        result.outputs.append(output)
        return value
    }
}

func redundant(_ edit: SchemaChange, _ schema: DesignSchema, _ applied: [SchemaChange]) -> Bool {
    let entity = schema[edit.entity]
    let field = entity?.properties?[edit.field]
    switch edit.kind {
    case "addEntity": return entity?.label == edit.label
    case "addField":
        let choices = edit.options.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }
        return field?.type == edit.type && field?.label == edit.label &&
            (edit.type != "enum" || field?.values == choices)
    case "labelField": return field?.label == edit.label
    case "removeEntity": return entity == nil && applied.contains { $0.kind == edit.kind && $0.entity == edit.entity }
    case "removeField": return field == nil && applied.contains {
        $0.kind == edit.kind && $0.entity == edit.entity && $0.field == edit.field
    }
    default: return false
    }
}

func apply(_ edits: [SchemaChange], to base: DesignPlan, schema: DesignSchema,
           ignoringDuplicates: Bool, result: inout Attempt) async throws -> DesignPlan {
    var plan = base
    var current = schema
    for edit in edits {
        if ignoringDuplicates && redundant(edit, current, plan.changes) {
            result.ignored += 1
            continue
        }
        plan.changes.append(edit)
        if ignoringDuplicates { current = try await plan.validate() }
    }
    guard plan.changes.count > base.changes.count else { throw error("No changes proposed.") }
    if !ignoringDuplicates { try await plan.validate() }
    return plan
}

@available(macOS 26, *)
@MainActor func batch(_ request: String, _ source: String?, _ schema: DesignSchema, _ draws: Draws,
                      _ result: inout Attempt) async throws -> DesignPlan {
    let shape = schema.keys.sorted().map { key in
        let fields = schema[key]?.properties ?? [:]
        return key + ": " + fields.keys.sorted().map { $0 + " " + (fields[$0]?.type ?? "") }.joined(separator: ", ")
    }.joined(separator: "\n")
    let prompt = "Existing schema (empty means new app)\n\(shape)\nRequest\n\(request)"
    let voting = result.flow == "quorum"
    var candidates: [(Shape, DesignPlan)] = []
    for voter in 0..<(voting ? 3 : 1) {
        var feedback = ""
        for retry in 0..<3 {
            if retry > 0 { result.corrections += 1 }
            let question = prompt + feedback
            var edits: [SchemaChange] = []
            do {
                edits = try await draws.get(question, voter * 3 + retry, &result) {
                    try await DesignAssistant.generate(question)
                }
                let plan = try await apply(edits, to: DesignPlan(source: source), schema: schema,
                                           ignoringDuplicates: result.flow == "idempotent", result: &result)
                candidates.append((snapshot(try await plan.validate()), plan))
                break
            } catch {
                result.failures.append(error.localizedDescription)
                let previous = String(decoding: try JSONEncoder().encode(edits), as: UTF8.self)
                feedback = "\nRejected changes: \(previous)\n\(error.localizedDescription)\nReturn a corrected complete plan."
            }
        }
    }
    if voting { result.votes += 1 }
    for (shape, plan) in candidates where !voting || candidates.filter({ $0.0 == shape }).count >= 2 {
        return plan
    }
    if voting { result.splits += 1 }
    throw error(voting ? "No schema majority" : "No valid batch")
}

#if !REPLAY
@main
#endif
struct WizardBenchmark {
    @MainActor static func scenarios(_ dir: URL) async throws -> [Scenario] {
        var cases = try await Benchmark.scenarios(dir)
        cases.append(Scenario(name: "trips", request: "Build a trip planner with two entities. Trip (trip) needs destination (text), departure (date), and booked (boolean). Expense (expense) needs amount (integer) and category (choice: travel, food, lodging). Use exactly these keys.",
            source: nil, expected: try parse("ENTITY|trip|Trip\nENTITY|expense|Expense\nFIELD|trip|destination|string|Destination\nFIELD|trip|departure|date|Departure\nFIELD|trip|booked|boolean|Booked\nFIELD|expense|amount|integer|Amount\nFIELD|expense|category|enum|Category|travel,food,lodging")))
        cases.append(Scenario(name: "planning", request: "Extend the existing Tasks app. On project add budget (integer) and client (text). On task add priority (choice: low, normal, high) and blocked (boolean). Keep all existing fields and entities.",
            source: cases[1].source, expected: try parse("FIELD|project|budget|integer|Budget\nFIELD|project|client|string|Client\nFIELD|task|priority|enum|Priority|low,normal,high\nFIELD|task|blocked|boolean|Blocked")))
        return cases
    }

    @MainActor static func main() async throws {
        guard #available(macOS 26, *), SystemLanguageModel.default.isAvailable else { throw error("Model unavailable") }
        let dir = URL.temporaryDirectory.appending(path: UUID().uuidString)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: false)
        defer { try? FileManager.default.removeItem(at: dir) }
        #if MIXED
        let cases = try await mixedScenarios(dir)
        #else
        let cases = try await scenarios(dir)
        #endif
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys]
        for round in 0..<3 {
            for j in cases.indices {
                let item = cases[(j + 2 * round) % cases.count]
                let schema = try await DesignPlan(source: item.source).validate()
                let expected = try await DesignPlan(source: item.source, changes: item.expected).validate()
                let draws = Draws()
                #if ROUTED
                let methods = ["routed"]
                #elseif MIXED
                let methods = ["wizard", "combined", "split", "fieldVote"]
                #elseif STAGES
                let methods = ["wizard", "stageVote", "adaptive"]
                #else
                let methods = ["baseline", "idempotent", "quorum"]
                #endif
                for k in methods.indices {
                    let method = methods[(k + j + round) % methods.count]
                    var result = Attempt(round: round + 1, scenario: item.name, flow: method,
                                         initial: snapshot(schema), expected: snapshot(expected))
                    draws.replayTime = 0
                    let start = ContinuousClock.now
                    do {
                        #if STAGES
                        let plan = try await wizard(item.request, item.source, schema, draws, &result)
                        #else
                        let plan = try await batch(item.request, item.source, schema, draws, &result)
                        #endif
                        let file = dir.appending(path: UUID().uuidString + ".rela")
                        try await plan.validate(to: file)
                        result.actual = snapshot(try await DesignPlan(source: file.path).validate())
                        result.complete = true
                    } catch { result.failures.append(error.localizedDescription) }
                    result.seconds = seconds(since: start) + draws.replayTime
                    FileHandle.standardOutput.write(try encoder.encode(result) + Data([10]))
                }
            }
        }
    }
}
