import Halyard
import SwiftUI

/// Match the navigation delay for short-lived work outside the screen stack.
/// Put the entire indicator (including its material or label) inside the gate.
public struct DelayedProgress<Content: View>: View {
    private let content: Content
    @State private var visible = false

    public init(@ViewBuilder content: () -> Content) { self.content = content() }

    public var body: some View {
        ZStack {
            if visible { content.transition(.opacity) }
        }
        .task {
            do {
                try await Task.sleep(for: LoadingSign.delay)
                try Task.checkCancellation()
                withAnimation(.easeIn(duration: 0.15)) { visible = true }
            } catch { return }
        }
        .onDisappear { visible = false }
    }
}

public extension PageView {
    /// Prepare a static pane's actual session before swapping views. Its
    /// watcher sees the confirmed page immediately, without a second fetch.
    @MainActor static func prepared(path: String, client: any SessionClient, renderers: Renderers,
                                    navigate: @escaping (String, Bool) -> Void) async throws -> PageView {
        let session = PageSession(client: client, path: path, options: renderers.optimisticOptions)
        try await session.load()
        try Task.checkCancellation()
        return PageView(path: path, client: client, renderers: renderers, epoch: 0, session: session,
                        hooks: ScreenHooks(navigate: { n, gone in
                            if let to = n.to, !to.isEmpty { navigate(to, gone) }
                        }), onGone: { _ in })
    }
}
