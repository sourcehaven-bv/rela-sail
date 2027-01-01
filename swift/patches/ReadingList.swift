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
            ReadingRow(item: item, row: row, style: item.page.props?["presentation"]?.objectValue ?? [:])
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
    @Environment(\.halyardPalette) private var palette
    let item: LensItem<Components.TableV1>
    let row: TableRowModel
    let style: Props

    private var choiceTint: Color {
        if let n = row.block.props?["choiceColor"]?.numberValue, (1...12).contains(n) {
            return palette.slot(Int(n)).text
        }
        return palette.tone(row.decor.tone).text
    }

    private var trailing: some View {
        Text(verbatim: value("trailing")).font(.subheadline).foregroundStyle(.secondary).lineLimit(2)
    }

    func key(_ role: String) -> String { style[role]?.stringValue ?? "" }
    func value(_ role: String) -> String { row.cell(key(role))?.value ?? "" }

    var body: some View {
        let title = value("heading").isEmpty ? row.block.name ?? "" : value("heading")
        let badges = (style["badges"]?.arrayValue?.compactMap(\.stringValue) ?? []).filter { key("leading") != "pill" || $0 != key("control") }
        let bodyPreview = key("preview") == "body"
        let source = bodyPreview ? row.props?.text ?? "" : value("preview")
        let excerpt = bodyPreview ? (try? AttributedString(markdown: source)).map { String($0.characters) } ?? source : source
        let toggle = item.blockActions(row.id).first { $0.id == "row:check" || $0.id == "row:uncheck" }
        let done = key("leading") == "completion" && row.block.props?["checked"]?.boolValue == true
        let compact = key("density") == "compact" || (key("density").isEmpty && value("subtitle").isEmpty && excerpt.isEmpty && !badges.contains { !(row.cell($0)?.value ?? "").isEmpty })
        // The middle column in a three-pane Mac window can be narrower
        // than a phone. Give the headline its full width there.
        #if os(macOS)
        let stacked = true
        #else
        let stacked = size.isAccessibilitySize
        #endif
        HStack(alignment: .center, spacing: 10) {
            if let kind = RowControlStyle(rawValue: key("leading")), let checked = row.block.props?["checked"]?.boolValue {
                RowToggle(style: kind, checked: checked, active: row.decor.tone == "active",
                          label: row.block.props?["controlLabel"]?.stringValue ?? title,
                          toggle: toggle.map { action in { item.perform(action, subject: row.id) } })
            } else if key("leading") == "icon", let name = rowSymbols[key("symbol")] {
                Image(systemName: name).foregroundStyle(.secondary).accessibilityHidden(true)
            } else if key("leading") == "status" {
                if let key = row.block.props?["choiceSymbol"]?.stringValue, let name = rowSymbols[key] {
                    Image(systemName: name).foregroundStyle(choiceTint)
                } else {
                    ToneIcon(tone: row.decor.tone)
                }
            } else if (key("leading").isEmpty || key("leading") == "image") && key("thumbnail") != "none" {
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
                } else if key("leading") == "image" || !key("thumbnail").isEmpty {
                    initials.accessibilityHidden(true)
                }
            }
            VStack(alignment: .leading, spacing: compact ? 3 : 8) {
                Text(verbatim: title).font(.headline).lineLimit(size.isAccessibilitySize ? nil : 3)
                    .strikethrough(done).foregroundStyle(done ? Color.secondary : Color.primary)
                if !value("subtitle").isEmpty { Text(verbatim: value("subtitle")).lineLimit(1) }
                if !excerpt.isEmpty { Text(verbatim: excerpt).foregroundStyle(.secondary).lineLimit(2) }
                if key("leading") == "pill", let value = row.block.props?["choiceLabel"]?.stringValue {
                    let choices = item.blockActions(row.id).filter { $0.id.string.hasPrefix("row:choose:") }
                    RowChoicePill(label: row.block.props?["controlLabel"]?.stringValue ?? title, value: value,
                                  enabled: !choices.isEmpty) {
                        ForEach(choices) { action in
                            Button { item.perform(action, subject: row.id) } label: {
                                Text(verbatim: action.props?["choiceLabel"]?.stringValue ?? action.label)
                            }
                        }
                    }.tint(choiceTint)
                }
                let hasBadges = badges.contains { !(row.cell($0)?.value ?? "").isEmpty }
                if hasBadges {
                    let tags = ForEach(badges, id: \.self) { name in
                        if let field = row.cell(name), !field.value.isEmpty {
                            if let look = fieldLook(looks: row.decor.looks, links: [], tags: [], field: name).look {
                                LookedValue(text: field.value, look: look)
                            } else { Chip(text: field.value) }
                        }
                    }
                    if stacked && !size.isAccessibilitySize && !value("trailing").isEmpty {
                        ViewThatFits(in: .horizontal) {
                            HStack(spacing: 3) {
                                tags
                                Spacer(minLength: 0)
                                Text(verbatim: value("trailing")).font(.caption).foregroundStyle(.secondary)
                            }
                            VStack(alignment: .leading, spacing: 4) {
                                tags
                                trailing
                            }
                        }
                    } else {
                        HStack(spacing: 5) { tags }.font(.caption)
                    }
                }
                if stacked && (!hasBadges || size.isAccessibilitySize) && !value("trailing").isEmpty { trailing }
            }
            if !stacked && !value("trailing").isEmpty {
                Spacer(minLength: 0)
                trailing.layoutPriority(1)
            }
        }.padding(.vertical, compact ? 2 : 7).frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
    }
}
