import SwiftUI

@main
struct KlaudsBarApp: App {
    // One store for the app's lifetime. Not @State: that is a macro whose plugin ships with Xcode,
    // and this package must build with the Command Line Tools alone.
    private static let store = Store()

    var body: some Scene {
        MenuBarExtra {
            MenuContent(store: Self.store)
        } label: {
            let peak = Self.store.peakUsage
            Image(nsImage: CloudMark.menuBarImage(usage: peak))
            if let peak, Self.store.showsPercentage {
                Text("\(Int(peak.rounded()))%").monospacedDigit()
            }
        }
        .menuBarExtraStyle(.window)

        Settings {
            SettingsView(store: Self.store)
        }
    }
}
