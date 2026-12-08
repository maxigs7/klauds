import SwiftUI

struct SettingsView: View {
    @Bindable var store: Store
    /// Mirrors SMAppService, which SwiftUI cannot observe. Not `@State`: see HoverHighlight.
    private let launchAtLogin = State(initialValue: Actions.launchesAtLogin)

    var body: some View {
        Form {
            Section {
                Picker("Terminal:", selection: $store.terminalApp) {
                    ForEach(Terminals.installed, id: \.id) { Text($0.name).tag($0.id) }
                }
                Toggle("Launch at login", isOn: Binding(
                    get: { launchAtLogin.wrappedValue },
                    set: {
                        Actions.setLaunchAtLogin($0)
                        launchAtLogin.wrappedValue = Actions.launchesAtLogin
                    }
                ))
            } header: {
                Text("General")
            } footer: {
                Text("New sessions open in this terminal.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }

            Section {
                Picker("Refresh every:", selection: $store.refreshInterval) {
                    Text("30 seconds").tag(30)
                    Text("1 minute").tag(60)
                    Text("5 minutes").tag(300)
                }
                Toggle("Show percentage in menu bar", isOn: $store.showsPercentage)
            } header: {
                Text("Menu Bar")
            } footer: {
                Text("The percentage is the highest plan limit in use across all accounts.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .formStyle(.grouped)
        .frame(width: 480)
        .fixedSize(horizontal: false, vertical: true)
    }
}
