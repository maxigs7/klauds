import AppKit
import SwiftUI

/// A MenuBarExtra window grows with its content but never shrinks (removing an account leaves a gap at the bottom).
/// Placed in the content's background, this sets the window's height to the content's, keeping its top edge in place.
struct WindowFitter: NSViewRepresentable {
    let height: CGFloat

    func makeNSView(context: Context) -> NSView { NSView() }

    func updateNSView(_ view: NSView, context: Context) {
        let height = height
        DispatchQueue.main.async {
            guard height > 0, let window = view.window else { return }
            var frame = window.frame
            let target = window.frameRect(forContentRect: NSRect(origin: .zero, size: CGSize(width: 0, height: height))).height
            guard abs(frame.height - target) > 0.5 else { return }
            frame.origin.y += frame.height - target
            frame.size.height = target
            window.setFrame(frame, display: true)
        }
    }
}
