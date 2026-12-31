#if PERSONAL
import Foundation
import AppKit
import Halyard
import HalyardComponents
import HalyardUI
import Testing

@Test @MainActor func designerInputRules() {
    #expect(DesignerKey.preview("  Due date (UTC) ") == "due_date_utc")
    #expect(DesignerKey.valid("due_date_utc"))
    #expect(!DesignerKey.valid("123"))
    #expect(!DesignerKey.valid(String(repeating: "a", count: 41)))
    let stages = ["todo", "in_progress", "done"]
    #expect(WorkflowStages.reordered(stages, from: 0, to: 2) == ["in_progress", "done", "todo"])
    #expect(WorkflowStages.reordered(stages, from: 2, to: 1) == ["todo", "done", "in_progress"])
    #expect(WorkflowStages.reordered(stages, from: 1, to: 3) == stages)
}

@Test @MainActor func conversationLifecycle() async throws {
    let chat = DesignConversation()
    let plan = DesignPlan(changes: [SchemaChange(kind: "addEntity", entity: "book", label: "Book")])
    let original = DesignDraft(plan: plan, schema: try await plan.validate())
    let field = SchemaChange(kind: "addField", entity: "book", field: "pages", label: "Pages", type: "integer")
    var candidate = original
    try await candidate.append(field, request: "Add pages")
    chat.request = "Add pages"
    let stopped = chat.begin(original) { _ in candidate }
    chat.discard()
    await stopped?.value
    #expect(!chat.pending && chat.history.isEmpty)
    #expect(chat.accept(current: plan) == nil)
    let task = chat.begin(original) { report in
        report("Checking", candidate)
        #expect(chat.accept(current: plan) == nil)
        return candidate
    }
    await task?.value
    #expect(chat.edits == [field])
    #expect(chat.accept(current: DesignPlan()) == nil)
    let accepted = chat.accept(current: plan)
    #expect(accepted?.plan.changes == candidate.plan.changes)
    #expect(!chat.pending && chat.history.count == 1)
    chat.request = "Rename it to Length"
    #expect(chat.prompt(for: candidate) == "Change the display label of book.pages to Length")
    #expect(chat.prompt(for: original) == chat.request)
    chat.request = "Remove it"
    #expect(chat.prompt(for: candidate) == chat.request)
}

@Test @MainActor func assistantTargetsAndExcerpts() async throws {
    let seeds = [
        SchemaChange(kind: "addEntity", entity: "book", label: "Book"),
        SchemaChange(kind: "addEntity", entity: "writer", label: "Author")
    ]
    let schema = try await DesignPlan(changes: seeds).validate()
    func owners(_ request: String, _ scope: DesignScope = .automatic) -> [String]? {
        DesignTarget(request).resolve(schema, scope: scope, selected: "book")
    }
    let protected = DesignTarget("Remove date from book, never from writer.")
    #expect(throws: DesignQuestion.self) { try protected.editRequest(schema: schema, scope: .entity("writer")) }
    let link = DesignTarget("A book can reference multiple Authors.")
    #expect(link.requestsLink)
    let edit = link.explicitLink(keys: ["book", "writer"], schema: schema)
    #expect(edit?.entity == "book")
    #expect(edit?.relation?.target == "writer")
    #expect(edit?.relation?.many == true)
    #expect(owners("Add date to Authors") == ["writer"])
    #expect(owners("Update writer and Book") == ["book", "writer"])
    #expect(owners("Add score to it") == ["book"])
    #expect(owners("Add score") == [])
    #expect(owners("Add score", .entity("writer")) == ["writer"])
    #expect(owners("Add an entity for reviews") == nil)
    #expect(owners("Add score", .structure) == nil)
    let request = "Relabel book.genre to Category. Add a boolean field signed to book and a date field born to writer."
    let prompts = FocusedPrompts(request: request)
    let excerpt = prompts.excerpt(for: "writer", owners: ["book", "writer"])
    #expect(excerpt == "Add a date field born to writer.")
    #expect(!DesignTarget(excerpt).namesField("date"))
    #expect(DesignTarget(excerpt).namesField("born"))
    #expect(DesignTarget("Add a field called date").namesField("date"))
    #expect(prompts.detail("size", in: "Add size (choice: small, large) and color (text)") == "size (choice: small, large)")
}

@Test func friendlyFieldLanguage() {
    #expect(DesignTarget("Show the notes section for task").bodyToggle == true)
    #expect(DesignTarget("Hide notes section for task").bodyToggle == false)
    #expect(DesignTarget("Remove the notes field from task").bodyToggle == nil)
    #expect(SchemaChange(kind: "body", entity: "task", body: true).summary.contains("Notes section"))
    #expect(SchemaChange(kind: "addField", entity: "task", type: "markdown").summary.contains("Formatted text"))
}

@Test func assistantSeparatesProtectedTargets() throws {
    let a = try DesignTarget("Remove lockers from coach, never from gym.").editRequest()
    #expect(a == "Remove lockers from coach")
    let b = try DesignTarget("Keep serial on engine but delete serial from aircraft.").editRequest()
    #expect(b == "delete serial from aircraft.")
    let c = try DesignTarget("Don’t disable body on poll. Disable it on survey.").editRequest()
    #expect(c == "Disable body on survey.")
    #expect(DesignTarget(c).bodyToggle == false)
    #expect(DesignTarget("The body on survey").bodyToggle == nil)
    #expect(DesignTarget("Turn on the body for survey").bodyToggle == true)
    #expect(throws: DesignQuestion.self) { try DesignTarget("Do not remove guest.phone").editRequest() }
    #expect(throws: DesignQuestion.self) { try DesignTarget("On guest do not remove phone").editRequest() }
    #expect(try DesignTarget("Drop guest.nickname without touching host.").editRequest() == "Drop guest.nickname")
}

@Test func assistantRecognizesFieldRequests() {
    #expect(DesignTarget("Give event a mandatory picture named poster.").namedField == "poster")
    #expect(DesignTarget("Add a date called due and a file called proof.").namedField == nil)
    #expect(DesignTarget("Add a date named due. Add an image named cover.").namedField == nil)
    #expect(DesignTarget("Each editor needs an email address under the key contact.").namedField == "contact")
    #expect(DesignTarget("A parcel needs a receipt.").fieldAddition != nil)
    #expect(DesignTarget("Relabel parcel.amount to Price").fieldAddition == nil)
    #expect(DesignTarget("Create a permit with an expiration date named expires.").creationField == "Add an expiration date named expires.")
    #expect(DesignTarget("Create a studio with a gallery named hall.").creationField == nil)
    #expect(DesignTarget("Create a book with title and a date named published.").creationField == nil)
    let request = "Add starts as a date and time and address as text"
    #expect(FocusedPrompts(request: request).detail("starts", in: request) == "Add starts as a datetime")
}

@Test @MainActor func assistantDraftValidation() async throws {
    let book = SchemaChange(kind: "addEntity", entity: "book", label: "Book")
    let field = SchemaChange(kind: "addField", entity: "book", field: "pages", label: "Pages", type: "integer")
    let original = DesignDraft(plan: DesignPlan(), schema: [:])
    var progress: [Int] = []
    var attempts = 0
    var draft = try await original.batch("Build a library", generate: { prompt in
        attempts += 1
        if attempts == 1 { return [field] }
        #expect(prompt.contains("unknown entity"))
        return [book, book, field, field]
    }, report: { _, candidate in progress.append(candidate.plan.changes.count) })
    #expect(attempts == 2)
    #expect(progress.suffix(2) == [1, 2])
    #expect(original.plan.changes.isEmpty)
    #expect(draft.plan.changes == [book, field])
    var conflict = field
    conflict.type = "date"
    do {
        try await draft.append(conflict, request: "Add a date")
        Issue.record("Conflicting types must be rejected")
    } catch {}
    let remove = SchemaChange(kind: "removeField", entity: "book", field: "pages")
    do {
        try await draft.append(remove, request: "Add a cover")
        Issue.record("Unexpected removal accepted")
    } catch {}
    #expect(draft.schema["book"]?.properties?["pages"]?.type == "integer")
    let removed = try await draft.append(remove, request: "Remove pages")
    let repeated = try await draft.append(remove, request: "Remove pages")
    #expect(removed && !repeated)
    #expect(draft.plan.changes.count == 3)
}

@Test @MainActor func designerExamples() async throws {
    for example in DesignExample.allCases {
        let plan = DesignPlan(changes: example.changes)
        let schema = try await plan.validate()
        let key = try #require(plan.changes.first?.entity)
        let entity = try #require(schema[key])
        #expect(entity.fieldKeys.first == "title")
        #expect(entity.properties?["title"]?.required == true)
        for step in plan.changes.dropFirst() {
            let field = try #require(entity.properties?[step.field])
            #expect(field.type == step.type)
            if step.type == "enum" { #expect(field.values == step.options.components(separatedBy: ",")) }
        }
    }
}

@Test @MainActor func reviseDraftField() async throws {
    var plan = DesignPlan(changes: DesignExample.library.changes)
    let edit = SchemaChange(kind: "labelField", entity: "book", field: "pages", label: "Length")
    plan.changes.append(edit)
    let index = try #require(plan.draftFieldIndex(for: edit))
    var change = plan.changes[index]
    change.label = "Format"
    change.type = "enum"
    change.options = "print,audio"
    plan.apply(change, replacing: index)
    let revised = try await plan.validate()
    #expect(revised["book"]?.properties?["pages"]?.label == "Format")
    #expect(revised["book"]?.properties?["pages"]?.values == ["print", "audio"])
    change.kind = "removeField"
    plan.apply(change, replacing: index)
    let removed = try await plan.validate()
    #expect(removed["book"]?.properties?["pages"] == nil)
    #expect(DesignPlan().draftFieldIndex(for: edit) == nil)
}

@Test @MainActor func halyardDesignerSession() async throws {
    let caps = Renderers.components().caps + [editCap, navCap, manyCap, uploadCap]
    let editor = DesignSession(capabilities: caps.joined(separator: ","))
    let path = editor.destination.path(percentEncoded: false)
    try await DocumentCommand(op: "designer-open", destination: path, session: editor.id,
                              appName: "Library", temporaryDirectory: URL.temporaryDirectory.path).execute()
    defer {
        _ = try? DocumentCommand(op: "designer-close", session: editor.id).run()
        try? FileManager.default.removeItem(at: editor.destination)
    }
    func send(_ path: String, _ values: Props, action: ID = "save") async throws {
        let page = try await editor.page(path)
        var s = Submit(path: path, position: page.position, action: action)
        s.subject = action == "save" ? "form:edit" : nil
        s.values = values
        let result = try await editor.submit(s)
        try #require(result.outcome == "stored", "\(result)")
    }
    try await send("/design/new", ["label": .string("Book"), "body": .bool(true)])
    try await send("/design/field/book", ["label": .string("Cover"), "type": .string("image"), "required": .bool(true)])
    try await send("/design/field/book", ["label": .string("Price"), "type": .string("decimal"),
                                         "min": .number(0), "max": .number(100), "scale": .number(2), "required": .bool(true)])
    try await send("/design/entity/book", [:], action: "body")
    let state: DesignSession.State = try await editor.read("designer-read")
    #expect(state.changes.count == 4)
    #expect(state.features.contains { $0.id == "app.kanbans" })
    #expect(state.features.contains { $0.id == "sail.screens" })
    #expect(DesignTarget("Create a calendar called Schedule for task using deadline.").explicitTitle == "Schedule")
    #expect(!DesignTarget("Add a required file field called receipt").namesField("file"))
    let review = try await editor.page("/design/review")
    #expect((review.actions ?? []).contains { $0.id == "install" && $0.weight == "main" })
    #expect((review.actions ?? []).contains { $0.to == "/design/review/1" })
    let detail = try await editor.page("/design/review/1")
    #expect((detail.actions ?? []).contains { $0.to == "/design/field/book/cover" })
    #expect(state.schema["book"]?.properties?["price"]?.required == true)
    let preview = try await editor.page("/design/preview/book")
    #expect(preview.blocks.contains { $0.label == "Cover" })
    #expect(!preview.blocks.contains { $0.label == "Description" })
    let setting = SchemaChange.Setting(path: ["app","lists","reading"], operation: "view",
                                       value: #"{"entity":"book","label":"Reading","columns":["title"]}"#, navigate: true)
    let additions = state.changes + [
        SchemaChange(kind: "addField", entity: "book", field: "review", label: "Review", type: "markdown"),
        SchemaChange(kind: "configure", entity: "", setting: setting)
    ]
    try await DocumentCommand(op: "designer-accept", session: editor.id, body: JSONEncoder().encode(additions)).execute()
    try await send("/design/review", [:], action: "install")
    let session = UUID().uuidString.lowercased()
    try await DocumentCommand(op: "open", path: path, session: session).execute()
    defer { _ = try? DocumentCommand(op: "close", session: session).run() }
    let base = try #require(URL(string: "https://\(session).sail.invalid/api/halyard"))
    let client = try HalyardClient(base: base, caps: caps)
    _ = try await client.shell()
    let form = try await client.page("/s/main/form/book")
    let inputs = form.blocks.compactMap { Baseline.InputV1.decode($0.props) }
    #expect(!inputs.contains { $0.name == "content" })
    #expect(inputs.contains { $0.input == "file" && $0.name == "f:cover" })
    #expect(inputs.contains { $0.name == "p:price" && $0.required && $0.min == "0" && $0.max == "100" })
    #expect(inputs.contains { $0.name == "p:review" && $0.format == "markdown" })
    let png = try #require(Data(base64Encoded: "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="))
    let upload = try await client.upload(png, filename: "cover.png", mimeType: "image/png")
    var save = Submit(path: form.path, position: form.position, action: "save")
    save.subject = "form:save"
    save.values = ["p:title": .string("The Waves"), "p:price": .number(12.50), "f:cover": .string(upload)]
    let saved = try await client.submit(save)
    #expect(saved.outcome == "stored" && (saved.warnings ?? []).isEmpty, "\(saved)")
}

@Test @MainActor func designerRelationships() async throws {
    #expect(!DesignTarget("Add a text field called link").requestsLink)
    #expect(!DesignTarget("Remove the relationship").requestsLink)
    for many in [true, false] {
        let url = URL.temporaryDirectory.appending(path: UUID().uuidString + ".rela")
        defer { try? FileManager.default.removeItem(at: url) }
        var plan = DesignPlan(changes: [SchemaChange(kind: "addEntity", entity: "book", label: "Book"),
                                        SchemaChange(kind: "addEntity", entity: "writer", label: "Writer")])
        let schema = try await plan.validate()
        let request = DesignTarget(many ? "Link a book to many writers" : "Each book belongs to one writer")
        #expect(request.requestsLink)
        let edit = try #require(request.explicitLink(keys: ["writer", "book"], schema: schema))
        #expect(edit == SchemaChange.link(from: "book", to: "writer", many: many, schema: schema))
        plan.changes.append(edit)
        try await plan.validate(to: url)
        let path = url.path(percentEncoded: false)
        let reopened = try await DesignPlan(source: path).validate()
        #expect(reopened["book"]?.relationships.first?.many == many)
        #expect(reopened["writer"]?.relationships.first?.label == "Books")

        let session = UUID().uuidString.lowercased()
        try await DocumentCommand(op: "open", path: path, session: session).execute()
        defer { _ = try? DocumentCommand(op: "close", session: session).run() }
        let base = try #require(URL(string: "https://\(session).sail.invalid/api/halyard"))
        let client = try HalyardClient(base: base, caps: Renderers.components().caps)
        _ = try await client.shell()
        var writer = ""
        for key in ["writer", "book"] {
            let formPath = "/s/main/form/" + key
            let form = try await client.page(formPath)
            var create = Submit(path: formPath, position: form.position, action: "save")
            create.subject = "form:save"
            create.values = ["p:title": .string(key == "book" ? "The Waves" : "Virginia Woolf")]
            if key == "book" {
                let picker = try #require(form.blocks.compactMap { Baseline.InputV1.decode($0.props) }.first { $0.input == "relation" })
                #expect(picker.name == (many ? "r+:" : "r:") + "book_to_writer")
                create.values?[picker.name] = .string("writer:" + writer)
            }
            let saved = try await client.submit(create)
            #expect(saved.outcome == "stored")
            let list = try await client.page("/s/main/list/" + key)
            let row = try #require(list.blocks.last)
            if key == "writer" { writer = row.id.string }
        }
        try await DocumentCommand(op: "close", session: session).execute()
        try await DocumentCommand(op: "open", path: path, session: session).execute()
        let detail = try await client.page("/s/main/entity/writer/" + writer + "?panel=1")
        let data = String(decoding: try JSONEncoder().encode(detail), as: UTF8.self)
        #expect(data.contains("The Waves"))
    }
}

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
        let search = try #require(shell.search)
        #expect(search.hasPrefix("/s/main/search?"))
        let navigator = Navigator()
        navigator.start(shell)
        navigator.reset("/s/main/search")
        #expect(navigator.restoreTabHome())
        #expect(!navigator.restoreTabHome())
        #expect(navigator.currentPath == "/s/main/list/" + key)
        let menu = try await client.page("/s/main/_side")
        let ids = Set(menu.blocks.map { $0.id.string })
        #expect(ids.isDisjoint(with: ["spaces", "analysis", "settings", "remotes", "me"]))
        let list = try await client.page(try #require(shell.home))
        #expect(list.title == key.capitalized)
        #expect(shell.commands == menu.path)
        #expect(list.commands == menu.path)
        let creates = (menu.actions ?? []).filter { $0.commandHint()?.role == "create" }
        #expect(creates.count == (key == "tasks" ? 2 : 1))
        let primary = try #require(list.actions?.first { $0.id == "new" }?.commandHint())
        #expect(creates.contains { $0.commandHint()?.id == primary.id })
        var projectID: String?
        if key == "tasks" {
            let path = "/s/main/form/project"
            let project = try await client.page(path)
            var create = Submit(path: path, position: project.position, action: "save")
            create.subject = "form:save"
            create.values = ["p:title": .string("Spring launch"), "p:start": .string("2027-05-01"),
                             "p:deadline": .string("2027-05-15")]
            let saved = try await client.submit(create)
            #expect(saved.outcome == "stored")
            let projects = try await client.page("/s/main/list/projects")
            projectID = try #require(projects.blocks.first { $0.label == "Spring launch" }?.id.string)
        }
        let form = try await client.page("/s/main/form/entry")
        #expect((form.actions ?? []).contains { $0.id == "save" && $0.weight == "main" && $0.form == "form:save" })
        #expect((form.actions ?? []).contains { $0.id == "save_another" && $0.form == "form:save" })
        let inputs = form.blocks.filter { $0.type == Baseline.InputV1.typeName }.compactMap { Baseline.InputV1.decode($0.props) }
        let body = try #require(inputs.first { $0.name == "content" })
        #expect(body.input == "longtext" && body.format == "markdown")
        var submit = Submit(path: "/s/main/form/entry", position: form.position, action: "save")
        submit.subject = "form:save"
        submit.values = ["p:title": .string("First " + key)]
        submit.values?["content"] = .string("## Details\n\n**Saved**")
        switch key {
        case "tasks":
            let project = try #require(inputs.first { $0.input == "relation" })
            let id = try #require(projectID)
            submit.values?[project.name] = .string("project:" + id)
            submit.values?["p:start"] = .string("2027-05-05")
            let status = try #require(inputs.first { $0.name == "p:status" })
            #expect(status.input == "choice" && status.value == "todo")
            #expect(status.choices.map(\.value) == ["todo", "in_progress", "done"])
            #expect(inputs.contains { $0.name == "p:deadline" && $0.input == "date" })
            submit.values?["p:status"] = .string("in_progress")
            submit.values?["p:deadline"] = .string("2027-05-10")
        case "notes":
            #expect(inputs.contains { $0.name == "p:pinned" && $0.input == "boolean" })
            submit.values?["p:pinned"] = .bool(true)
            submit.values?["p:topic"] = .string("Ideas")
        case "recipes":
            #expect(inputs.contains { $0.name == "p:ingredients" && $0.input == "longtext" })
            #expect(inputs.filter { $0.input == "number" }.count == 2)
            submit.values?["p:ingredients"] = .string("Flour\nWater")
            submit.values?["p:servings"] = .number(2)
            submit.values?["p:minutes"] = .number(30)
        case "inventory":
            #expect(inputs.contains { $0.name == "p:purchased" && $0.input == "date" })
            #expect(inputs.contains { $0.name == "p:quantity" && $0.input == "number" && $0.value == "1" })
            submit.values?["p:quantity"] = .number(4)
            submit.values?["p:location"] = .string("Garage")
        case "contacts":
            #expect(inputs.contains { $0.name == "p:birthday" && $0.input == "date" })
            var invalid = submit
            invalid.values?["p:email"] = .string("not-an-address")
            let rejection = try await client.submit(invalid)
            #expect(rejection.outcome == "refused")
            submit.values?["p:email"] = .string("test@example.com")
            submit.values?["p:phone"] = .string("+31 06 0012")
        default: break
        }
        let outcome = try await client.submit(submit)
        if key == "tasks" {
            let board = try await client.page("/s/main/kanban/board")
            #expect(board.title == "Board")
            let projects = try await client.page("/s/main/list/projects")
            #expect(projects.title == "Projects")
            let timeline = try await client.page("/s/main/gantt/plan")
            #expect(timeline.title == "Timeline")
            let plan = String(decoding: try JSONEncoder().encode(timeline), as: UTF8.self)
            #expect(plan.contains("Spring launch") && plan.contains("First tasks"))
            let calendar = try await client.page("/s/main/calendar/deadlines")
            #expect(calendar.title == "Due dates")
        } else if key == "recipes" {
            let cookbook = try await client.page("/s/main/kanban/cookbook")
            #expect(cookbook.title == "Cookbook")
        } else if key == "notes" {
            let pinned = try await client.page("/s/main/list/pinned")
            #expect(pinned.blocks.contains { $0.label == "First notes" })
        } else {
            let schedule = try await client.page("/s/main/calendar/schedule")
            #expect(schedule.title == (key == "contacts" ? "Follow-ups" : "Warranties"))
        }
        #expect(outcome.outcome == "stored")
        let updated = try await client.page(try #require(shell.home))
        let data = try JSONEncoder().encode(updated)
        #expect(String(decoding: data, as: UTF8.self).contains("First " + key))
        if key == "tasks" {
            let row = try #require(updated.blocks.last)
            let detail = try await client.page("/s/main/entity/task/" + row.id.string + "?panel=1")
            let header = try #require(detail.blocks.first)
            #expect(header.label == "First tasks")
            let panel = String(decoding: try JSONEncoder().encode(detail), as: UTF8.self)
            #expect(panel.contains("Spring launch"))
            #expect(!panel.contains("part_of"))
            let record = try #require(Components.RecordV1.decode(header.props))
            #expect(!record.fields.contains { $0.field == "_kind" })
        }
        try await DocumentCommand(op: "close", session: session).execute()
        if key == "tasks" {
            let copy = dir.appending(path: "Planned.rela")
            var attempts = 0
            let draft = DesignPlan(source: path)
            let schema = try await draft.validate()
            let revised = try await draft.proposing("Add effort", schema: schema) { prompt in
                attempts += 1
                if attempts == 1 { return [SchemaChange(kind: "removeField", entity: "task", field: "deadline")] }
                #expect(prompt.contains("deadline") && prompt.contains("calendar"))
                return [SchemaChange(kind: "addField", entity: "task", field: "effort", label: "Effort", type: "integer")]
            }
            #expect(attempts == 2)
            let result = try await revised.validate(to: copy, name: "Planned")
            #expect(result["task"]?.properties?["effort"]?.type == "integer")
            #expect(result["task"]?.properties?["deadline"]?.type == "date")
            try await DocumentCommand(op: "open", path: copy.path, session: session).execute()
            let copiedList = try await client.page(try #require(shell.home))
            #expect(copiedList.blocks.contains { $0.label == "First tasks" })
            let copiedForm = try await client.page("/s/main/form/entry")
            #expect(copiedForm.blocks.contains { Baseline.InputV1.decode($0.props)?.name == "p:effort" })
            try await DocumentCommand(op: "close", session: session).execute()
            let original = try await draft.validate()
            #expect(original["task"]?.properties?["effort"] == nil)
        }
        try await DocumentCommand(op: "open", path: path, session: session).execute()
        let reopened = try await client.page(try #require(shell.home))
        let persisted = try JSONEncoder().encode(reopened)
        #expect(String(decoding: persisted, as: UTF8.self).contains("First " + key))
        let open = try #require(reopened.actions?.first { $0.id.string == "open" }?.to)
        let id = try #require(reopened.blocks.last?.id.string)
        let detail = try await client.page(open.replacingOccurrences(of: "{id}", with: id))
        let bodyBlock = try #require(detail.blocks.first { $0.id.string == "body" })
        let text = try #require(Components.TextV1.decode(bodyBlock.props))
        #expect(text.markdown.contains("**Saved**"))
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
    #expect(library.apps.map(\.source) == [.remote, .document])
    #expect(library.apps.last?.legacyNotes == true)
    #expect(library.apps.first?.legacyToken == true)
    #expect(library.last == library.apps.last?.id)

    var local = LibraryApp(name: "Tasks", icon: .tasks, source: .document)
    let copy = LibraryApp(name: "Work", icon: .tasks, source: .document)
    defer {
        try? FileManager.default.removeItem(at: local.folder)
        try? FileManager.default.removeItem(at: copy.folder)
    }
    try await library.install(local, template: .tasks, example: true)
    try await library.install(copy, from: local.file)
    #expect(local.file != copy.file)
    #expect(FileManager.default.contentsEqual(atPath: local.file.path, andPath: copy.file.path))
    #expect(library.uniqueName("Tasks") == "Tasks 2")
    #expect(library.uniqueName("Tasks", excluding: local.id) == "Tasks")
    #expect(library.uniqueName("tasks", excluding: copy.id) == "tasks 2")
    library.remember(local.id)
    func reload() -> AppLibrary { AppLibrary(defaults: defaults, legacyServer: nil, personalExists: false) }
    #expect(reload().last == local.id)
    local.customSymbol = "sailboat.fill"
    local.accent = .indigo
    local.hidden = true
    library.store(local)
    #expect(reload().last == nil)
    #expect(reload().hidden == [local])
    local.hidden = false
    library.store(local)
    #expect(reload().apps.count == 4)
    #expect(reload().last == nil)
}

@Test @MainActor func libraryWindowDestinations() throws {
    let defaults = UserDefaults(suiteName: UUID().uuidString)!
    let library = AppLibrary(defaults: defaults, legacyServer: nil, personalExists: false)
    let notes = LibraryApp(name: "Notes", icon: .notes, source: .document)
    let tasks = LibraryApp(name: "Tasks", icon: .tasks, source: .document)
    library.store(notes)
    library.store(LibraryApp(name: "Archived", icon: .document, source: .document, hidden: true))
    #expect(library.switchDestinations(from: notes.id).isEmpty)
    library.store(tasks)
    #expect(library.switchDestinations(from: notes.id) == [tasks])
    #expect(library.switchDestinations(from: tasks.id) == [notes])

    let first = LibraryWindowRequest(appID: notes.id)
    #expect(first != LibraryWindowRequest(appID: notes.id))
    let data = try JSONEncoder().encode(first)
    #expect(try JSONDecoder().decode(LibraryWindowRequest.self, from: data) == first)
}

@Test @MainActor func librarySymbols() {
    for group in AppearancePicker.groups {
        for symbol in group.1.split(separator: " ") {
            #expect(NSImage(systemSymbolName: String(symbol), accessibilityDescription: nil) != nil, "Missing symbol \(symbol)")
        }
    }
}

@Test func rejectUnsafeAddresses() {
    for address in ["http://example.org", "https://me@example.org", "https://example.org/?q=1",
                    "https://example.org/#path", "https://session.sail.invalid"] {
        #expect(throws: WorkspaceError.self) { try LibraryApp.server(address) }
    }
}
#endif
