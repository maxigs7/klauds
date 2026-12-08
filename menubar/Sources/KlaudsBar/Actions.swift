import AppKit
import ServiceManagement

enum Terminals {
    static let defaultID = "com.apple.Terminal"
    static let known: [(id: String, name: String)] = [
        ("com.apple.Terminal", "Terminal"),
        ("com.googlecode.iterm2", "iTerm"),
        ("dev.warp.Warp-Stable", "Warp"),
        ("com.mitchellh.ghostty", "Ghostty"),
    ]

    @MainActor
    static var installed: [(id: String, name: String)] {
        known.filter { NSWorkspace.shared.urlForApplication(withBundleIdentifier: $0.id) != nil }
    }
}

@MainActor
enum Actions {
    static func shellQuote(_ value: String) -> String {
        "'" + value.replacingOccurrences(of: "'", with: "'\\''") + "'"
    }

    static func klauds(_ arguments: String...) -> String {
        ([KlaudsCLI.executable] + arguments).map(shellQuote).joined(separator: " ")
    }

    /// Opens a terminal window that runs `command` in `directory`, then leaves a login shell there.
    /// A self-deleting .command file works with any terminal app and needs no Automation permission.
    static func openInTerminal(_ command: String, in directory: String, terminal bundleID: String) {
        let script = """
        #!/bin/zsh -l
        rm -f -- "$0"
        cd -- \(shellQuote(directory)) || exit 1
        \(command)
        exec "${SHELL:-/bin/zsh}" -l

        """
        let url = FileManager.default.temporaryDirectory.appendingPathComponent("klauds-\(UUID().uuidString).command")
        do {
            try script.write(to: url, atomically: true, encoding: .utf8)
            try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: url.path)
        } catch {
            alert("Could not open a terminal", error.localizedDescription)
            return
        }
        let app = NSWorkspace.shared.urlForApplication(withBundleIdentifier: bundleID)
            ?? NSWorkspace.shared.urlForApplication(withBundleIdentifier: Terminals.defaultID)
        guard let app else { return }
        NSWorkspace.shared.open([url], withApplicationAt: app, configuration: NSWorkspace.OpenConfiguration())
    }

    /// Opens claude as `account` in `directory`, by default the account's most recent folder.
    static func openSession(_ account: Account, in directory: String? = nil, terminal: String) {
        let dir = directory ?? account.sessionFolders.first ?? KlaudsCLI.home
        openInTerminal(klauds("run", account.name), in: dir, terminal: terminal)
    }

    static func chooseFolder(message: String) -> String? {
        NSApp.activate(ignoringOtherApps: true)
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        panel.canCreateDirectories = true
        panel.message = message
        panel.prompt = "Choose"
        return panel.runModal() == .OK ? panel.url?.path : nil
    }

    static func confirm(_ title: String, _ text: String, button: String) -> Bool {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.messageText = title
        alert.informativeText = text
        alert.addButton(withTitle: button)
        alert.addButton(withTitle: "Cancel")
        return alert.runModal() == .alertFirstButtonReturn
    }

    static func alert(_ title: String, _ text: String) {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.messageText = title
        alert.informativeText = text
        alert.runModal()
    }

    /// Shows the tail of a command's output; failures get a warning style.
    static func report(_ title: String, _ output: KlaudsCLI.Output?) {
        guard let output else { return }
        let lines = output.text.split(separator: "\n", omittingEmptySubsequences: false)
        let tail = lines.suffix(25).joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
        alert(output.succeeded ? title : "\(title) failed (exit \(output.status))", tail.isEmpty ? "Done." : tail)
    }

    static func copy(_ text: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
    }

    static func open(_ path: String) {
        NSWorkspace.shared.open(URL(fileURLWithPath: path))
    }

    static var launchesAtLogin: Bool {
        SMAppService.mainApp.status == .enabled
    }

    static func setLaunchAtLogin(_ enabled: Bool) {
        do {
            if enabled { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
        } catch {
            alert("Launch at login", error.localizedDescription)
        }
    }
}
