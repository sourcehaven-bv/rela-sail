#if PERSONAL && os(macOS)
import SwiftUI

extension LibraryApp {
    // Native menus need an image to preserve the tile's original colors.
    @MainActor var menuIcon: Image {
        let renderer = ImageRenderer(content: tile(18))
        renderer.scale = 2
        guard let image = renderer.nsImage else { return Image(systemName: symbol) }
        return Image(nsImage: image).renderingMode(.original)
    }
}

extension View {
    func libraryBackground() -> some View {
        background(Color.primary.opacity(0.04).background(.background))
    }

    func libraryPanel(radius: CGFloat = 12, highlighted: Bool = false) -> some View {
        let shape = RoundedRectangle(cornerRadius: radius)
        return background(.background, in: shape)
            .overlay {
                shape.strokeBorder(highlighted ? Color.accentColor.opacity(0.5) : Color.primary.opacity(0.06))
                    .allowsHitTesting(false)
            }
    }
}

struct MacHiddenApps: View {
    let library: AppLibrary

    var body: some View {
        let apps = library.hidden
        Group {
            if apps.isEmpty {
                Label("No hidden apps", systemImage: "checkmark.circle")
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, minHeight: 64)
            } else if apps.count <= 5 {
                rows(apps)
            } else {
                ScrollView { rows(apps) }
                    .frame(height: 324)
            }
        }
        .libraryPanel()
    }

    private func rows(_ apps: [LibraryApp]) -> some View {
        LazyVStack(spacing: 0) {
            ForEach(apps) { app in
                if app.id != apps.first?.id { Divider().padding(.leading, 68) }
                HStack(spacing: 12) {
                    app.tile(40)
                    VStack(alignment: .leading, spacing: 3) {
                        Text(app.name).font(.headline).help(app.name)
                        app.sourceLabel.labelStyle(.titleOnly).foregroundStyle(.secondary)
                    }
                    .lineLimit(1).truncationMode(.middle)
                    Spacer()
                    Button("Restore") {
                        var restored = app
                        restored.hidden = false
                        library.store(restored)
                    }
                    .fixedSize()
                    .accessibilityLabel("Restore \(app.name)")
                }
                .padding(.horizontal, 16).padding(.vertical, 12)
            }
        }
    }
}

struct MacAppIdentity: View {
    @Binding var name: String
    let icon: AppIcon
    @Binding var symbol: String?
    @Binding var accent: AppAccent?
    var suggestedName: String? = nil
    var focusName = true
    @State private var choosingAppearance = false
    @FocusState private var nameFocused: Bool

    private var color: AppAccent { accent ?? icon.defaultAccent }

    var body: some View {
        HStack(spacing: 16) {
            AppTile(symbol: symbol ?? icon.symbol, tint: color.color, side: 58)
            VStack(alignment: .leading, spacing: 6) {
                Text(suggestedName == nil ? "App name" : "App name (optional)").font(.headline)
                TextField("App name", text: $name, prompt: Text(suggestedName ?? "App name"))
                    .labelsHidden().textFieldStyle(.roundedBorder).controlSize(.large)
                    .focused($nameFocused)
            }
        }
        .onAppear { nameFocused = focusName }
        Button { choosingAppearance = true } label: {
            HStack {
                Text("Icon and color")
                Spacer()
                Circle().fill(color.color).frame(width: 10, height: 10)
                Text(color.rawValue.capitalized).foregroundStyle(.secondary)
                Image(systemName: "chevron.right").foregroundStyle(.tertiary).accessibilityHidden(true)
            }
            .padding(.horizontal, 16).padding(.vertical, 13)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .libraryPanel()
        .popover(isPresented: $choosingAppearance) {
            AppearancePicker(icon: icon, symbol: $symbol, accent: $accent, done: { choosingAppearance = false })
                .frame(width: 440, height: 510)
        }
    }
}

struct MacAppChoices: View {
    let templates: () -> Void
    let design: () -> Void
    let install: () -> Void
    let connect: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 22) {
            ChoiceGroup("Create on this Mac") {
                AppChoice("Choose a template", "Try Tasks, Notes or another ready-made app.",
                          symbol: "square.grid.2x2", action: templates)
                ChoiceDivider()
                AppChoice("Start from scratch", "Choose what to track and which fields to include.",
                          symbol: "square.and.pencil", action: design)
            }
            ChoiceGroup("Use an existing app") {
                AppChoice("Install from a file…", "Copy a .rela file into your library.",
                          symbol: "doc.badge.plus", action: install)
                ChoiceDivider()
                AppChoice("Connect to a server…", "Use an online app with a server address.",
                          symbol: "network", action: connect)
            }
        }
    }
}

struct MacTemplateChoices: View {
    let choose: (AppIcon) -> Void

    var body: some View {
        ChoiceGroup {
            ForEach(AppIcon.templates, id: \.self) { template in
                if template != AppIcon.templates.first { ChoiceDivider(tile: true) }
                AppChoice(template: template) { choose(template) }
            }
        }
    }
}

private struct ChoiceGroup<Rows: View>: View {
    let title: String?
    let rows: Rows

    init(_ title: String? = nil, @ViewBuilder rows: () -> Rows) {
        self.title = title
        self.rows = rows()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let title {
                Text(title).font(.headline).padding(.leading, 4).accessibilityAddTraits(.isHeader)
            }
            VStack(spacing: 0) { rows }
                .libraryPanel()
        }
    }
}

private struct ChoiceDivider: View {
    var tile = false

    var body: some View {
        Divider().padding(.leading, tile ? 66 : 60)
    }
}

private struct AppChoice: View {
    let title: String
    let detail: String
    let symbol: String
    let tileTint: Color?
    let action: () -> Void
    @State private var hovered = false

    init(_ title: String, _ detail: String, symbol: String, action: @escaping () -> Void) {
        self.title = title
        self.detail = detail
        self.symbol = symbol
        self.tileTint = nil
        self.action = action
    }

    init(template: AppIcon, action: @escaping () -> Void) {
        title = template.rawValue.capitalized
        detail = template.description
        symbol = template.symbol
        tileTint = template.tint
        self.action = action
    }

    var body: some View {
        Button(action: action) {
            HStack(spacing: 14) {
                if let tileTint {
                    AppTile(symbol: symbol, tint: tileTint, side: 36)
                } else {
                    Image(systemName: symbol).font(.system(size: 20)).frame(width: 30)
                        .foregroundStyle(Color.accentColor).accessibilityHidden(true)
                }
                VStack(alignment: .leading, spacing: 4) {
                    Text(title).font(.headline)
                    Text(detail).foregroundStyle(.secondary)
                }
                .multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                Spacer()
                Image(systemName: "chevron.right").font(.caption.bold())
                    .foregroundStyle(.tertiary).accessibilityHidden(true)
            }
            .padding(.horizontal, 16).padding(.vertical, 13)
            .contentShape(Rectangle())
            .background(Color.accentColor.opacity(hovered ? 0.08 : 0), in: .rect(cornerRadius: 10))
        }
        .buttonStyle(.plain)
        .onHover { hovered = $0 }
    }
}
#endif
