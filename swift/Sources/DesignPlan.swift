#if PERSONAL
import Foundation
#if canImport(FoundationModels)
import FoundationModels
#endif

struct SchemaChange: Codable, Equatable, Sendable {
    var kind: String
    var entity: String
    var field = ""
    var label = ""
    var type = "string"
    var options = ""
    var relation: Relation?
    var body: Bool?
    var rules: Rules?
    var space: String?
    var setting: Setting?

    struct Setting: Codable, Equatable, Sendable {
        var path: [String]
        var operation: String
        var value: String
        var suggested: Bool?
        var navigate: Bool?
        var space: String?
    }

    struct Rules: Codable, Equatable, Sendable {
        var required: Bool
        var unique: Bool
        var min: Int?
        var max: Int?
        var scale: Int?
    }

    struct Relation: Codable, Equatable, Sendable {
        var key: String
        var target: String
        var inverse: String
        var many: Bool
    }

    static func link(from source: String, to target: String, many: Bool, schema: DesignSchema) -> Self {
        let single = schema[target]?.label ?? target
        let label = many ? (schema[target]?.plural ?? single + "s") : single
        let inverse = schema[source]?.plural ?? (schema[source]?.label ?? source) + "s"
        let key = String(source.prefix(18)) + "_to_" + String(target.prefix(18))
        return Self(kind: "addRelation", entity: source, label: label,
                    relation: Relation(key: key, target: target, inverse: inverse, many: many))
    }

    var summary: String {
        if let setting {
            return setting.operation.capitalized + " " + setting.path.joined(separator: " › ")
        }
        if let relation {
            return "Link \(entity) → \(relation.many ? "many" : "one") \(relation.target) · \(label) / \(relation.inverse)"
        }
        return switch kind {
        case "body": "Notes section on \(entity) · " + (body == true ? "On" : "Off")
        case "addEntity": "Add \(label) (\(entity))"
        case "removeEntity": "Remove \(entity) and its forms and lists"
        case "removeField": "Remove \(entity).\(field)"
        case "labelField": "Relabel \(entity).\(field) to \(label)"
        default: "Add \(entity).\(field) as \(label) · \(type == "enum" ? options : type == "markdown" ? "Formatted text" : type)"
        }
    }
}

struct DesignEntity: Decodable, Sendable {
    struct Field: Decodable, Sendable {
        let type: String?
        let label: String?
        let required: Bool?
        let values: [String]?
        let labels: [String: String]?
    }
    let label: String?
    let properties: [String: Field]?
    let plural: String?
    struct Link: Decodable, Sendable, Identifiable {
        let key: String
        let targets: [String]?
        let label: String?
        let incoming: Bool
        let many: Bool
        var id: String { key + (incoming ? ":in" : ":out") }
    }
    private let links: [Link]?
    var relationships: [Link] { (links ?? []).sorted { $0.id < $1.id } }
    enum CodingKeys: String, CodingKey {
        case label, properties
        case plural = "label_plural"
        case links = "designer_relations"
    }
}
typealias DesignSchema = [String: DesignEntity]

struct DesignPlan: Sendable {
    var source: String?
    var changes: [SchemaChange] = []

    // Only fields created in this draft can change type without a data migration.
    func draftFieldIndex(for edit: SchemaChange) -> Int? {
        guard edit.kind == "labelField" else { return nil }
        return changes.lastIndex { $0.kind == "addField" && $0.entity == edit.entity && $0.field == edit.field }
    }

    mutating func apply(_ change: SchemaChange, replacing index: Int?) {
        guard let index else { changes.append(change); return }
        let original = changes[index]
        changes = changes.enumerated().compactMap { offset, step in
            if offset == index { return change.kind == "removeField" ? nil : change }
            if offset > index && step.kind == "labelField" &&
                step.entity == original.entity && step.field == original.field { return nil }
            return step
        }
    }

    @discardableResult
    func validate(to destination: URL? = nil, name: String? = nil) async throws -> DesignSchema {
        try await Task.detached {
            let cmd = DocumentCommand(op: "design", path: source, destination: destination?.path(percentEncoded: false),
                                      body: try JSONEncoder().encode(changes), appName: name,
                                      temporaryDirectory: URL.temporaryDirectory.path(percentEncoded: false))
            return try JSONDecoder().decode(DesignSchema.self, from: cmd.run().data ?? Data())
        }.value
    }

    // Only keys and types are needed. Never include records or document text.
    @MainActor func proposing(_ request: String, schema: DesignSchema,
                   generate: (String) async throws -> [SchemaChange]) async throws -> DesignPlan {
        let shape = schema.keys.sorted().map { key in
            let fields = schema[key]?.properties ?? [:]
            return key + ": " + fields.keys.sorted().map { $0 + " " + (fields[$0]?.type ?? "") }.joined(separator: ", ")
        }.joined(separator: "\n")
        let prompt = "Existing schema (empty means new app)\n\(shape)\nRequest\n\(request)"
        var correction = ""
        for attempt in 1...3 {
            try Task.checkCancellation()
            let edits = try await generate(prompt + correction)
            var draft = self
            draft.changes += edits
            do {
                guard !edits.isEmpty else { throw WorkspaceError(message: "No changes proposed.") }
                try await draft.validate()
                return draft
            } catch {
                if attempt == 3 { throw error }
                let previous = String(decoding: try JSONEncoder().encode(edits), as: UTF8.self)
                correction = "\nRejected changes: \(previous)\n\(error.localizedDescription)\nReturn a corrected complete plan."
            }
        }
        throw WorkspaceError(message: "Could not validate the proposed changes.")
    }
}

#if canImport(FoundationModels)
@available(macOS 26, iOS 26, *)
@Generable
struct ProposedEdit {
    @Guide(.anyOf(["addEntity", "addField", "labelField", "removeField", "removeEntity"]))
    var kind: String
    @Guide(description: "Singular entity key, lowercase snake_case")
    var entity: String
    @Guide(description: "Lowercase field key or empty for entity operations")
    var field: String
    @Guide(description: "Display label, singular for entities")
    var label: String
    @Guide(.anyOf(["string", "date", "integer", "boolean", "enum", "image", "file", "decimal", "datetime", "url", "email", "tags", "textarea", "markdown", "rrule", "currency", "rows", "choices", "external_ref"]))
    var type: String
    @Guide(description: "For enum or choices use comma-separated keys. Currency takes a three-letter currency code. Rows take column:type pairs. External references take the system key.")
    var options: String
}

@available(macOS 26, iOS 26, *)
@Generable
private struct Proposal {
    @Guide(.count(1...16))
    var edits: [ProposedEdit]
}

@available(macOS 26, iOS 26, *)
enum DesignAssistant {
    static let instructions = """
        Plan only the requested changes to a rela app. Add each new entity before its fields.
        Each entity automatically has a required title field and a Markdown body. Never add those.
        Use an enum for a fixed choice with at least two unique options. Reuse existing keys exactly.
        Only remove something when explicitly requested. Do not invent relationships or unrelated fields.
        """

    static func checkAvailability() throws {
        let model = SystemLanguageModel.default
        guard model.isAvailable else {
            let reason: String
            switch model.availability {
            case .unavailable(.modelNotReady): reason = "The on-device model isn’t ready yet. Try again later."
            case .unavailable(.appleIntelligenceNotEnabled): reason = "Enable Apple Intelligence in Settings to use suggestions."
            default: reason = "Apple Intelligence isn’t available on this device."
            }
            throw WorkspaceError(message: reason + " You can still edit manually.")
        }
    }

    static func generate(_ prompt: String) async throws -> [SchemaChange] {
        try checkAvailability()
        let session = LanguageModelSession(model: .default, instructions: instructions)
        let result = try await session.respond(to: prompt, generating: Proposal.self)
        return result.content.edits.map(\.change)
    }
}

@available(macOS 26, iOS 26, *)
extension ProposedEdit {
    var change: SchemaChange {
        SchemaChange(kind: kind, entity: entity, field: field, label: label, type: type, options: options)
    }
}
#endif
#endif
