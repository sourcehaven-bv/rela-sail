#if PERSONAL
import Foundation
import Halyard
import HalyardComponents
import HalyardUI

// Only runs on a newly created Tasks document, before library registration.
// Submit the starter's own forms so validation, relations and history match
// tasks entered by hand.
@MainActor
func addExampleProject(to file: URL) async throws {
    let session = UUID().uuidString.lowercased()
    try await DocumentCommand(op: "open", path: file.path(percentEncoded: false), session: session).execute()
    defer { _ = try? DocumentCommand(op: "close", session: session).run() }
    let failure = WorkspaceError(message: "Couldn’t create the example project.")
    guard let base = URL(string: "https://\(session).sail.invalid/api/halyard") else { throw failure }
    let client = try HalyardClient(base: base, caps: Renderers.components().caps)
    _ = try await client.shell()
    let today = Date()
    let calendar = Calendar(identifier: .gregorian)
    let formatter = DateFormatter()
    formatter.locale = Locale(identifier: "en_US_POSIX")
    formatter.calendar = calendar
    formatter.dateFormat = "yyyy-MM-dd"
    func date(_ offset: Int) -> String {
        formatter.string(from: calendar.date(byAdding: .day, value: offset, to: today) ?? today)
    }

    func save(_ title: String, _ start: Int, _ end: Int, _ body: String, status: String = "", project: String? = nil) async throws {
        let path = "/s/main/form/" + (project == nil ? "project" : "entry")
        let form = try await client.page(path)
        var submit = Submit(path: path, position: form.position, action: "save")
        submit.subject = "form:save"
        submit.values = ["p:title": .string(title), "content": .string(body),
                         "p:start": .string(date(start)), "p:deadline": .string(date(end))]
        if let project {
            let inputs = form.blocks.compactMap { Baseline.InputV1.decode($0.props) }
            guard let field = inputs.first(where: { $0.input == "relation" }) else { throw failure }
            submit.values?[field.name] = .string("project:" + project)
            submit.values?["p:status"] = .string(status)
        }
        let result = try await client.submit(submit)
        guard result.outcome == "stored" else { throw failure }
    }

    let title = "Weekend on the water"
    try await save(title, -3, 5, "Plan a two-day sailing trip with friends.")
    let projects = try await client.page("/s/main/list/projects")
    guard let id = projects.blocks.first(where: { $0.label == title })?.id.string else { throw failure }
    try await save("Reserve a boat", -3, -1, "Pick up the keys at **pier 4**.", status: "done", project: id)
    try await save("Plan the route", -1, 1, "Check the tide tables and choose a sheltered anchorage.", status: "in_progress", project: id)
    try await save("Pack for the trip", 2, 5, "- Life jackets\n- Waterproof bags\n- Lunch and water", status: "todo", project: id)
}
#endif
