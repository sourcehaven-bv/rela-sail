#if PERSONAL
import CloudKit

enum NoteRecord {
    static let zone = CKRecordZone.ID(zoneName: "PersonalV1")
    static let container = "iCloud.com.sourcehaven.sail"

    // Only system fields are archived. The note payload remains editable in rela.
    static func token(_ record: CKRecord) -> String {
        let encoder = NSKeyedArchiver(requiringSecureCoding: true)
        record.encodeSystemFields(with: encoder)
        encoder.finishEncoding()
        return encoder.encodedData.base64EncodedString()
    }

    static func encode(_ note: PersonalNote) throws -> CKRecord {
        let id = CKRecord.ID(recordName: note.id, zoneID: zone)
        let record: CKRecord
        if let previous = note.state.token {
            guard let data = Data(base64Encoded: previous),
                  let restored = CKRecord(coder: try NSKeyedUnarchiver(forReadingFrom: data)),
                  restored.recordID == id, restored.recordType == "SailNote" else {
                throw WorkspaceError(message: "Unable to restore the iCloud record version.")
            }
            record = restored
        } else {
            record = CKRecord(recordType: "SailNote", recordID: id)
        }
        record["payload"] = try JSONEncoder().encode(note.fields)
        return record
    }

    static func decode(_ record: CKRecord) throws -> PersonalCommand {
        guard record.recordID.zoneID == zone, record.recordType == "SailNote",
              let data = record["payload"] as? Data else {
            throw WorkspaceError(message: "Unknown iCloud note format.")
        }
        let fields = try JSONDecoder().decode([String: String].self, from: data)
        return .init(op: "receive", id: record.recordID.recordName, fields: fields, token: token(record))
    }
}
#endif
