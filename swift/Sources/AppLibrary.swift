#if PERSONAL
import Foundation
import HalyardSettings
import Observation
import UniformTypeIdentifiers

extension UTType {
    static let relaDocument = UTType(importedAs: "com.sourcehaven.rela.document", conformingTo: .data)
}

struct Starter: Decodable, Sendable {
    struct Example: Decodable, Sendable {
        let label, detail: String
    }
    let key, symbol, description: String
    let accent: AppAccent
    let example: Example?
}

struct AppIcon: RawRepresentable, Codable, Hashable, Sendable {
    let rawValue: String
    static let document = Self(rawValue: "document")
    static let remote = Self(rawValue: "remote")

    private static let catalog: [Starter] = {
        do {
            let reply = try DocumentCommand(op: "templates").run()
            return try JSONDecoder().decode([Starter].self, from: reply.data ?? Data())
        } catch {
            assertionFailure("Cannot load starter catalog: \(error)")
            return []
        }
    }()

    static var templates: [Self] { catalog.map { Self(rawValue: $0.key) } }
    var starter: Starter? { Self.catalog.first { $0.key == rawValue } }
    var symbol: String { starter?.symbol ?? (self == .remote ? "building.2.fill" : "square.grid.2x2.fill") }
    var description: String {
        starter?.description ?? (self == .remote ? "Use an existing online app" : "Install a copy of a .rela file")
    }
    var defaultAccent: AppAccent { starter?.accent ?? (self == .remote ? .purple : .teal) }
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
    enum Source: String, Codable { case document, remote }
    var id = UUID()
    var name: String
    var icon: AppIcon
    var source: Source
    var endpoint: URL?
    var hidden = false
    var customSymbol: String?
    var accent: AppAccent?
    var cloudZone: String?
    // CloudKit zone names are unique only within an owner's database.
    var shareOwner: String?
    var isParticipant: Bool { shareOwner != nil }
    var syncEnabled: Bool?
    var symbol: String { customSymbol ?? icon.symbol }

    #if SAIL_GALLERY
    var folder: URL { Gallery.directory.appending(path: "Apps/" + id.uuidString) }
    #else
    var folder: URL { URL.applicationSupportDirectory.appending(path: "Sail/Apps/" + id.uuidString) }
    #endif
    var file: URL { folder.appending(path: "App.rela") }
    var keychain: KeychainStore {
        KeychainStore(service: "com.sourcehaven.sail.token." + id.uuidString)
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

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        if let data = defaults.data(forKey: key) {
            do {
                entries = try JSONDecoder().decode([LibraryApp].self, from: data)
                if let id = defaults.string(forKey: "lastSailApp") { last = UUID(uuidString: id) }
            } catch {
                loadError = "Sail could not read your app library. Your documents are still on this device."
            }
        }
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
                                        template: template.rawValue, example: example,
                                        joining: app.cloudZone.map { $0 != app.id.uuidString }).run()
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
