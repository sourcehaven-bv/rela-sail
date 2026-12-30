#if PERSONAL
import AppKit
import Halyard
import HalyardComponents
import HalyardUI
import SwiftUI
import Testing

@MainActor private func hostNavigation(_ view: some View) -> NSWindow {
    let frame = NSRect(x: 0, y: 0, width: 420, height: 360)
    let window = NSWindow(contentRect: frame, styleMask: [.borderless], backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.alphaValue = 0
    window.contentView = NSHostingView(rootView: view.frame(width: frame.width, height: frame.height))
    window.orderFrontRegardless()
    return window
}

@MainActor private func waitForNavigation(_ ready: () -> Bool) async throws {
    for _ in 0..<200 {
        if ready() { return }
        try await Task.sleep(for: .milliseconds(20))
    }
    #expect(ready())
}

@Test @MainActor func onlySlowProgressAppears() async throws {
    var appearances: [String] = []
    let window = hostNavigation(DelayedProgress { Text("Quick").onAppear { appearances.append("quick") } })
    defer { window.close() }
    window.contentView = NSHostingView(rootView: DelayedProgress {
        Text("Slow").onAppear { appearances.append("slow") }
    })
    #expect(appearances.isEmpty)
    try await waitForNavigation { !appearances.isEmpty }
    #expect(appearances == ["slow"])
}

@MainActor @Observable private final class PaneProbe {
    var path = "/first"
    var visible = Set<String>()
    var requests: [String] = []
    var pending: CheckedContinuation<Void, Never>?

    func load(_ path: String) async -> Page {
        requests.append(path)
        if path == "/slow" { await withCheckedContinuation { pending = $0 } }
        var page = Page(path: path, title: path, position: "1")
        page.blocks = [Block(id: "row", type: "halyard.entry@1", label: path)]
        return page
    }
}

private struct NavigationProbe: View {
    let probe: PaneProbe
    var body: some View {
        let path = probe.path
        var renderers = Renderers.components()
        renderers.block(Baseline.EntryV1.self, ownControls: true) { _ in
            Text(path)
                .onAppear { probe.visible.insert(path) }
                .onDisappear { probe.visible.remove(path) }
        }
        return PagePane(path: path, revision: 0, renderers: renderers,
                        load: { await probe.load($0) }, submit: { _ in throw CancellationError() },
                        navigate: { _, _ in })
    }
}

@Test @MainActor func paneKeepsPreviousPageAndDropsLateResponse() async throws {
    let probe = PaneProbe()
    let window = hostNavigation(NavigationProbe(probe: probe))
    defer { window.close() }
    try await waitForNavigation { probe.visible == ["/first"] }
    probe.path = "/slow"
    try await waitForNavigation { probe.pending != nil }
    #expect(probe.visible == ["/first"])
    probe.path = "/last"
    try await waitForNavigation { probe.visible == ["/last"] }
    probe.pending?.resume()
    try await Task.sleep(for: .milliseconds(100))
    #expect(probe.visible == ["/last"])
    #expect(probe.requests == ["/first", "/slow", "/last"])
}
#endif
