#if PERSONAL
import Foundation

// Restrict the question's context, leaving every decision to the same generated
// response types as the original wizard. Inputs are user text and schema keys.
struct FocusedPrompts {
    let request: String

    static let instructions = """
        Extract database design decisions from the user's words. An entity is a kind of record.
        A field is a property of one record. A key is the stable lowercase snake_case identifier.
        A label is the name shown to people. Follow the examples for format, using only the user's data.
        """

    func entities(_ schema: DesignSchema) -> String {
        let catalog = schema.keys.sorted().map { key in
            let fields = (schema[key]?.properties ?? [:]).keys.sorted().joined(separator: ", ")
            return "\(key) has fields [\(fields)]"
        }.joined(separator: "\n")
        return """
            Identify record types. Put the owners of field changes and new record types in targets.
            Put only entire record types explicitly being deleted in deletions. Use [] for an empty list.
            Examples:
            "Create a Pet (pet) with name and age" -> {"targets":["pet"],"deletions":[]}
            "Add a phone number to supplier" -> {"targets":["supplier"],"deletions":[]}
            "Remove color from car and delete the garage entity" -> {"targets":["car"],"deletions":["garage"]}
            "Route (route) needs distance. Stop (stop) needs address." -> {"targets":["route","stop"],"deletions":[]}
            Existing schema:
            \(catalog.isEmpty ? "(empty)" : catalog)
            User request: \(request)
            """
    }

    private func mentions(_ key: String, in text: String) -> Bool {
        text.lowercased().split { !$0.isLetter && !$0.isNumber && $0 != "_" }.contains(Substring(key))
    }

    // Keep dotted field references intact. Split a conjunction only when each
    // side explicitly names its own entity, so lists of fields stay together.
    func excerpt(for entity: String, owners: Set<String>) -> String {
        let sentences = request.replacingOccurrences(of: ". ", with: "\n")
            .split(whereSeparator: { $0 == "\n" || $0 == ";" }).map(String.init)
        var kept: [String] = []
        var previous: Set<String> = []
        for sentence in sentences {
            let parts = sentence.components(separatedBy: " and ")
            let groups = parts.map { part in owners.filter { mentions($0, in: part) } }
            let named = Set(groups.flatMap { $0 })
            if named.count > 1 && groups.allSatisfy({ !$0.isEmpty }) {
                for (part, group) in zip(parts, groups) where group.contains(entity) {
                    let verb = sentence.split(separator: " ").first.map(String.init) ?? ""
                    let inheritVerb = !sentence.hasPrefix(part) && verb.lowercased() == "add"
                    kept.append(inheritVerb ? verb + " " + part : part)
                }
            } else if named.contains(entity) || (named.isEmpty && previous == [entity]) {
                kept.append(sentence)
            }
            if !named.isEmpty { previous = named }
        }
        return kept.isEmpty ? request : kept.joined(separator: ". ")
    }

    func fields(_ entity: String, keys: [String], context: String) -> String {
        """
        Extract field changes for one record type. Each item has a key, action and label.
        Use add for new fields, remove for dropped fields and relabel for a changed display name.
        The label is empty except when relabeling. The system supplies title and notes automatically.
        Examples:
        "On pet add age (integer) and name (text)" -> [{"key":"age","action":"add","label":""},{"key":"name","action":"add","label":""}]
        "Remove color from car" -> [{"key":"color","action":"remove","label":""}]
        "Change the label of pet.name to Nickname" -> [{"key":"name","action":"relabel","label":"Nickname"}]
        Record type: \(entity)
        Existing keys: \(keys)
        User excerpt: \(context)
        """
    }

    // Preserve the complete parenthesized description, including commas in
    // choices. For prose, keep the clause containing the field.
    func detail(_ key: String, in context: String) -> String {
        let pattern = "\\b" + NSRegularExpression.escapedPattern(for: key) + "\\s*\\([^()]*\\)"
        if let match = context.range(of: pattern, options: [.regularExpression, .caseInsensitive]) {
            return String(context[match])
        }
        let fragments = context.replacingOccurrences(of: "date and time", with: "datetime", options: .caseInsensitive)
            .replacingOccurrences(of: " and ", with: "\n")
            .replacingOccurrences(of: ". ", with: "\n").split(separator: "\n").map(String.init)
        return fragments.first { mentions(key, in: $0) } ?? context
    }

    func type(_ key: String, detail: String) -> String {
        """
        Classify one field. Use the explicitly stated type when provided.
        Examples:
        photo (image) -> image
        attachment (file) -> file
        amount (decimal) -> decimal
        appointment (date and time) -> datetime
        quantity (integer) -> integer
        enabled (boolean) -> boolean
        renewal (date) -> date
        size (choice: small, large) -> enum
        address (text) -> string
        Field key: \(key)
        User description: \(detail)
        """
    }

    func options(_ detail: String) -> String {
        """
        Copy just the listed choice values in order as lowercase keys.
        Example: size (choice: small, medium, large) -> ["small","medium","large"]
        User description: \(detail)
        """
    }
}
#endif
