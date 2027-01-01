#if PERSONAL
import SwiftUI
import HalyardComponents
import HalyardUI

extension AppIcon {
    var tint: Color { defaultAccent.color }
}

extension LibraryApp {
    var tint: Color { (accent ?? icon.defaultAccent).color }

    func tile(_ side: CGFloat) -> some View {
        AppTile(symbol: symbol, tint: tint, side: side)
    }
}

struct AppTile: View {
    let symbol: String
    let tint: Color
    let side: CGFloat

    var body: some View {
        Image(systemName: symbol)
            .font(.system(size: side * 0.46, weight: .semibold))
            .foregroundStyle(.white)
            .frame(width: side, height: side)
            .background(tint.gradient, in: RoundedRectangle(cornerRadius: side * 0.27))
            .accessibilityHidden(true)
    }
}

extension AppAccent {
    var color: Color {
        switch self {
        case .red: .red
        case .orange: .orange
        case .yellow: .yellow
        case .green: .green
        case .mint: .mint
        case .teal: .teal
        case .cyan: .cyan
        case .blue: .blue
        case .indigo: .indigo
        case .purple: .purple
        case .pink: .pink
        case .brown: .brown
        }
    }
}

struct AppearancePicker: View {
    let icon: AppIcon
    @Binding var symbol: String?
    @Binding var accent: AppAccent?
    @State private var query = ""

    static let groups = [
        ("Work", "checklist list.bullet clipboard.fill briefcase.fill calendar clock.fill alarm.fill chart.bar.fill chart.pie.fill flag.fill target tray.fill archivebox.fill building.2.fill"),
        ("Ideas", "note.text book.fill books.vertical.fill bookmark.fill pencil pencil.and.ruler.fill folder.fill doc.text.fill lightbulb.fill graduationcap.fill paintpalette.fill camera.fill music.note film.fill"),
        ("Home", "house.fill key.fill bed.double.fill lamp.desk.fill hammer.fill wrench.fill shippingbox.fill cart.fill bag.fill gift.fill fork.knife cup.and.saucer.fill birthday.cake.fill"),
        ("People", "person.fill person.2.fill person.3.fill phone.fill envelope.fill bubble.left.fill heart.fill hands.sparkles.fill face.smiling.fill star.fill bell.fill pawprint.fill"),
        ("Outdoors", "leaf.fill tree.fill hare.fill mountain.2.fill sun.max.fill moon.fill cloud.fill snowflake drop.fill flame.fill globe.americas.fill map.fill airplane car.fill bicycle sailboat.fill"),
        ("Tools", "square.grid.2x2.fill gearshape.fill network terminal.fill laptopcomputer gamecontroller.fill banknote.fill creditcard.fill lock.fill shield.fill tag.fill bolt.fill puzzlepiece.fill")
    ]
    private var color: AppAccent { accent ?? icon.defaultAccent }
    private var selected: String { symbol ?? icon.symbol }
    private static let titles = [
        "archivebox": "Archive box", "graduationcap": "Graduation cap",
        "paintpalette": "Paint palette", "lightbulb": "Light bulb", "books.vertical": "Books",
        "person.2": "Two people", "person.3": "Group", "square.grid.2x2": "Grid",
        "building.2": "Buildings", "list.bullet": "List", "mountain.2": "Mountains",
        "globe.americas": "Globe", "laptopcomputer": "Laptop", "gamecontroller": "Game controller",
        "gearshape": "Gear", "puzzlepiece": "Puzzle piece", "pawprint": "Paw print",
        "doc.text": "Document", "note.text": "Note", "shippingbox": "Package", "creditcard": "Credit card",
        "face.smiling": "Smile", "bubble.left": "Speech bubble", "sun.max": "Sun", "birthday.cake": "Birthday cake"
    ]

    private func title(_ symbol: String) -> String {
        let key = symbol.replacingOccurrences(of: ".fill", with: "")
        let words = key.replacingOccurrences(of: ".", with: " ")
        return Self.titles[key] ?? (words.prefix(1).uppercased() + words.dropFirst())
    }

    private var matches: [(String, [String])] {
        let term = query.trimmingCharacters(in: .whitespacesAndNewlines)
        return Self.groups.compactMap { group, symbols in
            let all = term.isEmpty || group.localizedCaseInsensitiveContains(term)
            let names = symbols.split(separator: " ").map(String.init).filter {
                all || title($0).localizedCaseInsensitiveContains(term) || $0.localizedCaseInsensitiveContains(term)
            }
            return names.isEmpty ? nil : (group, names)
        }
    }

    #if os(macOS)
    var done: (() -> Void)? = nil
    private let columns = [GridItem(.adaptive(minimum: 44), spacing: 4)]
    private let iconSize: CGFloat = 36
    private let swatchSize: CGFloat = 22

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 12) {
                AppTile(symbol: selected, tint: color.color, side: 46)
                VStack(alignment: .leading, spacing: 3) {
                    Text("Icon and Color").font(.title3.bold())
                    Text("\(title(selected)) · \(color.rawValue.capitalized)").foregroundStyle(.secondary)
                }
            }
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 30), spacing: 0)]) { swatches }
            HStack {
                Image(systemName: "magnifyingglass").foregroundStyle(.secondary).accessibilityHidden(true)
                TextField("Find an icon", text: $query).textFieldStyle(.plain)
                if !query.isEmpty {
                    Button("Clear search", systemImage: "xmark.circle.fill") { query = "" }
                        .labelStyle(.iconOnly).foregroundStyle(.secondary)
                }
            }
            .padding(7).background(.quaternary, in: .rect(cornerRadius: 8))
            icons
            Divider()
            HStack {
                Button("Restore Defaults", action: restore).foregroundStyle(.tint)
                Spacer()
                if let done {
                    Button("Done", action: done).buttonStyle(.borderedProminent).keyboardShortcut(.defaultAction)
                }
            }
        }
        .buttonStyle(.plain).padding(18).frame(maxWidth: 560)
    }
    #else
    private let columns = [GridItem(.adaptive(minimum: 44), spacing: 8)]
    private let iconSize: CGFloat = 44
    private let swatchSize: CGFloat = 32

    var body: some View {
        VStack(spacing: 12) {
            AppTile(symbol: selected, tint: color.color, side: 64)
            LazyVGrid(columns: columns, spacing: 4) { swatches }
            TextField("Find an icon", text: $query).textFieldStyle(.roundedBorder)
            icons
            Button("Restore defaults", action: restore).foregroundStyle(.tint)
        }
        .padding().buttonStyle(.plain)
    }
    #endif

    private func restore() {
        symbol = nil
        accent = nil
        query = ""
    }

    private var swatches: some View {
        ForEach(AppAccent.allCases, id: \.self) { choice in
            Button { accent = choice } label: {
                Circle().fill(choice.color).frame(width: swatchSize, height: swatchSize)
                    .overlay {
                        if choice == color {
                            Image(systemName: "checkmark").font(.callout.bold())
                                .foregroundStyle(choice == .yellow ? Color.black : .white)
                        }
                    }
                    .frame(maxWidth: .infinity, minHeight: swatchSize == 32 ? 44 : 28)
                    .contentShape(Rectangle())
            }
            .accessibilityLabel(choice.rawValue.capitalized)
            .accessibilityAddTraits(choice == color ? .isSelected : [])
            .help(choice.rawValue.capitalized)
        }
    }

    private var icons: some View {
        SymbolGrid(groups: matches, selected: selected, color: color.color, size: iconSize,
                   name: title, symbol: { $0 }, choose: { symbol = $0 })
    }
}

struct RowIconChoice: View {
    let control: InputControl
    @State private var query = ""
    @State private var expanded = false

    var body: some View {
        let value = control.value.wrappedValue
        let names = Dictionary(uniqueKeysWithValues: control.props.choices.map { ($0.value, $0.label) })
        let keys = control.props.choices.map(\.value).filter {
            rowSymbols[$0] != nil && (query.isEmpty || (names[$0] ?? $0).localizedCaseInsensitiveContains(query))
        }
        DisclosureGroup(isExpanded: $expanded) {
            VStack(alignment: .leading) {
                TextField("Find an icon", text: $query).textFieldStyle(.roundedBorder)
                SymbolGrid(groups: [("", keys)], selected: value, name: { names[$0] ?? $0 },
                           symbol: { rowSymbols[$0] ?? "questionmark" }) { select($0) }
                    .frame(height: 220)
                Button(names["default"] ?? "None") { select("default") }.buttonStyle(.borderless)
            }
        } label: {
            HStack {
                Text(verbatim: control.label)
                Spacer()
                if let symbol = rowSymbols[value] { Image(systemName: symbol) }
                Text(verbatim: names[value] ?? "None").foregroundStyle(.secondary)
            }
        }
    }

    private func select(_ value: String) {
        control.value.wrappedValue = value
        control.keep()
        expanded = false
        query = ""
    }
}
#endif
