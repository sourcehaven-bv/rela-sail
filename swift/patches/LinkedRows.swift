import SwiftUI
import Halyard
import HalyardUI

struct LinkedTaskRow: View {
    let item: BlockItem<Components.RecordV1>
    let decor: RecordDecor
    let status: Baseline.Field

    var body: some View {
        let done = decor.tone == "success"
        let color: Color = done ? .green : decor.tone == "danger" ? .red : .accentColor
        HStack(spacing: 10) {
            #if os(macOS)
            if item.block.class.flatMap({ item.page?.classes?[$0]?.drop })?.isEmpty == false {
                Image(systemName: "line.3.horizontal").foregroundStyle(.tertiary).accessibilityHidden(true)
            }
            #endif
            if let action = item.actions.first(where: { ["complete", "reopen"].contains($0.props?["relationRole"]?.stringValue ?? "") }) {
                Button { item.perform(action) } label: {
                    Image(systemName: done ? "checkmark.circle.fill" : "circle")
                        .font(.title3).foregroundStyle(done ? Color.green : Color.secondary)
                        #if os(iOS)
                        .frame(width: 44, height: 44).contentShape(Rectangle())
                        #endif
                }.buttonStyle(.borderless).help(action.label).accessibilityLabel(action.label)
            }
            #if os(iOS)
            VStack(alignment: .leading, spacing: 4) {
                NameText(item.name).strikethrough(done)
                    .foregroundStyle(done ? .secondary : .primary)
                ViewThatFits(in: .horizontal) {
                    HStack { metadata(color) }
                    VStack(alignment: .leading) { metadata(color) }
                }.font(.caption)
            }
            Spacer(minLength: 0)
            #else
            NameText(item.name)
                .fontWeight(.medium)
                .strikethrough(done)
                .foregroundStyle(done ? .secondary : .primary)
                .lineLimit(2)
                .help(item.name ?? "")
            Spacer(minLength: 0)
            HStack(spacing: 10) { metadata(color) }.fixedSize()
            #endif
        }
        .padding(.vertical, 3)
    }

    @ViewBuilder private func metadata(_ color: Color) -> some View {
        ForEach(item.props.fields.filter { $0.field != "_status" && !$0.value.isEmpty }, id: \.field) { field in
            Text(verbatim: field.value).foregroundStyle(.secondary)
                .accessibilityLabel(field.label + ", " + field.value)
        }
        Text(verbatim: status.value).font(.caption.weight(.medium))
            .foregroundStyle(color).padding(.horizontal, 7).padding(.vertical, 3)
            .background(color.opacity(0.10), in: Capsule())
            .accessibilityLabel(status.label + ", " + status.value)
    }
}

/// Drop on a row to take its place. Moving downward inserts after the
/// destination. The server independently checks section membership.
struct RelationMove: ViewModifier {
    let item: LensItem<Components.ItemV1>
    let block: Block
    let nodes: [TreeNode]
    let index: Int
    @State private var targeted = false

    func body(content: Content) -> some View {
        if let key = block.class, let target = item.page.classes?[key]?.drop?.first,
           item.canDrop(block.id, on: target) {
            content
                .overlay(RoundedRectangle(cornerRadius: 6).strokeBorder(Color.accentColor.opacity(targeted ? 1 : 0)))
                .draggable(block.id.string)
                .dropDestination(for: String.self) { ids, _ in
                    guard ids.count == 1, let raw = ids.first, raw != block.id.string,
                          let source = nodes.firstIndex(where: { $0.block?.id.string == raw }),
                          item.canDrop(ID(raw), on: target) else { return false }
                    let next = nodes.dropFirst(index + 1).first?.block?.id ?? ""
                    return item.drop(ID(raw), on: target, before: source < index ? next : block.id)
                } isTargeted: { targeted = $0 }
        } else { content }
    }
}
