#if PERSONAL
import SwiftUI

enum DesignExample: String, CaseIterable {
    case library = "Library", trips = "Trips", garden = "Garden"

    var symbol: String {
        switch self {
        case .library: "books.vertical.fill"
        case .trips: "airplane"
        case .garden: "leaf.fill"
        }
    }

    var accent: AppAccent {
        switch self {
        case .library: .indigo
        case .trips: .orange
        case .garden: .green
        }
    }

    var detail: String {
        switch self {
        case .library: "Books and reading"
        case .trips: "Dates and places"
        case .garden: "Plants and watering"
        }
    }

    var changes: [SchemaChange] {
        let entity: String
        let fields: [(String, String, String, String)]
        switch self {
        case .library:
            entity = "book"
            fields = [("author", "Author", "string", ""), ("published", "Published", "date", ""),
                      ("status", "Status", "enum", "unread,reading,read"), ("pages", "Pages", "integer", "")]
        case .trips:
            entity = "trip"
            fields = [("destination", "Destination", "string", ""), ("departure", "Departure", "date", ""),
                      ("return_date", "Return date", "date", ""), ("booked", "Booked", "boolean", "")]
        case .garden:
            entity = "plant"
            fields = [("location", "Location", "string", ""), ("last_watered", "Last watered", "date", ""),
                      ("sunlight", "Sunlight", "enum", "shade,partial,full")]
        }
        return [SchemaChange(kind: "addEntity", entity: entity, label: entity.capitalized)] + fields.map {
            SchemaChange(kind: "addField", entity: entity, field: $0.0, label: $0.1, type: $0.2, options: $0.3)
        }
    }
}

extension DesignEntity {
    var fieldKeys: [String] {
        let keys = (properties ?? [:]).keys
        return (keys.contains("title") ? ["title"] : []) + keys.filter { $0 != "title" }.sorted()
    }
}
#endif
