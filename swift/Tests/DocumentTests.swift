#if PERSONAL
import Foundation
import Halyard
import HalyardComponents
import HalyardUI
import Testing

@Test @MainActor func embeddedApps() async throws {
    let dir = URL.temporaryDirectory.appending(path: UUID().uuidString)
    try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: dir) }
    for key in ["notes", "recipes", "tasks", "contacts", "inventory"] {
        let path = dir.appending(path: key + ".rela").path(percentEncoded: false)
        let session = UUID().uuidString.lowercased()
        try await DocumentCommand(op: "create", path: path, template: key).execute()
        try await DocumentCommand(op: "open", path: path, session: session).execute()
        defer { _ = try? DocumentCommand(op: "close", session: session).run() }
        let base = try #require(URL(string: "https://\(session).sail.invalid/api/halyard"))
        let client = try HalyardClient(base: base, caps: Renderers.components().caps)
        _ = try await client.shell()
        let list = try await client.page("/list/" + key)
        #expect(list.title == key.capitalized)
        let form = try await client.page("/form/entry")
        var submit = Submit(path: "/form/entry", position: form.position, action: "save")
        submit.subject = "form:save"
        submit.values = ["p:title": .string("First " + key)]
        let outcome = try await client.submit(submit)
        #expect(outcome.outcome == "stored")
        let updated = try await client.page("/list/" + key)
        #expect(updated != list)
    }
}
#endif
