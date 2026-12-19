import Foundation
import Halyard
import HalyardComponents
import HalyardUI
import Testing

@Test func serverAddress() throws {
    for s in ["https://example.com/team", "https://example.com/team/", "https://example.com/team/api/halyard"] {
        #expect(SailConnection.endpoint(try #require(URL(string: s)))?.absoluteString == "https://example.com/team/api/halyard")
    }
    #expect(SailConnection.endpoint(try #require(URL(string: "https://example.com/?token=bad"))) == nil)
}

@Test func localPageLinks() throws {
    let good = try #require(URL(string: "rela-sail://open/s/work/list/all?q=a%20b"))
    #expect(SailConnection.page(good) == "/s/work/list/all?q=a%20b")
    for s in ["rela-sail://other/page", "rela-sail://open//other/page", "rela-sail://user@open/path", "https://open/path"] {
        #expect(SailConnection.page(try #require(URL(string: s))) == nil)
    }
}

@Test(.enabled(if: ProcessInfo.processInfo.environment["SAIL_FIXTURE"] != nil))
@MainActor func sailFixture() async throws {
    let address = try #require(ProcessInfo.processInfo.environment["SAIL_FIXTURE"])
    let url = try #require(URL(string: address))
    let server = try #require(SailConnection.endpoint(url))
    let client = try HalyardClient(base: server, caps: Renderers.components().caps)
    _ = try await client.shell()
    let page = try await client.page("/entity/ticket/TKT-001")
    #expect(page.title == "Check the compass")
}
