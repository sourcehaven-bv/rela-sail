import Halyard
import HalyardUI
import SwiftUI

/// A self-contained, static Halyard page for an inspector or detail column.
/// Changing the path or revision replaces the entire form session, including
/// unsaved input. The host owns navigation and supplies the revision.
public struct PagePane: View {
    private struct Key: Hashable {
        let path: String
        let revision: Int
    }

    private let key: Key
    private let showsTitle: Bool
    private let renderers: Renderers
    private let client: Snapshot
    private let navigate: (String, Bool) -> Void
    @State private var page: Page?
    @State private var failure: String?

    public init(path: String, revision: Int, renderers: Renderers, showsTitle: Bool = false,
                load: @escaping @Sendable (String) async throws -> Page,
                submit: @escaping @Sendable (Submit) async throws -> Outcome,
                navigate: @escaping (String, Bool) -> Void) {
        key = Key(path: path, revision: revision)
        self.renderers = renderers
        self.showsTitle = showsTitle
        client = Snapshot(load: load, save: submit)
        self.navigate = navigate
    }

    public var body: some View {
        Group {
            if let page, page.path == key.path {
                VStack(alignment: .leading, spacing: 0) {
                    if showsTitle {
                        Text(verbatim: page.title).font(.title2.bold()).padding()
                        Divider()
                    }
                    PageView(path: key.path, client: client.withPage(page), renderers: renderers, navigate: navigate)
                        .id(key)
                }
            } else if let failure {
                ContentUnavailableView("Unable to load page", systemImage: "exclamationmark.triangle",
                                       description: Text(verbatim: failure))
            } else {
                ProgressView()
            }
        }
        .task(id: key) {
            page = nil
            failure = nil
            do {
                let loaded = try await client.page(key.path)
                try Task.checkCancellation()
                guard loaded.path == key.path else { throw URLError(.badServerResponse) }
                page = loaded
            } catch {
                if !Task.isCancelled { failure = error.localizedDescription }
            }
        }
    }

    // The primary page is immutable for one revision. A form requesting data from another
    // path must ask the provider for that path.
    struct Snapshot: SessionClient {
        let load: @Sendable (String) async throws -> Page
        let save: @Sendable (Submit) async throws -> Outcome

        func withPage(_ page: Page) -> Snapshot {
            Snapshot(load: { path in
                if path == page.path { return page }
                return try await load(path)
            }, save: save)
        }

        func page(_ path: String) async throws -> Page { try await load(path) }
        func submit(_ s: Submit) async throws -> Outcome { try await save(s) }
        func stream(path: String, position: String, onOpen: @escaping @Sendable () async -> Void,
                    onFrame: @escaping @Sendable (Frame) async throws -> Void) async throws -> StreamEnd { .static }
    }
}
