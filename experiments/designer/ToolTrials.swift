import Foundation

// Run the production wizard and validate each suggestion on a fresh Tasks copy.
@main
struct ToolTrials {
    struct Snapshot: Decodable {
        let schema: DesignSchema
        let features: [DesignFeature]
    }

    @MainActor static func main() async throws {
        let root = URL.temporaryDirectory.appending(path: UUID().uuidString)
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: root) }
        let source = root.appending(path: "Tasks.rela").path
        let session = UUID().uuidString
        try DocumentCommand(op: "create", path: source, template: "tasks").run()
        try DocumentCommand(op: "designer-open", path: source, session: session).run()
        defer { _ = try? DocumentCommand(op: "designer-close", session: session).run() }
        let data = try DocumentCommand(op: "designer-read", session: session).run().data
        let state = try JSONDecoder().decode(Snapshot.self, from: data ?? Data())
        let draft = DesignDraft(plan: DesignPlan(source: source), schema: state.schema, features: state.features)
        let guide = DesignGuide { _, _ in }
        let cases = [
            ("Create a screen called Planning with list:tasks and list:projects in the menu.",
             [["sail","screens","planning"], ["sail","menu"]], ["list:tasks","list:projects"]),
            ("Create a screen called Intake with steps form:entry then list:tasks. Go to the next step after saving.",
             [["sail","screens","intake"]], ["steps","after_save","tab2","entry","tasks"]),
            ("Create a workflow called Progress for task using status values todo, in_progress, done in that order.",
             [["flows","flows","progress"]], ["todo,in_progress,done","status"]),
            ("Add a trigger called Stamp for task. When status becomes done set title to Finished.",
             [["flows","triggers","stamp"]], ["status","done","title","Finished"]),
            ("Create a Lua form called Capture for task.",
             [["scripts","capture.lua"]], ["rela.flow.emit", "rela.create_entity(\"task\""])
        ]
        for n in 1...3 {
            for (request, paths, expected) in cases {
                do {
                    let result = try await guide.suggest(request, draft: draft, scope: .automatic, selected: nil)
                    let edits = result.plan.changes.compactMap(\.setting)
                    let copy = root.appending(path: UUID().uuidString + ".rela")
                    try await result.plan.validate(to: copy)
                    try await DesignPlan(source: copy.path).validate()
                    let match = edits.map(\.path) == paths && expected.allSatisfy { edits.first?.value.contains($0) == true }
                    print(n, paths[0].last!, match ? "matched" : "mismatch", match ? "" : String(describing: edits))
                } catch { print(n, paths[0].last!, error.localizedDescription) }
            }
        }
    }
}
