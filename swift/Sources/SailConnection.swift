import Foundation
import Halyard

enum SailConnection {
    // ServerSettings checks scheme, credentials and loopback policy.
    static func endpoint(_ url: URL) -> URL? {
        guard url.query == nil, url.fragment == nil else { return nil }
        if url.path.hasSuffix("/api/halyard") { return url }
        return url.appending(path: "api/halyard")
    }

    // Links may choose a page, never a server or credentials.
    static func page(_ url: URL) -> String? {
        guard let parts = URLComponents(url: url, resolvingAgainstBaseURL: false),
              parts.scheme == "rela-sail", parts.host == "open",
              parts.port == nil, parts.user == nil, parts.password == nil, parts.fragment == nil
        else { return nil }
        let path = parts.percentEncodedPath + (parts.percentEncodedQuery.map { "?" + $0 } ?? "")
        return validPath(path) ? path : nil
    }
}
