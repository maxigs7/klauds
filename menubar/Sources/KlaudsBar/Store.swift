import Foundation
import Observation

@MainActor
@Observable
final class Store {
    private(set) var overview: Overview?
    private(set) var error: String?
    private(set) var isRefreshing = false
    private(set) var busy: Set<String> = []
    private(set) var needsInstall = false
    /// A newer release's version, once a check found one.
    private(set) var update: String?
    private var loop: Task<Void, Never>?
    private var updateLoop: Task<Void, Never>?

    static let allAccounts = "*"
    static let updateKey = "update"

    var refreshInterval: Int = UserDefaults.standard.object(forKey: "refreshInterval") as? Int ?? 60 {
        didSet {
            UserDefaults.standard.set(refreshInterval, forKey: "refreshInterval")
            startLoop()
        }
    }

    var terminalApp: String = UserDefaults.standard.string(forKey: "terminalApp") ?? Terminals.defaultID {
        didSet { UserDefaults.standard.set(terminalApp, forKey: "terminalApp") }
    }

    var showsPercentage: Bool = UserDefaults.standard.object(forKey: "showsPercentage") as? Bool ?? true {
        didSet { UserDefaults.standard.set(showsPercentage, forKey: "showsPercentage") }
    }

    /// Short-lived confirmations ("Synced"), keyed like `busy`.
    private(set) var notices: [String: String] = [:]

    func notify(_ key: String, _ text: String) {
        notices[key] = text
        Task {
            try? await Task.sleep(for: .seconds(2))
            if notices[key] == text { notices[key] = nil }
        }
    }

    init() {
        switch KlaudsInstall.state() {
        case .ready:
            startLoop()
        case .missing:
            needsInstall = true
        case .outdated:
            Task {
                _ = try? await KlaudsInstall.install()
                startLoop()
            }
        }
        updateLoop = Task { [weak self] in
            while !Task.isCancelled {
                await self?.checkForUpdate()
                try? await Task.sleep(for: .seconds(6 * 3600))
            }
        }
    }

    /// Only a release install can update itself; a klauds from a git checkout is updated there.
    var canUpdate: Bool { KlaudsInstall.isManaged }

    func checkForUpdate() async {
        guard canUpdate else { return }
        if let found = try? await Updates.newer() {
            update = found
        } else {
            update = nil
        }
    }

    /// Runs `klauds update` for the CLI and this app; on success the caller relaunches the app.
    func installUpdate() async -> KlaudsCLI.Output? {
        busy.insert(Self.updateKey)
        defer { busy.remove(Self.updateKey) }
        do {
            return try await Updates.install()
        } catch {
            self.error = error.localizedDescription
            return nil
        }
    }

    var peakUsage: Double? {
        overview?.accounts.compactMap(\.peakUsage).max()
    }

    func startLoop() {
        loop?.cancel()
        let interval = refreshInterval
        loop = Task { [weak self] in
            while !Task.isCancelled {
                await self?.refresh()
                try? await Task.sleep(for: .seconds(interval))
            }
        }
    }

    func refresh() async {
        guard !isRefreshing, !needsInstall else { return }
        isRefreshing = true
        defer { isRefreshing = false }
        do {
            overview = try await KlaudsCLI.overview()
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    /// First run on a Mac without klauds: installs the bundled copy, then starts refreshing.
    func installKlauds() async -> KlaudsCLI.Output? {
        busy.insert(Self.allAccounts)
        defer { busy.remove(Self.allAccounts) }
        do {
            let output = try await KlaudsInstall.install()
            needsInstall = KlaudsInstall.state() == .missing
            if !needsInstall { startLoop() }
            return output
        } catch {
            self.error = error.localizedDescription
            return nil
        }
    }

    /// Runs a klauds command, marking the account busy meanwhile, then refreshes.
    func perform(_ arguments: [String], account: String = allAccounts) async -> KlaudsCLI.Output? {
        busy.insert(account)
        defer { busy.remove(account) }
        do {
            let output = try await KlaudsCLI.run(arguments)
            await refresh()
            return output
        } catch {
            self.error = error.localizedDescription
            return nil
        }
    }
}
