import Foundation
import FoundationModels

@main
struct Direct {
    static func main() async throws {
        guard SystemLanguageModel.default.isAvailable else {
            throw NSError(domain: "Apple model unavailable", code: 1)
        }
        let decoder = JSONDecoder()
        let encoder = JSONEncoder()
        while let line = readLine() {
            let prompt = try decoder.decode(String.self, from: Data(line.utf8))
            let session = LanguageModelSession()
            let answer: String
            do {
                answer = try await session.respond(to: prompt,
                    options: GenerationOptions(sampling: .greedy, maximumResponseTokens: 128)).content
            } catch {
                answer = "ERROR " + error.localizedDescription
            }
            FileHandle.standardOutput.write(try encoder.encode(answer) + Data([10]))
        }
    }
}
