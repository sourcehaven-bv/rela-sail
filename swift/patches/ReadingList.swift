import SwiftUI
import Halyard
import HalyardUI

#if SAIL_GALLERY && os(macOS)
public extension EnvironmentValues {
    @Entry var gallerySelection: String? = nil
}
#endif

struct ReadingList: View {
    #if SAIL_GALLERY && os(macOS)
    @Environment(\.gallerySelection) private var gallerySelection
    #endif
    let item: LensItem<Components.TableV1>
    let groups: [TableGroup]
    @Environment(\.collectionReader) private var reader
    @State private var picked: ID?

    private func path(_ id: ID) -> String? {
        item.primaryAction(id).flatMap { item.path(of: $0, subject: id) }
    }

    private func choose(_ id: ID?) {
        guard let id, let action = item.primaryAction(id) else { return }
        if let reader, reader.wide, let to = path(id) { reader.select(to) }
        else { item.perform(action, subject: id) }
        picked = id
        item.commandSelection([id])
    }

    var body: some View {
        List(selection: Binding(get: { picked }, set: { id in choose(id) })) {
            ForEach(groups) { group in
                if let m = group.markup {
                    Section {
                        rows(group)
                    } header: {
                        GroupHeading(item: item, markup: m, shown: group.rows.count)
                    }
                } else { rows(group) }
            }
        }
        .listStyle(.inset)
        #if SAIL_GALLERY && os(macOS)
        .onChange(of: reader?.wide, initial: true) { _, wide in
            guard wide == true, let target = gallerySelection else { return }
            let row = groups.lazy.flatMap(\.rows).first { row in
                guard let link = path(row.id) else { return false }
                return link == target || link.hasPrefix(target + "?")
            }
            choose(row?.id)
        }
        #endif
        .onChange(of: reader?.selected, initial: true) { _, target in
            if let target { picked = groups.lazy.flatMap(\.rows).first { path($0.id) == target }?.id }
        }
        .onChange(of: groups.flatMap(\.rows).map(\.id)) { _, ids in
            if let picked, !ids.contains(picked) {
                self.picked = nil
                item.commandSelection([])
            }
        }
        .onDisappear { item.commandSelection([]) }
    }

    private func rows(_ group: TableGroup) -> some View {
        ForEach(group.rows) { row in
            ReadingRow(row: row, style: item.page.props?["presentation"]?.objectValue ?? [:])
                .tag(row.id).reviewTarget(row.id)
                .draggable(row.id.string)
                .dropDestination(for: String.self) { ids, _ in
                    guard let key = group.markup?.id, let source = ids.first.map({ ID($0) }), source != row.id else { return false }
                    return item.orderedDrop(source, on: key, before: row.id)
                }
                .contextMenu { ActionItems(actions: item.blockActions(row.id)) { item.perform($0, subject: row.id) } }
                .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                    if let delete = item.blockActions(row.id).first(where: { $0.id == "delete" && $0.weight == "danger" }) {
                        Button(role: .destructive) { item.perform(delete, subject: row.id) } label: {
                            Label(delete.label, systemImage: "trash")
                        }
                    }
                }
        }
    }
}

private struct ReadingRow: View {
    @Environment(\.dynamicTypeSize) private var size
    let row: TableRowModel
    let style: Props

    private var trailing: some View {
        Text(verbatim: value("trailing")).font(.subheadline).foregroundStyle(.secondary).lineLimit(2)
    }

    func key(_ role: String) -> String { style[role]?.stringValue ?? "" }
    func value(_ role: String) -> String { row.cell(key(role))?.value ?? "" }

    var body: some View {
        let title = value("heading").isEmpty ? row.block.name ?? "" : value("heading")
        let badges = style["badges"]?.arrayValue?.compactMap(\.stringValue) ?? []
        let bodyPreview = key("preview") == "body"
        let source = bodyPreview ? row.props?.text ?? "" : value("preview")
        let excerpt = bodyPreview ? (try? AttributedString(markdown: source)).map { String($0.characters) } ?? source : source
        HStack(alignment: .center, spacing: 10) {
            if key("thumbnail") != "none" {
                let initials = Text(title.split(separator: " ").prefix(2).compactMap(\.first).map(String.init).joined().uppercased())
                    .font(.headline).frame(width: 36, height: 36).background(.quaternary, in: Circle())
                if let path = thumbPath(row.decor.thumb) {
                    ServerImage(path, maxPixelSize: 108) { image in
                        if let image {
                            image.resizable().scaledToFill().frame(width: 36, height: 36).clipShape(Circle())
                        } else {
                            initials
                        }
                    }
                    .accessibilityHidden(true)
                } else if !key("thumbnail").isEmpty {
                    initials.accessibilityHidden(true)
                }
            }
            VStack(alignment: .leading, spacing: 8) {
                Text(verbatim: title).font(.headline).lineLimit(2)
                if !value("subtitle").isEmpty { Text(verbatim: value("subtitle")).lineLimit(1) }
                if !excerpt.isEmpty { Text(verbatim: excerpt).foregroundStyle(.secondary).lineLimit(2) }
                if badges.contains(where: { !(row.cell($0)?.value ?? "").isEmpty }) {
                    HStack(spacing: 5) {
                        ForEach(badges, id: \.self) { name in
                            if let field = row.cell(name), !field.value.isEmpty {
                                if let look = fieldLook(looks: row.decor.looks, links: [], tags: [], field: name).look {
                                    LookedValue(text: field.value, look: look)
                                } else { Chip(text: field.value) }
                            }
                        }
                    }.font(.caption)
                }
                if size.isAccessibilitySize && !value("trailing").isEmpty { trailing }
            }
            if !size.isAccessibilitySize && !value("trailing").isEmpty {
                Spacer(minLength: 0)
                trailing.layoutPriority(1)
            }
        }.padding(.vertical, 7).frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
    }
}
