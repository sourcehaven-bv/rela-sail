import Foundation

// Apply identical recorded outputs both ways. Never reuse paths from an input file.
@main
struct Replay {
    static func checkDuplicates() async throws {
        let seed = try parse("ENTITY|book|Book\nFIELD|book|status|enum|Status|new,read")
        let schema = try await DesignPlan(changes: seed).validate()
        let drop = SchemaChange(kind: "removeField", entity: "book", field: "status")
        let removed = try await DesignPlan(changes: seed + [drop]).validate()
        var conflict = seed[1]
        conflict.options = "new,lost"
        var other = seed[1]
        other.type = "integer"
        guard redundant(seed[0], schema, []), redundant(seed[1], schema, []),
              !redundant(conflict, schema, []), !redundant(other, schema, []),
              !redundant(drop, removed, []), redundant(drop, removed, [drop])
        else { throw error("Duplicate handling regression") }
    }

    @MainActor static func main() async throws {
        let dir = URL.temporaryDirectory.appending(path: UUID().uuidString)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: false)
        defer { try? FileManager.default.removeItem(at: dir) }
        let cases = try await WizardBenchmark.scenarios(dir)
        try await checkDuplicates()
        let decoder = JSONDecoder()
        print("round,scenario,flow,proposal,strict,idempotent,ignored,sameResult,exact")
        while let line = readLine() {
            let row = try decoder.decode(Attempt.self, from: Data(line.utf8))
            guard let item = cases.first(where: { $0.name == row.scenario }),
                  ["baseline", "idempotent", "quorum"].contains(row.flow) else { continue }
            let plan = DesignPlan(source: item.source)
            let schema = try await plan.validate()
            guard snapshot(schema) == row.initial else { throw error("Fixture drift") }
            for (index, output) in row.outputs.enumerated() {
                let edits = try decoder.decode([SchemaChange].self, from: Data(output.utf8))
                var log = row
                log.ignored = 0
                let strict = try? await apply(edits, to: plan, schema: schema, ignoringDuplicates: false, result: &log)
                let relaxed = try? await apply(edits, to: plan, schema: schema, ignoringDuplicates: true, result: &log)
                var a: Shape?
                var b: Shape?
                if let strict { a = snapshot(try await strict.validate()) }
                if let relaxed { b = snapshot(try await relaxed.validate()) }
                print("\(row.round),\(row.scenario),\(row.flow),\(index + 1),\(a != nil),\(b != nil),\(log.ignored),\(a == b),\(b == row.expected)")
            }
        }
    }
}
