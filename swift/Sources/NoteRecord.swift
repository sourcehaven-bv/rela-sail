#if PERSONAL
import CloudKit

enum NoteRecord {
    static let zone = CKRecordZone.ID(zoneName: "PersonalV1")
    static let container = "iCloud.com.sourcehaven.sail"

    // CloudKit fixes encryption when a field is created. Never reuse the
    // earlier preview's ordinary Bytes field for encrypted writes.
    private static let encryptedKey = "encryptedPayload"

    static func decode(_ record: CKRecord) throws -> [String: String] {
        guard record.recordID.zoneID == zone, record.recordType == "SailNote",
              let data = (record.encryptedValues[encryptedKey] ?? record["payload"]) as? Data else {
            throw WorkspaceError(message: "Unknown iCloud note format.")
        }
        return try JSONDecoder().decode([String: String].self, from: data)
    }
}
#endif
