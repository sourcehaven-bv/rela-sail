import Foundation

// Run the actual Sail assistant against synthetic documents, in automatic mode.
@main
struct GuideTrial {
    struct Result: Encodable {
        var edits: [[String]] = []
        var failure: String?
    }

    static func row(_ c: SchemaChange) -> [String] {
        switch c.kind {
        case "addEntity": return ["entity", c.entity]
        case "addField":
            return ["field", c.entity, c.field, c.type] + (c.rules?.required == true ? ["required"] : [])
        case "removeField": return ["remove", c.entity, c.field]
        case "labelField": return ["label", c.entity, c.field, c.label]
        case "body": return ["body", c.entity, c.body == true ? "on" : "off"]
        case "addRelation":
            if let r = c.relation { return ["link", c.entity, r.target, r.many ? "many" : "one"] }
            fallthrough
        default: return ["unsupported", c.kind]
        }
    }

    @MainActor static func run(_ schema: String, request: String) async throws -> Result {
        let file = URL.temporaryDirectory.appending(path: UUID().uuidString + ".rela")
        defer { try? FileManager.default.removeItem(at: file) }
        var plan = DesignPlan()
        if !schema.isEmpty {
            var seed = DesignPlan()
            for item in schema.components(separatedBy: "; ") {
                let parts = item.components(separatedBy: " ")
                let key = parts[0]
                seed.changes.append(SchemaChange(kind: "addEntity", entity: key, label: key.capitalized))
                for field in parts.dropFirst() {
                    let pair = field.components(separatedBy: ":")
                    seed.changes.append(SchemaChange(kind: "addField", entity: key, field: pair[0],
                                                     label: pair[0].capitalized, type: pair[1]))
                }
            }
            try await seed.validate(to: file)
            plan.source = file.path
        }
        let draft = DesignDraft(plan: plan, schema: try await plan.validate())
        let guide = DesignGuide { _, _ in }
        let candidate = try await guide.suggest(request, draft: draft, scope: .automatic, selected: nil)
        try await candidate.plan.validate()
        let rows = candidate.plan.changes.map(row)
        return Result(edits: rows.isEmpty ? [["noop"]] : rows)
    }

    @MainActor static func main() async throws {
        while let line = readLine() {
            let input = try JSONDecoder().decode([String].self, from: Data(line.utf8))
            let result: Result
            do { result = try await run(input[0], request: input[1]) }
            catch { result = Result(failure: error.localizedDescription) }
            FileHandle.standardOutput.write(try JSONEncoder().encode(result) + Data([10]))
        }
    }
}
