#if PERSONAL
import SwiftUI

extension AppIcon {
    var defaultAccent: AppAccent {
        switch self {
        case .notes: .orange
        case .tasks: .blue
        case .recipes: .pink
        case .inventory: .indigo
        case .contacts: .green
        case .document: .teal
        case .remote: .purple
        }
    }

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
    private let columns = [GridItem(.adaptive(minimum: 44), spacing: 8)]

    var body: some View {
        VStack(spacing: 12) {
            AppTile(symbol: selected, tint: color.color, side: 64)
            LazyVGrid(columns: columns, spacing: 4) {
                ForEach(AppAccent.allCases, id: \.self) { choice in
                    Button { accent = choice } label: {
                        Circle().fill(choice.color).frame(width: 32, height: 32)
                            .overlay { if choice == color { Image(systemName: "checkmark").bold().foregroundStyle(.white) } }
                            .frame(width: 44, height: 44).contentShape(Rectangle())
                    }
                    .accessibilityLabel(choice.rawValue.capitalized)
                    .accessibilityAddTraits(choice == color ? .isSelected : [])
                }
            }
            TextField("Find an icon", text: $query).textFieldStyle(.roundedBorder)
            ScrollView {
                LazyVGrid(columns: columns, alignment: .leading, spacing: 8) {
                    ForEach(Self.groups, id: \.0) { group in
                        let names = group.1.split(separator: " ").map(String.init).filter {
                            query.isEmpty || group.0.localizedCaseInsensitiveContains(query) || $0.localizedCaseInsensitiveContains(query)
                        }
                        if !names.isEmpty {
                            Section {
                                ForEach(names, id: \.self) { name in
                                    Button { symbol = name } label: {
                                        Image(systemName: name).font(.title3)
                                            .foregroundStyle(name == selected ? color.color : .primary)
                                            .frame(width: 44, height: 44)
                                            .background(name == selected ? color.color.opacity(0.16) : .clear, in: .rect(cornerRadius: 12))
                                            .contentShape(Rectangle())
                                    }
                                    .accessibilityLabel(name.replacingOccurrences(of: ".fill", with: "").replacingOccurrences(of: ".", with: " "))
                                    .accessibilityAddTraits(name == selected ? .isSelected : [])
                                }
                            } header: {
                                Text(group.0).font(.headline).padding(.top, 8)
                            }
                        }
                    }
                }
            }
            Button("Restore defaults") { symbol = nil; accent = nil }.foregroundStyle(.tint)
        }
        .padding().buttonStyle(.plain).navigationTitle("Icon and color")
    }
}
#endif
