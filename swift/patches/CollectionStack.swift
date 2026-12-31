import Halyard
import SwiftUI

public struct CollectionReader: Sendable {
    public let layout: String
    public let wide: Bool
    public let selected: String?
    public let select: @MainActor @Sendable (String) -> Void
}

public extension EnvironmentValues {
    @Entry var isReadingDetail: Bool = false
    @Entry var collectionReader: CollectionReader? = nil
    @Entry var collectionScope: String = ""
}

private struct LayoutKey: FocusedValueKey { typealias Value = Binding<String> }
public extension FocusedValues {
    var collectionLayout: Binding<String>? {
        get { self[LayoutKey.self] }
        set { self[LayoutKey.self] = newValue }
    }
}

public struct CollectionPicker: View {
    @Binding var layout: String
    public init(_ layout: Binding<String>) { _layout = layout }

    public var body: some View {
        Picker("List layout", selection: $layout) {
            Label("App Default", systemImage: "arrow.uturn.backward").tag("")
            Label("Table", systemImage: "tablecells").tag("table")
            Label("List & Detail", systemImage: "rectangle.split.3x1").tag("split")
            Label("Table & Detail", systemImage: "rectangle.split.2x1").tag("comparison")
        }
    }
}

/// The list and the detail remain two entries in one navigation history.
/// Keep the first stack mounted when the user changes width or layout.
struct CollectionStack: View {
    let host: Host
    @Environment(\.collectionScope) private var scope
    @AppStorage("collectionLayouts") private var saved = Data()
    private var layouts: [String: String] {
        get { (try? JSONDecoder().decode([String: String].self, from: saved)) ?? [:] }
        nonmutating set { if let data = try? JSONEncoder().encode(newValue) { saved = data } }
    }
    @State private var width: CGFloat = 0

    var body: some View {
        let nav = host.navigator
        let config = nav.collection.flatMap { $0.path == nav.onView.first?.path ? $0 : nil }
        let key = scope + "/" + (config?.id ?? "")
        let mode = layouts[key] ?? config?.layout ?? ""
        let wide = config != nil && (mode == "split" && width >= 635 || mode == "comparison" && width >= 790)
        let layout = Binding<String>(get: { layouts[key] ?? "" }, set: { value in
            layouts[key] = value.isEmpty ? nil : value
        })
        let reader = CollectionReader(layout: mode, wide: wide, selected: nav.stack[safe: 1]?.path,
                                      select: { nav.selectDetail($0) })
        columns {
            ScreenStack(host: host, start: 0, master: wide)
                .environment(\.collectionReader, config == nil ? nil : reader)
                .frame(minWidth: wide ? (mode == "split" ? 244 : 430) : nil,
                       idealWidth: wide ? (mode == "split" ? 310 : 520) : nil,
                       maxWidth: wide ? (mode == "split" ? 420 : width - 350) : .infinity)
                .toolbar {
                    if config != nil {
                        ToolbarItem(placement: .automatic) {
                            Menu {
                                CollectionPicker(layout).pickerStyle(.inline)
                            } label: {
                                Label("List layout", systemImage: mode == "split" ? "rectangle.split.3x1" : "tablecells")
                            }.help("List layout")
                        }
                    }
                }
            if wide {
                Group {
                    if nav.onView.count > 1, nav.onView[1].intent != "task" {
                        ScreenStack(host: host, start: 1).environment(\.isReadingDetail, true)
                    } else {
                        ContentUnavailableView("Select a record", systemImage: "rectangle.and.text.magnifyingglass")
                    }
                }.frame(minWidth: 350, maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
        .onChange(of: wide, initial: true) { _, flag in nav.reading = flag }
        .focusedSceneValue(\.collectionLayout, config == nil ? nil : layout)
    }

    @ViewBuilder private func columns<Content: View>(@ViewBuilder content: () -> Content) -> some View {
        #if os(macOS)
        HSplitView(content: content)
        #else
        HStack(spacing: 0, content: content)
        #endif
    }
}
