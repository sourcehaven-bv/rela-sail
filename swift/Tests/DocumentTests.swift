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
        let shell = try await client.shell()
        #expect(shell.home == "/s/main/list/" + key)
        let list = try await client.page(try #require(shell.home))
        #expect(list.title == key.capitalized)
        let form = try await client.page("/s/main/form/entry")
        var submit = Submit(path: "/s/main/form/entry", position: form.position, action: "save")
        submit.subject = "form:save"
        submit.values = ["p:title": .string("First " + key)]
        let outcome = try await client.submit(submit)
        #expect(outcome.outcome == "stored")
        let updated = try await client.page(try #require(shell.home))
        let data = try JSONEncoder().encode(updated)
        #expect(String(decoding: data, as: UTF8.self).contains("First " + key))
        try await DocumentCommand(op: "close", session: session).execute()
        try await DocumentCommand(op: "open", path: path, session: session).execute()
        let reopened = try await client.page(try #require(shell.home))
        let persisted = try JSONEncoder().encode(reopened)
        #expect(String(decoding: persisted, as: UTF8.self).contains("First " + key))
    }
}

@Test @MainActor func libraryLifecycle() async throws {
    let suite = UUID().uuidString
    let defaults = try #require(UserDefaults(suiteName: suite))
    defer { defaults.removePersistentDomain(forName: suite) }
    defaults.set(true, forKey: "personalWorkspace")
    let server = try LibraryApp.server("https://example.org/team")
    #expect(server.absoluteString == "https://example.org/team/api/halyard")
    let library = AppLibrary(defaults: defaults, legacyServer: server, personalExists: true)
    #expect(library.apps.map(\.source) == [.remote, .personal])
    #expect(library.apps.first?.legacyToken == true)
    #expect(library.last == library.apps.last?.id)

    var local = LibraryApp(name: "Tasks", icon: .tasks, source: .document)
    let copy = LibraryApp(name: "Work", icon: .tasks, source: .document)
    defer {
        try? FileManager.default.removeItem(at: local.folder)
        try? FileManager.default.removeItem(at: copy.folder)
    }
    try await library.install(local, template: .tasks)
    try await library.install(copy, from: local.file)
    #expect(local.file != copy.file)
    #expect(FileManager.default.contentsEqual(atPath: local.file.path, andPath: copy.file.path))
    #expect(library.uniqueName("Tasks") == "Tasks 2")
    library.remember(local.id)
    func reload() -> AppLibrary { AppLibrary(defaults: defaults, legacyServer: nil, personalExists: false) }
    #expect(reload().last == local.id)
    local.hidden = true
    library.store(local)
    #expect(reload().last == nil)
    #expect(reload().hidden == [local])
    local.hidden = false
    library.store(local)
    #expect(reload().apps.count == 4)
    #expect(reload().last == nil)
}

@Test func rejectUnsafeAddresses() {
    for address in ["http://example.org", "https://me@example.org", "https://example.org/?q=1",
                    "https://example.org/#path", "https://session.sail.invalid"] {
        #expect(throws: WorkspaceError.self) { try LibraryApp.server(address) }
    }
}
#endif
