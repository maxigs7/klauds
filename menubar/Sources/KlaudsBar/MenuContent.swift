import SwiftUI

struct MenuContent: View {
    @Bindable var store: Store
    @Environment(\.openSettings) private var openSettings

    private var accounts: [Account] { store.overview?.accounts ?? [] }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            header
            if let version = store.update {
                updateBanner(version)
            }
            if let error = store.error {
                errorBanner(error)
            }
            if store.needsInstall {
                setupCard
            } else if let overview = store.overview {
                if overview.accounts.isEmpty {
                    HStack {
                        Text("No accounts yet.").font(.caption)
                        Button("Run Setup…", action: runSetup).controlSize(.small)
                    }
                }
                ForEach(Array(overview.accounts.enumerated()), id: \.element.id) { index, account in
                    AccountCard(account: account, store: store, shortcut: index < 9 ? index + 1 : nil)
                }
            } else if store.error == nil {
                ProgressView().frame(maxWidth: .infinity)
            }
            Divider()
            footer
        }
        .padding(12)
        .frame(width: 380)
        .background(shortcuts)
        .background(GeometryReader { geometry in WindowFitter(height: geometry.size.height) })
        .onAppear { Task { await store.refresh() } }
    }

    /// Keyboard shortcuts with no visible button of their own.
    private var shortcuts: some View {
        ZStack {
            Button("Settings", action: showSettings).keyboardShortcut(",", modifiers: .command)
            ForEach(Array(accounts.prefix(9).enumerated()), id: \.element.id) { index, account in
                Button("New Session as \(account.name)") {
                    Actions.openSession(account, terminal: store.terminalApp)
                }
                .keyboardShortcut(KeyEquivalent(Character(String(index + 1))), modifiers: .command)
                .disabled(!account.signedIn)
            }
        }
        .opacity(0)
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }

    private var header: some View {
        HStack {
            Text("Claude accounts").font(.headline)
            Spacer()
            if let overview = store.overview {
                TimelineView(.periodic(from: .now, by: 15)) { _ in
                    Text("updated \(Format.ago(overview.generatedAt))")
                        .font(.caption2)
                        .foregroundStyle(.tertiary)
                }
            }
            Button {
                Task { await store.refresh() }
            } label: {
                if store.isRefreshing {
                    ProgressView().controlSize(.small)
                } else {
                    Image(systemName: "arrow.clockwise")
                }
            }
            .buttonStyle(.hover)
            .padding(.trailing, -5)
            .keyboardShortcut("r", modifiers: .command)
            .help("Refresh (⌘R)")
            .accessibilityLabel("Refresh")
        }
    }

    private func errorBanner(_ error: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(.red)
            Text(error)
                .font(.caption)
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
            Button("Retry") {
                Task { await store.refresh() }
            }
            .controlSize(.small)
            .disabled(store.isRefreshing || store.needsInstall)
        }
        .padding(8)
        .background(.red.opacity(0.1), in: RoundedRectangle(cornerRadius: 8))
    }

    private func updateBanner(_ version: String) -> some View {
        HStack(spacing: 8) {
            Image(systemName: "arrow.down.circle.fill").foregroundStyle(Color.accentColor)
            Text("Klauds \(version) is available")
                .font(.caption)
                .frame(maxWidth: .infinity, alignment: .leading)
            if store.busy.contains(Store.updateKey) {
                ProgressView().controlSize(.small)
            }
            Button("Update", action: installUpdate)
                .controlSize(.small)
                .disabled(store.busy.contains(Store.updateKey))
        }
        .padding(8)
        .background(Color.accentColor.opacity(0.1), in: RoundedRectangle(cornerRadius: 8))
    }

    private func installUpdate() {
        Task {
            let output = await store.installUpdate()
            if output?.succeeded == true {
                Updates.relaunch()
            } else {
                Actions.report("Updating Klauds", output)
            }
        }
    }

    private func checkForUpdate() {
        Task {
            await store.checkForUpdate()
            if store.update == nil {
                Actions.alert("Klauds is up to date", "Version \(Updates.current) is the latest release.")
            }
        }
    }

    private var setupCard: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Set up klauds").font(.headline)
            Text("Klauds needs its command line tools in ~/.local/bin (klauds, klauds-route). Then `klauds setup` opens in a terminal to add your accounts; it asks before each change.")
                .font(.caption)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            HStack {
                Button("Install klauds") {
                    Task {
                        let output = await store.installKlauds()
                        if output?.succeeded == true {
                            runSetup()
                        } else {
                            Actions.report("Installing klauds", output)
                        }
                    }
                }
                .disabled(store.busy.contains(Store.allAccounts))
                if store.busy.contains(Store.allAccounts) {
                    ProgressView().controlSize(.small)
                }
            }
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.fill.quaternary, in: RoundedRectangle(cornerRadius: 12))
    }

    private func runSetup() {
        Actions.openInTerminal(Actions.klauds("setup"), in: KlaudsCLI.home, terminal: store.terminalApp)
    }

    private func showSettings() {
        NSApp.activate(ignoringOtherApps: true)
        openSettings()
    }

    private var footer: some View {
        HStack(spacing: 8) {
            Button {
                Task {
                    let output = await store.perform(["sync"])
                    if output?.succeeded == true {
                        store.notify(Store.allAccounts, "Synced")
                    } else {
                        Actions.report("Sync all accounts", output)
                    }
                }
            } label: {
                Label("Sync All", systemImage: "arrow.triangle.2.circlepath")
            }
            .buttonStyle(.hover)
            .padding(.leading, -5)
            .disabled(store.busy.contains(Store.allAccounts) || store.needsInstall)
            .help("Copy the shared config in ~/.claude to every account")
            if store.busy.contains(Store.allAccounts) && !store.needsInstall {
                ProgressView().controlSize(.small)
            } else if let notice = store.notices[Store.allAccounts] {
                Label(notice, systemImage: "checkmark.circle.fill")
                    .foregroundStyle(.green)
                    .transition(.opacity)
            }
            Spacer()
            moreMenu
            Button {
                NSApplication.shared.terminate(nil)
            } label: {
                Image(systemName: "power")
            }
            .buttonStyle(.hover)
            .padding(.trailing, -5)
            .keyboardShortcut("q", modifiers: .command)
            .help("Quit Klauds (⌘Q)")
            .accessibilityLabel("Quit Klauds")
        }
        .font(.callout)
        .controlSize(.small)
        .animation(.easeOut(duration: 0.15), value: store.notices[Store.allAccounts])
    }

    private var moreMenu: some View {
        Menu {
            Button("Setup…", action: runSetup)
            Button("Open Config Folder") {
                Actions.open(store.overview?.configHome ?? "\(KlaudsCLI.home)/.config/klauds")
            }
            Button("Check for Updates…", action: checkForUpdate)
                .disabled(!store.canUpdate)
            Divider()
            Button("Settings…", action: showSettings)
                .keyboardShortcut(",", modifiers: .command)
        } label: {
            Image(systemName: "gearshape")
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
        .fixedSize()
        .hoverHighlight()
        .help("Setup, config folder and settings")
        .accessibilityLabel("More")
    }
}
