import SwiftUI

struct AccountCard: View {
    let account: Account
    let store: Store
    /// N in the ⌘N shortcut that opens a session as this account, if it has one.
    let shortcut: Int?

    /// Output of "Auth Status", shown in a popover. Not `@State`: see HoverHighlight.
    private let authStatus = State<String?>(initialValue: nil)

    private var busy: Bool { store.busy.contains(account.name) }
    private var folders: [String] { account.sessionFolders }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            header
            Text(identity)
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .truncationMode(.middle)
            limits
            activity
            newSessionRow
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.fill.quaternary, in: RoundedRectangle(cornerRadius: 12))
        .contentShape(RoundedRectangle(cornerRadius: 12))
        .contextMenu { actions }
    }

    private var identity: String {
        guard let email = account.email else { return "Not signed in" }
        return "\(email) · \(account.organizationLabel)"
    }

    private var header: some View {
        HStack(spacing: 6) {
            Text(account.name).font(.headline)
            if account.isDefault {
                Text("default")
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 1)
                    .background(.fill.tertiary, in: Capsule())
                    .help("claude uses this account where no route matches")
            }
            if let sessions = account.sessions, sessions > 0 {
                Label("\(sessions)", systemImage: "terminal")
                    .font(.caption)
                    .foregroundStyle(.green)
                    .help("\(sessions) Claude session\(sessions == 1 ? "" : "s") open")
            }
            if busy {
                ProgressView().controlSize(.small)
            }
            Spacer()
            if let notice = store.notices[account.name] {
                Label(notice, systemImage: "checkmark.circle.fill")
                    .font(.caption)
                    .foregroundStyle(.green)
                    .transition(.opacity)
            }
            actionsMenu
        }
        .animation(.easeOut(duration: 0.15), value: store.notices[account.name])
        .popover(isPresented: Binding(
            get: { authStatus.wrappedValue != nil },
            set: { if !$0 { authStatus.wrappedValue = nil } }
        ), arrowEdge: .trailing) {
            VStack(alignment: .leading, spacing: 8) {
                Text("\(account.name) auth status").font(.headline)
                ScrollView {
                    Text(authStatus.wrappedValue ?? "")
                        .font(.system(size: 11, design: .monospaced))
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .frame(maxHeight: 240)
            }
            .padding(12)
            .frame(width: 360)
        }
    }

    @ViewBuilder
    private var limits: some View {
        if let limits = account.limits {
            if let window = limits.fiveHour { UsageRow(title: "Session (5h)", window: window) }
            if let window = limits.sevenDay { UsageRow(title: "Week", window: window) }
            Text("Limits seen \(Format.ago(limits.updatedAt))")
                .font(.caption2)
                .foregroundStyle(.tertiary)
        } else if account.signedIn {
            Text("No limits yet")
                .font(.caption)
                .foregroundStyle(.secondary)
                .help("Plan limits show up once a session of this account draws its status line.")
        }
    }

    @ViewBuilder
    private var activity: some View {
        let today = account.activity.today, week = account.activity.week
        if week.sessions > 0 {
            VStack(alignment: .leading, spacing: 1) {
                if today.sessions > 0 { totalsLine("Today", today) }
                if week.sessions > today.sessions { totalsLine("7 days", week) }
            }
        } else if let last = account.activity.lastActive {
            Text("Last active \(Format.ago(last))").font(.caption).foregroundStyle(.secondary)
        }
    }

    private func totalsLine(_ title: String, _ totals: Totals) -> some View {
        var parts = [
            "\(totals.sessions) session\(totals.sessions == 1 ? "" : "s")",
            "\(Format.tokens(totals.inputTokens + totals.outputTokens)) tokens",
            "≈\(Format.cost(totals.costUsd))",
        ]
        if totals.linesAdded > 0 || totals.linesRemoved > 0 {
            parts.append("+\(totals.linesAdded)/−\(totals.linesRemoved)")
        }
        return HStack(spacing: 4) {
            Text(title).frame(width: 44, alignment: .leading).foregroundStyle(.secondary)
            Text(parts.joined(separator: " · "))
        }
        .font(.caption.monospacedDigit())
        .help("Cost is the API-equivalent estimate Claude Code reports, not a charge on a subscription plan.")
    }

    private var newSessionRow: some View {
        HStack(spacing: 2) {
            Menu {
                ForEach(folders, id: \.self) { dir in
                    Button(Format.path(dir)) { openSession(in: dir) }
                }
                if !folders.isEmpty { Divider() }
                Button("Home") { openSession(in: KlaudsCLI.home) }
                Button("Choose Folder…") {
                    if let dir = Actions.chooseFolder(message: "Open a Claude session as \(account.name) in:") {
                        openSession(in: dir)
                    }
                }
            } label: {
                Label("New Session", systemImage: "plus.bubble")
            } primaryAction: {
                openSession(in: nil)
            }
            .menuStyle(.borderlessButton)
            .fixedSize()
            .hoverHighlight()
            .disabled(!account.signedIn)
            .help("Open claude as \(account.name) in \(Format.path(folders.first ?? KlaudsCLI.home)); the arrow lists other folders")
            if let shortcut, account.signedIn {
                Text("⌘\(shortcut)")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.tertiary)
            }
        }
        .padding(.leading, -5)
    }

    private func openSession(in dir: String?) {
        Actions.openSession(account, in: dir, terminal: store.terminalApp)
    }

    /// Runs a klauds command: a short confirmation in the card when it works, an alert when it fails.
    private func run(_ title: String, done: String, _ arguments: [String]) {
        Task {
            let output = await store.perform(arguments, account: account.name)
            if output?.succeeded == true {
                store.notify(account.name, done)
            } else {
                Actions.report(title, output)
            }
        }
    }

    private var actionsMenu: some View {
        Menu { actions } label: {
            Image(systemName: "ellipsis.circle")
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
        .fixedSize()
        .hoverHighlight()
        .padding(.trailing, -5)
        .disabled(busy)
        .help("Actions for \(account.name)")
        .accessibilityLabel("Actions for \(account.name)")
    }

    @ViewBuilder
    private var actions: some View {
        if account.signedIn {
            Button("Sign Out…") {
                guard Actions.confirm("Sign out \(account.name)?", identity, button: "Sign Out") else { return }
                run("Sign out", done: "Signed out", ["logout", account.name])
            }
        } else {
            Button("Sign In…") {
                Actions.openInTerminal(Actions.klauds("login", account.name), in: KlaudsCLI.home, terminal: store.terminalApp)
            }
        }
        Button("Auth Status") {
            Task {
                let output = await store.perform(["status", account.name], account: account.name)
                guard let output else { return }
                let text = output.text.trimmingCharacters(in: .whitespacesAndNewlines)
                authStatus.wrappedValue = text.isEmpty ? "No output (exit \(output.status))." : text
            }
        }
        Button("Sync Shared Config") {
            run("Sync \(account.name)", done: "Synced", ["sync", account.name])
        }
        Button("Pin a Folder…") {
            guard let dir = Actions.chooseFolder(message: "Folders under this one will always use \(account.name):") else { return }
            run("Pin", done: "Pinned \(Format.path(dir))", ["pin", account.name, dir])
        }
        Divider()
        if let email = account.email {
            Button("Copy Email") {
                Actions.copy(email)
                store.notify(account.name, "Copied")
            }
        }
        Button("Open Config Folder") { Actions.open(account.configDir) }
        if let override = account.settingsOverride {
            Button("Edit settings.\(account.name).json") { Actions.open(override) }
        }
    }
}

struct UsageRow: View {
    let title: String
    let window: LimitWindow

    private var level: Color? { window.resetPassed ? nil : Format.level(window.used) }

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack {
                Text(title).font(.caption)
                Spacer()
                Text(resetText)
                    .font(.caption2)
                    .foregroundStyle(window.resetPassed ? .tertiary : .secondary)
                    .help(resetHelp)
                Text(window.resetPassed ? "—" : "\(Int(window.used.rounded()))%")
                    .font(.caption.monospacedDigit().bold())
                    .foregroundStyle(level.map(AnyShapeStyle.init) ?? AnyShapeStyle(.secondary))
                    .frame(width: 36, alignment: .trailing)
            }
            ProgressView(value: window.resetPassed ? 0 : min(100, max(0, window.used)), total: 100)
                .progressViewStyle(.linear)
                .tint(level ?? .accentColor)
                .labelsHidden()
                .accessibilityLabel(title)
        }
    }

    private var resetText: String {
        if window.resetPassed { return "Reset · waiting for data" }
        guard let resets = window.resetsAt else { return "" }
        return "resets in \(Format.until(resets))"
    }

    private var resetHelp: String {
        if window.resetPassed { return "This limit reset since a session last reported it." }
        guard let resets = window.resetsAt else { return "" }
        return "Resets \(resets.formatted(.dateTime.weekday(.wide).day().month().hour().minute()))"
    }
}
