#if PERSONAL && os(macOS)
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

extension DesignEntity.Field {
    var style: (name: String, symbol: String, tint: Color) {
        switch type {
        case "string": ("Text", "textformat", .blue)
        case "integer": ("Whole number", "number", .orange)
        case "boolean": ("Yes or no", "switch.2", .green)
        case "date": ("Date", "calendar", .pink)
        case "enum": ("Choice", "list.bullet", .purple)
        default: (type?.capitalized ?? "Other", "square.dashed", .secondary)
        }
    }
}

struct FieldRow: View {
    let key: String
    let info: DesignEntity.Field
    @State private var hovering = false

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: info.style.symbol).font(.system(size: 15, weight: .medium))
                .foregroundStyle(info.style.tint).frame(width: 34, height: 34)
                .background(info.style.tint.opacity(0.11), in: .rect(cornerRadius: 9))
            VStack(alignment: .leading, spacing: 4) {
                Text(info.label ?? key).font(.headline).lineLimit(2)
                Text(key).font(.system(.caption, design: .monospaced)).foregroundStyle(.secondary)
            }
            if info.required == true {
                Image(systemName: "asterisk").font(.caption2.bold()).foregroundStyle(.secondary)
                    .help("Required").accessibilityLabel("Required")
            }
            Spacer()
            Text(info.style.name).foregroundStyle(.secondary)
            Image(systemName: hovering ? "pencil" : "chevron.right").foregroundStyle(.secondary).frame(width: 14)
        }
        .padding(.horizontal, 10).padding(.vertical, 13)
        .background(hovering ? Color.primary.opacity(0.05) : Color.clear, in: .rect(cornerRadius: 10))
        .contentShape(Rectangle()).onHover { hovering = $0 }
        .accessibilityElement(children: .combine)
    }
}

/// A throwaway sample. Values never enter a document, validation or the model prompt.
struct SampleRecord: View {
    let entity: DesignEntity
    let key: String
    @Binding var values: [String: String]

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Label("Preview", systemImage: "eye").font(.headline)
                Spacer()
                Button("Reset", systemImage: "arrow.counterclockwise") {
                    values = values.filter { !$0.key.hasPrefix(key + ".") }
                }.buttonStyle(.borderless).labelStyle(.iconOnly).help("Reset this sample")
            }.padding(20)
            Divider()
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    Text("New \(entity.label ?? key)").font(.title2.bold())
                    ForEach(entity.fieldKeys, id: \.self) { field in
                        if let info = entity.properties?[field] {
                            VStack(alignment: .leading, spacing: 6) {
                                HStack {
                                    Text(info.label ?? field).fontWeight(.medium)
                                    if info.required == true {
                                        Text("Required").font(.caption).foregroundStyle(.secondary)
                                    }
                                }
                                control(info, values: Binding(get: { values[key + "." + field] ?? "" }, set: { values[key + "." + field] = $0 }))
                            }
                        }
                    }
                    ForEach(entity.relationships.filter { !$0.incoming }) { link in
                        VStack(alignment: .leading, spacing: 6) {
                            Text(link.label ?? link.key).fontWeight(.medium)
                            Label(link.many ? "Choose records" : "Choose a record", systemImage: "link")
                                .foregroundStyle(.secondary)
                        }
                    }
                    Divider()
                    Text("Try the fields here. Sample values won’t be saved.")
                        .font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }.frame(maxWidth: .infinity, alignment: .leading).padding(22)
            }.id(key)
        }
    }

    @ViewBuilder private func control(_ field: DesignEntity.Field, values value: Binding<String>) -> some View {
        let label = field.label ?? "Value"
        switch field.type {
        case "boolean":
            Toggle(label, isOn: Binding(get: { value.wrappedValue == "true" }, set: { value.wrappedValue = String($0) }))
                .labelsHidden().toggleStyle(.switch)
        case "date":
            DatePicker(label, selection: Binding(get: {
                Date(timeIntervalSince1970: Double(value.wrappedValue) ?? Date.now.timeIntervalSince1970)
            }, set: { value.wrappedValue = String($0.timeIntervalSince1970) }), displayedComponents: .date)
            .labelsHidden().controlSize(.large)
        case "enum" where field.values != nil:
            Picker(label, selection: value) {
                Text("Choose…").tag("")
                ForEach(field.values ?? [], id: \.self) { option in
                    Text(field.labels?[option] ?? option.replacingOccurrences(of: "_", with: " ").capitalized).tag(option)
                }
            }.labelsHidden().frame(maxWidth: .infinity).controlSize(.large)
        case "integer":
            TextField("0", text: value).textFieldStyle(.roundedBorder).controlSize(.large)
                .accessibilityLabel(label)
                .onChange(of: value.wrappedValue) { _, text in
                    if !text.isEmpty && text != "-" && Int(text) == nil {
                        value.wrappedValue = String(text.filter { $0.isNumber }.prefix(18))
                    }
                }
        default:
            TextField(label, text: value).textFieldStyle(.roundedBorder).controlSize(.large)
        }
    }
}
#endif
