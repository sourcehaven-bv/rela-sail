#if PERSONAL
import Foundation
import HalyardSettings
import Observation
import UniformTypeIdentifiers

extension UTType {
    static let relaDocument = UTType(importedAs: "com.sourcehaven.rela.document", conformingTo: .data)
}

enum AppIcon: String, Codable, CaseIterable {
    case notes, tasks, recipes, contacts, inventory, document, remote

    var symbol: String {
        switch self {
        case .notes: "note.text"
        case .tasks: "checklist"
        case .recipes: "fork.knife"
        case .contacts: "person.2.fill"
        case .inventory: "shippingbox.fill"
        case .document: "square.grid.2x2.fill"
        case .remote: "building.2.fill"
        }
    }

    var description: String {
        switch self {
        case .notes: "Write notes, group them by topic and pin favorites."
        case .tasks: "Plan projects with a board, calendar and timeline."
        case .recipes: "Save ingredients and instructions in a cookbook."
        case .contacts: "Keep contact details and schedule follow-ups."
        case .inventory: "Track quantities, locations and warranty dates."
        case .document: "Install a copy of a .rela file"
        case .remote: "Use an existing online app"
        }
    }

    static let templates: [Self] = [.notes, .tasks, .recipes, .contacts, .inventory]
}

enum AppAccent: String, Codable, CaseIterable {
    case red, orange, yellow, green, mint, teal, cyan, blue, indigo, purple, pink, brown
}

#if os(macOS)
// SwiftUI reuses windows with equal request values. Each explicit open
// needs its own identity, even when two windows start in the same app.
struct LibraryWindowRequest: Codable, Hashable {
    let appID: UUID
    var windowID = UUID()
}

#endif

struct LibraryApp: Identifiable, Codable, Equatable {
    enum Source: String, Codable { case document, personal, remote }
    var id = UUID()
    var name: String
    var icon: AppIcon
    var source: Source
    var endpoint: URL?
    var legacyToken = false
    var hidden = false
    var customSymbol: String?
    var accent: AppAccent?
    var cloudZone: String?
    var syncEnabled: Bool?
    var legacyNotes: Bool?
    static let oldFolder = URL.applicationSupportDirectory.appending(path: "Sail/Personal")

    func prepareDocument() async throws {
        guard legacyNotes == true, !FileManager.default.fileExists(atPath: file.path(percentEncoded: false)) else { return }
        try await DocumentCommand(op: "migrate-personal",
                                  path: Self.oldFolder.appending(path: "Personal.rela").path(percentEncoded: false),
                                  destination: folder.path(percentEncoded: false)).execute()
    }

    var symbol: String { customSymbol ?? icon.symbol }

    var folder: URL { URL.applicationSupportDirectory.appending(path: "Sail/Apps/" + id.uuidString) }
    var file: URL { folder.appending(path: "App.rela") }
    var keychain: KeychainStore {
        KeychainStore(service: "com.sourcehaven.sail.token" + (legacyToken ? "" : "." + id.uuidString))
    }

    static func server(_ address: String) throws -> URL {
        guard let raw = URL(string: address.trimmingCharacters(in: .whitespacesAndNewlines)),
              allowedServer(raw), let endpoint = SailConnection.endpoint(raw),
              allowedServer(endpoint), endpoint.host?.lowercased().hasSuffix(".sail.invalid") == false else {
            throw WorkspaceError(message: "Use an HTTPS address without credentials or a query. HTTP is available on localhost.")
        }
        return endpoint
    }
}

@MainActor @Observable
final class AppLibrary {
    private let defaults: UserDefaults
    private let key = "appLibrary.v1"
    private(set) var entries: [LibraryApp] = []
    private(set) var last: UUID?
    private(set) var loadError: String?
    var apps: [LibraryApp] { entries.filter { !$0.hidden } }
    func switchDestinations(from current: UUID) -> [LibraryApp] {
        entries.filter { !$0.hidden && $0.id != current }
    }
    var hidden: [LibraryApp] { entries.filter(\.hidden) }

    private func upgradeNotes() {
        for index in entries.indices where entries[index].source == .personal {
            entries[index].source = .document
            entries[index].legacyNotes = true
            if FileManager.default.fileExists(atPath: LibraryApp.oldFolder.appending(path: "account").path(percentEncoded: false)) {
                entries[index].cloudZone = "PersonalV1"
            }
            persist()
        }
    }

    init(defaults: UserDefaults = .standard, legacyServer: URL?, personalExists: Bool) {
        self.defaults = defaults
        if let data = defaults.data(forKey: key) {
            do {
                entries = try JSONDecoder().decode([LibraryApp].self, from: data)
                upgradeNotes()
                if let id = defaults.string(forKey: "lastSailApp") { last = UUID(uuidString: id) }
            } catch {
                loadError = "Sail could not read your app library. Your documents are still on this device."
            }
            return
        }
        if let server = legacyServer, let url = try? LibraryApp.server(server.absoluteString) {
            entries.append(LibraryApp(name: url.host ?? "Remote", icon: .remote, source: .remote,
                                      endpoint: url, legacyToken: true))
        }
        if personalExists {
            entries.append(LibraryApp(name: "Personal notes", icon: .notes, source: .personal))
        }
        upgradeNotes()
        remember(defaults.bool(forKey: "personalWorkspace") ? apps.last?.id : apps.first?.id)
        persist()
    }

    func remember(_ id: UUID?) {
        last = id
        defaults.set(id?.uuidString ?? "library", forKey: "lastSailApp")
    }

    private func persist() {
        guard loadError == nil else { return }
        do { defaults.set(try JSONEncoder().encode(entries), forKey: key) }
        catch { loadError = error.localizedDescription }
    }

    func store(_ app: LibraryApp) {
        if let index = entries.firstIndex(where: { $0.id == app.id }) { entries[index] = app }
        else { entries.append(app) }
        if app.hidden && last == app.id { remember(nil) }
        persist()
    }

    func uniqueName(_ base: String, excluding id: UUID? = nil) -> String {
        var name = base
        var n = 2
        while entries.contains(where: { $0.id != id && $0.name.localizedCaseInsensitiveCompare(name) == .orderedSame }) {
            name = "\(base) \(n)"
            n += 1
        }
        return name
    }

    func install(_ app: LibraryApp, template: AppIcon? = nil, example: Bool = false, from file: URL? = nil) async throws {
        guard app.source == .document, !entries.contains(where: { $0.id == app.id }) else {
            throw WorkspaceError(message: "Choose a new app.")
        }
        try await Task.detached {
            let fm = FileManager.default
            try fm.createDirectory(at: app.folder.deletingLastPathComponent(), withIntermediateDirectories: true)
            try fm.createDirectory(at: app.folder, withIntermediateDirectories: false)
            do {
                if let file {
                    let access = file.startAccessingSecurityScopedResource()
                    defer { if access { file.stopAccessingSecurityScopedResource() } }
                    var coordinationError: NSError?
                    var copyError: Error?
                    NSFileCoordinator().coordinate(readingItemAt: file, options: [], error: &coordinationError) { url in
                        do {
                            guard url.pathExtension.lowercased() == "rela",
                                  try url.resourceValues(forKeys: [.isRegularFileKey, .isSymbolicLinkKey]).isRegularFile == true,
                                  try url.resourceValues(forKeys: [.isSymbolicLinkKey]).isSymbolicLink != true else {
                                throw WorkspaceError(message: "Choose a .rela document.")
                            }
                            try DocumentCommand(op: "copy", path: url.path(percentEncoded: false),
                                                destination: app.file.path(percentEncoded: false)).run()
                        } catch { copyError = error }
                    }
                    if let error = coordinationError ?? copyError { throw error }
                } else if let template {
                    try DocumentCommand(op: "create", path: app.file.path(percentEncoded: false),
                                        template: template.rawValue).run()
                    if template == .tasks, example { try await addExampleProject(to: app.file) }
                }
                try DocumentCommand(op: "inspect", path: app.file.path(percentEncoded: false)).run()
            } catch {
                try? fm.removeItem(at: app.folder)
                throw error
            }
        }.value
        store(app)
    }
}
#endif
