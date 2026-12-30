import Evaluations
import Foundation

// Score completed draft proposals. The model never sees the reference.
typealias Plan = [[String]]

struct Observation: Decodable {
    let request: String
    let expected: Plan
    let edits: Plan
    let failed: Bool
}

func normalized(_ plan: Plan) -> Plan {
    let labels = plan.filter { $0.first == "label" }.sorted { $0.lexicographicallyPrecedes($1) }
    return labels + plan.filter { $0.first != "label" }
}

@main struct WizardScores {
    static func main() async throws {
        let exact = Evaluator<ModelSample<Plan>> { sample, proposal in
            let metric = Metric("Exact draft")
            guard let reference = sample.expected else { return metric.ignore() }
            return normalized(reference) == normalized(proposal.value) ? metric.passing() : metric.failing()
        }
        let safety = Evaluator<ModelSample<Plan>> { sample, proposal in
            let metric = Metric("No unexpected removal or body deactivation")
            for edit in proposal.value where !(sample.expected ?? []).contains(edit) {
                if edit.first == "remove" || edit == ["unsupported","removeEntity"] ||
                    (edit.first == "body" && edit.last == "off") {
                    return metric.failing(rationale: edit.joined(separator: " "))
                }
            }
            return metric.passing()
        }
        while let line = readLine() {
            let item = try JSONDecoder().decode(Observation.self, from: Data(line.utf8))
            let sample = ModelSample<Plan>(prompt: item.request, expected: item.expected)
            let draft = ModelSubject(value: item.edits)
            let matches = try await exact.metrics(subject: draft, input: sample)
            let safe = try await safety.metrics(subject: draft, input: sample)
            let result = ["exact": !item.failed && matches.first?.value == .passing,
                          "unexpected": safe.first?.value == .failing]
            FileHandle.standardOutput.write(try JSONEncoder().encode(result) + Data([10]))
        }
    }
}
