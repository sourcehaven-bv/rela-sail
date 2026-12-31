import Halyard
import HalyardUI
import SwiftUI

/// Keep both rulers in the same scroll view as the bars. Only the visible
/// dates are painted, even when the schedule covers several years.
struct PlanningTimeline: View {
    let item: LensItem<Components.TimelineV1>
    @Environment(\.halyardStrings) private var strings
    @State private var day: CGFloat = 28
    @State private var width: CGFloat = 230
    @GestureState private var adjustment: CGFloat = 0
    @State private var details = false
    @State private var hovered: ID?
    @FocusState private var focused: ID?
    @Environment(\.accessibilityVoiceOverEnabled) private var voiceOver
    #if os(iOS)
    @ScaledMetric(relativeTo: .subheadline) private var rowHeight: CGFloat = 50
    #else
    private let rowHeight: CGFloat = 34
    #endif
    private let header: CGFloat = 46

    // Sail wraps a project and its children in a summary group. Keep the
    // actionable project bar, including its plan, when it covers the summary.
    private func displayRows() -> ([TimelineRow], Set<ID>) {
        var rows: [TimelineRow] = []
        var parents: Set<ID> = []
        for row in timelineRows(item.root) {
            if let group = rows.last, group.block == nil, row.block != nil,
               group.id.string == "g:" + row.id.string, group.label == row.label,
               group.span == row.span, item.markupActions(group.id).isEmpty {
                parents.insert(row.id)
                rows.removeLast()
            }
            rows.append(row)
        }
        return (rows, parents)
    }

    var body: some View {
        let (rows, parents) = displayRows()
        let bounds = timelineBounds(rows)
        GeometryReader { pane in
            #if os(iOS)
            let limit = max(112, pane.size.width * 0.38)
            #else
            let limit = max(130, pane.size.width * 0.55)
            #endif
            let base = min(width, limit)
            let ruler = min(max(base + adjustment, 130), limit)
            let today = Calendar.current.dateComponents([.day], from: bounds.start, to: ComponentsClock.now()).day ?? 0
            let focus = (0..<bounds.days).contains(today) ? today : 0
            let start = max(0, CGFloat(focus) * day - (pane.size.width - ruler) / 2)
            let size = CGSize(width: max(pane.size.width, ruler + CGFloat(bounds.days) * day),
                              height: max(pane.size.height, header + CGFloat(rows.count) * rowHeight))
            ScrollViewReader { reader in
                ScrollView([.horizontal, .vertical]) {
                    GeometryReader { content in
                        let frame = content.frame(in: .scrollView)
                        let x = -frame.minX
                        let y = -frame.minY
                        let visible = max(0, pane.size.width - ruler)
                        ZStack(alignment: .topLeading) {
                            TimelineDates(origin: bounds.start, day: day, scroll: x, header: false)
                                .frame(width: visible, height: pane.size.height)
                                .offset(x: ruler + x, y: y)
                                .allowsHitTesting(false)
                            LazyVStack(alignment: .leading, spacing: 0) {
                                ForEach(rows) { row in
                                    BarTrack(item: item, row: row, origin: bounds.start, dayWidth: day)
                                        .reviewTarget(row.id)
                                        .frame(width: size.width - ruler, height: rowHeight, alignment: .leading)
                                }
                            }
                            .padding(.leading, ruler).padding(.top, header)
                            if size.width < 16_000 && size.height < 16_000 {
                                Arrows(links: (item.page.links ?? []).filter { $0.kind == "halyard-components.depends@1" },
                                       rows: rows, origin: bounds.start, dayWidth: day, rowHeight: rowHeight)
                                    .padding(.leading, ruler).padding(.top, header - 30)
                                    .allowsHitTesting(false)
                            }
                            LazyVStack(spacing: 0) {
                                ForEach(rows) { row in
                                    label(row, parent: parents.contains(row.id)).reviewTarget(row.id)
                                }
                            }
                            .padding(.top, header)
                            .frame(width: ruler, height: size.height, alignment: .top)
                            .background(.background)
                            .offset(x: x)
                            HStack(spacing: 0) {
                                Text(verbatim: strings(.name)).font(.subheadline.weight(.semibold))
                                    .foregroundStyle(.secondary).padding(.leading, 14)
                                    .frame(width: ruler, alignment: .leading)
                                TimelineDates(origin: bounds.start, day: day, scroll: x, header: true)
                                    .frame(width: visible).clipped()
                            }
                            .frame(height: header)
                            .background(.background)
                            .overlay(alignment: .bottom) { Divider() }
                            .offset(x: x, y: y)
                            #if os(iOS)
                            Rectangle().fill(.separator).frame(width: 1, height: pane.size.height)
                                .offset(x: ruler + x, y: y)
                            #else
                            separator(height: pane.size.height, base: base, limit: limit)
                                .offset(x: ruler + x - 4, y: y)
                            #endif
                            Color.clear.frame(width: 1, height: 1).id("initialDate")
                                .padding(.leading, start)
                                .allowsHitTesting(false)
                        }
                        .frame(width: size.width, height: size.height, alignment: .topLeading)
                    }
                    .frame(width: size.width, height: size.height)
                }
                #if os(iOS)
                .contentMargins(.bottom, 96, for: .scrollContent)
                #endif
                .onAppear {
                    if start > 0 { reader.scrollTo("initialDate", anchor: .topLeading) }
                }
            }
        }
        .clipped()
        #if os(iOS)
        .ignoresSafeArea(.container, edges: .bottom)
        #endif
        .safeAreaInset(edge: .top) { Notices(problems: item.problems, warnings: item.warnings) }
        .toolbar {
            #if os(iOS)
            ToolbarItem(placement: .primaryAction) {
                Menu {
                    zoom
                    if !item.props.footer.isEmpty {
                        Button { details = true } label: { Label(strings(.details), systemImage: "info.circle") }
                    }
                } label: { Label(strings(.scale), systemImage: "slider.horizontal.3") }
                .popover(isPresented: $details) {
                    ScrollView { MarkdownView(withoutComments(item.props.footer)).padding() }
                        .presentationDetents([.medium, .large]).presentationDragIndicator(.visible)
                }
            }
            #else
            ToolbarItemGroup {
                zoom
                if !item.props.footer.isEmpty {
                    Button { details.toggle() } label: {
                        Label(strings(.details), systemImage: "info.circle")
                    }.help(strings(.details))
                    .popover(isPresented: $details) {
                        ScrollView { MarkdownView(withoutComments(item.props.footer)).padding() }
                            .frame(width: 320).frame(maxHeight: 300).fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            #endif
        }
    }

    @ViewBuilder private var zoom: some View {
        Button { day = max(6, day / 1.5) } label: {
            Label(strings(.zoomOut), systemImage: "minus.magnifyingglass")
        }.disabled(day <= 6).help(strings(.zoomOut))
        Button { day = min(80, day * 1.5) } label: {
            Label(strings(.zoomIn), systemImage: "plus.magnifyingglass")
        }.disabled(day >= 80).help(strings(.zoomIn))
    }

    #if os(macOS)
    private func separator(height: CGFloat, base: CGFloat, limit: CGFloat) -> some View {
        Rectangle().fill(.separator).frame(width: 1, height: height).frame(width: 8)
            .contentShape(Rectangle())
            .onHover { inside in
                if inside { NSCursor.resizeLeftRight.push() } else { NSCursor.pop() }
            }
            .gesture(DragGesture(coordinateSpace: .global)
                .updating($adjustment) { value, state, _ in state = value.translation.width }
                .onEnded { value in width = min(max(base + value.translation.width, 130), limit) })
            .accessibilityLabel(strings(.name))
            .accessibilityAdjustableAction { direction in
                width = min(max(base + (direction == .increment ? 12 : -12), 130), limit)
            }
    }

    #endif

    private func label(_ row: TimelineRow, parent: Bool) -> some View {
        let actions = row.block.map { item.blockActions($0.id) } ?? item.markupActions(row.id)
        let group = parent || row.block == nil
        return HStack(spacing: 5) {
            KeyText(key: row.key)
            Text(verbatim: row.label).font(.subheadline.weight(group ? .semibold : .regular))
                #if os(iOS)
                .lineLimit(2)
                #else
                .lineLimit(1).help(Text(verbatim: row.label))
                #endif
            Spacer(minLength: 0)
            #if os(macOS)
            if !actions.isEmpty {
                ActionMenu(actions: actions, subject: row.id)
                    .focused($focused, equals: row.id)
                    .opacity(voiceOver || hovered == row.id || focused == row.id ? 1 : 0)
            }
            #endif
        }
        .padding(.leading, 14 + CGFloat(row.depth - (parent ? 1 : 0)) * 14)
        .padding(.trailing, 6)
        .frame(height: rowHeight)
        .contentShape(Rectangle())
        #if os(macOS)
        .onHover { inside in
            if inside { hovered = row.id } else if hovered == row.id { hovered = nil }
        }
        #else
        .accessibilityActions { ActionItems(actions: actions) { item.perform($0, subject: row.id) } }
        #endif
        .onTapGesture { if let b = row.block, let a = item.primaryAction(b.id) { item.perform(a, subject: b.id) } }
        .contextMenu { ActionItems(actions: actions) { item.perform($0, subject: row.id) } }
    }
}

private struct TimelineDates: View {
    let origin: Date
    let day: CGFloat
    let scroll: CGFloat
    let header: Bool

    var body: some View {
        Canvas { context, size in
            let calendar = Calendar.current
            let first = Int(floor(scroll / day))
            let today = ComponentsClock.now()
            for index in first...first + Int(ceil(size.width / day)) {
                guard let date = calendar.date(byAdding: .day, value: index, to: origin) else { continue }
                let x = CGFloat(index) * day - scroll
                let current = calendar.isDate(date, inSameDayAs: today)
                let start = calendar.component(.day, from: date) == 1
                let tick = day >= 20 || calendar.component(.weekday, from: date) == calendar.firstWeekday
                if header {
                    if start || index == first {
                        let text = context.resolve(Text(date, format: .dateTime.month(.abbreviated).year()).font(.caption.weight(.semibold)))
                        let left = max(0, x) + 6
                        if let end = calendar.dateInterval(of: .month, for: date)?.end,
                           let remaining = calendar.dateComponents([.day], from: date, to: end).day,
                           left + text.measure(in: size).width <= min(size.width, x + CGFloat(remaining) * day) {
                            context.draw(text, at: CGPoint(x: left, y: 12), anchor: .leading)
                        }
                    }
                    if tick {
                        context.draw(Text(date, format: .dateTime.day()).font(.caption)
                            .foregroundColor(current ? .red : .secondary), at: CGPoint(x: x + day / 2, y: 30))
                    }
                    if current {
                        context.fill(Path(ellipseIn: CGRect(x: x + day / 2 - 3, y: size.height - 6, width: 6, height: 6)), with: .color(.red))
                    }
                } else {
                    if calendar.isDateInWeekend(date) {
                        context.fill(Path(CGRect(x: x, y: 0, width: day, height: size.height)), with: .color(.secondary.opacity(0.055)))
                    }
                    if tick || start {
                        context.fill(Path(CGRect(x: x, y: 0, width: 1, height: size.height)), with: .color(.secondary.opacity(start ? 0.24 : 0.11)))
                    }
                    if current {
                        context.fill(Path(CGRect(x: x + day / 2 - 0.5, y: 0, width: 1, height: size.height)), with: .color(.red.opacity(0.72)))
                    }
                }
            }
        }
    }
}
