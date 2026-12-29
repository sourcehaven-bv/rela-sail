import Foundation
import FoundationModels

@main
struct DesignerExperiment {
    static func main() async throws {
        guard #available(macOS 26, *) else { return }
        let dir = URL.temporaryDirectory.appending(path: UUID().uuidString)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: false)
        defer { try? FileManager.default.removeItem(at: dir) }
        let tasks = dir.appending(path: "Tasks.rela")
        try await DocumentCommand(op: "create", path: tasks.path, template: "tasks").execute()
        let book = SchemaChange(kind: "addEntity", entity: "book", label: "Book")
        let writer = SchemaChange(kind: "addEntity", entity: "writer", label: "Writer")
        let genre = SchemaChange(kind: "addField", entity: "book", field: "genre", label: "Genre")
        let seed = DesignPlan(changes: [book, writer, genre])
        let library = dir.appending(path: "Library.rela")
        try await seed.validate(to: library)
        var attempts = 0
        let repaired = try await DesignPlan().proposing("Create a library", schema: [:]) { prompt in
            attempts += 1
            if attempts == 1 { return [genre] }
            guard prompt.contains("unknown entity") else { throw WorkspaceError(message: "Missing diagnostic") }
            return [book, genre]
        }
        try await repaired.validate(to: dir.appending(path: "Repaired.rela"))
        print("Scripted repair passed in", attempts, "attempts")
        print("On-device availability", SystemLanguageModel.default.availability)
        let cases: [(String?, String, (DesignSchema) -> Bool)] = [
            (nil, "Make a library with a book entity, author text, a published date and status enum (unread, reading, read).", {
                let p = $0["book"]?.properties
                return p?["author"]?.type == "string" && p?["published"]?.type == "date" && p?["status"]?.type == "enum"
            }),
            (tasks.path, "Add an integer field called effort to task. Keep all existing fields and entities.", {
                $0["task"]?.properties?["effort"]?.type == "integer" && $0["project"] != nil
            }),
            (library.path, "Remove genre from book and delete the writer entity. Keep book.", {
                $0["book"] != nil && $0["book"]?.properties?["genre"] == nil && $0["writer"] == nil
            })
        ]
        for (index, test) in cases.enumerated() {
            do {
                let plan = DesignPlan(source: test.0)
                let initial = try await plan.validate()
                var count = 0
                let proposal = try await plan.proposing(test.1, schema: initial) { prompt in
                    count += 1
                    return try await DesignAssistant.generate(prompt)
                }
                let path = dir.appending(path: "Case-\(index).rela")
                try await proposal.validate(to: path)
                let reopened = try await DesignPlan(source: path.path).validate()
                print(test.1, "attempts", count, "intent matched", test.2(reopened), proposal.changes)
            } catch { print(test.1, error.localizedDescription) }
        }
    }
}
