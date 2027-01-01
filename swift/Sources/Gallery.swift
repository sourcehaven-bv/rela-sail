#if SAIL_GALLERY && PERSONAL
import SwiftUI
import HalyardComponents

/// Only compiled by the gallery runner. Each run has its own library,
/// separate bundle identifier, and copies of synthetic documents.
struct Gallery: View {
    private struct Story: Decodable {
        let id, app, fixture, route: String
        let reader: String?
    }

    #if os(macOS)
    nonisolated static let directory = URL(fileURLWithPath: ProcessInfo.processInfo.environment["SAIL_GALLERY_DIR"]!)
    #else
    nonisolated static let directory = URL.documentsDirectory
    #endif

    static var loaded = Set<String>()
    @State private var library = AppLibrary(defaults: UserDefaults(suiteName: UUID().uuidString)!)
    @State private var current: LibraryApp?
    @State private var detail: String?
    @State private var route = ""

    var body: some View {
        Group {
            if let current {
                LibraryWindow(library: library, requested: current.id)
                    .environment(\.galleryRoute, route)
                    #if os(macOS)
                    .environment(\.gallerySelection, detail)
                    #endif
                    .id(route)
            } else {
                Color.clear
            }
        }
        .task { await capture() }
    }

    private func capture() async {
        let dir = Self.directory
        do {
            let plan = try JSONDecoder().decode([Story].self, from: Data(contentsOf: dir.appending(path: "plan.json")))
            #if os(macOS)
            let activity = ProcessInfo.processInfo.beginActivity(options: .userInitiated, reason: "Capture Sail gallery")
            defer { ProcessInfo.processInfo.endActivity(activity) }
            NSApp.appearance = NSAppearance(named: .aqua)
            guard let window = NSApp.windows.first else { throw Failure.window }
            window.setContentSize(.init(width: 1100, height: 760))
            #endif
            var installed: [String: LibraryApp] = [:]
            for story in plan {
                if installed[story.fixture] == nil {
                    let app = LibraryApp(name: story.app.capitalized, icon: AppIcon(rawValue: story.app), source: .document)
                    try await library.install(app, from: dir.appending(path: story.fixture + ".rela"))
                    installed[story.fixture] = app
                }
                Self.loaded.removeAll()
                #if os(macOS)
                detail = story.reader == nil ? nil : story.route
                route = story.reader.map { "/s/main/list/" + $0 } ?? story.route
                #else
                route = story.route
                #endif
                current = installed[story.fixture]
                // Wait for this route, then let navigation and layout settle.
                let deadline = ContinuousClock.now + .seconds(20)
                while !Self.loaded.contains(where: { $0 == story.route || $0.hasPrefix(story.route + "?") }) {
                    guard ContinuousClock.now < deadline else {
                        throw WorkspaceError(message: "Timed out on " + story.id + ", loaded " + Self.loaded.sorted().joined(separator: ", "))
                    }
                    try await Task.sleep(for: .milliseconds(100))
                }
                try await Task.sleep(for: .milliseconds(850))
                #if os(macOS)
                guard let view = window.contentView?.superview,
                      let bitmap = view.bitmapImageRepForCachingDisplay(in: view.bounds) else { throw Failure.window }
                view.cacheDisplay(in: view.bounds, to: bitmap)
                guard let png = bitmap.representation(using: .png, properties: [:]) else { throw Failure.window }
                try png.write(to: dir.appending(path: story.id + ".png"), options: .atomic)
                #else
                // The driver captures the simulator including system chrome.
                let ready = dir.appending(path: "ready")
                try Data(story.id.utf8).write(to: ready, options: .atomic)
                while FileManager.default.fileExists(atPath: ready.path) {
                    try await Task.sleep(for: .milliseconds(100))
                }
                #endif
                current = nil
                try await Task.sleep(for: .milliseconds(350))
            }
            try Data().write(to: dir.appending(path: "done"))
        } catch {
            try? Data(String(describing: error).utf8).write(to: dir.appending(path: "failure"))
        }
        #if os(macOS)
        NSApp.terminate(nil)
        #endif
    }

    private enum Failure: Error { case window }
}

extension EnvironmentValues {
    @Entry var galleryRoute: String? = nil
}
#endif
