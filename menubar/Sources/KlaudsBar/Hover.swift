import SwiftUI

/// A rounded highlight under the pointer. `State(initialValue:)` instead of `@State`: the `@State`
/// macro's plugin ships with Xcode, and this package must build with the Command Line Tools alone.
struct HoverHighlight: ViewModifier {
    var pressed = false
    private let hovered = State(initialValue: false)
    @Environment(\.isEnabled) private var isEnabled

    func body(content: Content) -> some View {
        let opacity = pressed ? 0.14 : hovered.wrappedValue && isEnabled ? 0.08 : 0
        content
            .padding(.horizontal, 5)
            .padding(.vertical, 3)
            .background(.primary.opacity(opacity), in: RoundedRectangle(cornerRadius: 6))
            .contentShape(RoundedRectangle(cornerRadius: 6))
            .onHover { inside in
                withAnimation(.easeOut(duration: 0.12)) { hovered.wrappedValue = inside }
            }
    }
}

struct HoverButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        Styled(configuration: configuration)
    }

    private struct Styled: View {
        let configuration: Configuration
        @Environment(\.isEnabled) private var isEnabled

        var body: some View {
            configuration.label
                .opacity(isEnabled ? 1 : 0.4)
                .modifier(HoverHighlight(pressed: configuration.isPressed))
        }
    }
}

extension ButtonStyle where Self == HoverButtonStyle {
    static var hover: HoverButtonStyle { HoverButtonStyle() }
}

extension View {
    func hoverHighlight() -> some View { modifier(HoverHighlight()) }
}
