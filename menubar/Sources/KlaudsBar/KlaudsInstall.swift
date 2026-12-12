import Foundation

/// The klauds CLI shipped inside the app (Resources/klauds: bin/klauds and its router link bin/klauds-route). It is
/// copied to Application Support and linked into ~/.local/bin, as klauds-install.sh does, so it keeps working
/// wherever the app lives.
/// A klauds that resolves anywhere else (e.g. a git checkout) belongs to the user and is never touched.
enum KlaudsInstall {
    enum State: Equatable {
        case ready, missing, outdated
    }

    static let managed = URL(fileURLWithPath: KlaudsCLI.home)
        .appending(path: "Library/Application Support/Klauds/klauds")

    static var bundled: URL? {
        guard let url = Bundle.main.resourceURL?.appending(path: "klauds"),
              FileManager.default.isExecutableFile(atPath: url.appending(path: "bin/klauds").path) else { return nil }
        return url
    }

    static func state() -> State {
        let fm = FileManager.default
        guard fm.isExecutableFile(atPath: KlaudsCLI.executable) else {
            return bundled == nil ? .ready : .missing
        }
        let resolved = URL(fileURLWithPath: KlaudsCLI.executable).resolvingSymlinksInPath().path
        guard let bundled, resolved.hasPrefix(managed.resolvingSymlinksInPath().path + "/") else { return .ready }
        // `klauds update` may have installed a newer release than this app carries: never downgrade it.
        let mine = version(bundled), theirs = version(managed)
        if mine.lexicographicallyPrecedes(theirs) { return .ready }
        if theirs.lexicographicallyPrecedes(mine) { return .outdated }
        guard let a = read(bundled, ".bundle-id"), let b = read(managed, ".bundle-id") else { return .ready }
        return a == b ? .ready : .outdated
    }

    /// Whether ~/.local/bin/klauds is the copy in Application Support, the only one `klauds update` updates.
    static var isManaged: Bool {
        let resolved = URL(fileURLWithPath: KlaudsCLI.executable).resolvingSymlinksInPath().path
        return FileManager.default.isExecutableFile(atPath: KlaudsCLI.executable)
            && resolved.hasPrefix(managed.resolvingSymlinksInPath().path + "/")
    }

    static func install() async throws -> KlaudsCLI.Output {
        guard let bundled else { throw KlaudsCLI.Failure.failed("This build has no bundled klauds (use build.sh).") }
        let fm = FileManager.default
        try fm.createDirectory(at: managed.deletingLastPathComponent(), withIntermediateDirectories: true)
        if fm.fileExists(atPath: managed.path) {
            try fm.removeItem(at: managed)
        }
        try fm.copyItem(at: bundled, to: managed)
        // A downloaded app passes its quarantine flag on to copies; the scripts run from a terminal.
        _ = try await KlaudsCLI.exec("/usr/bin/xattr", ["-dr", "com.apple.quarantine", managed.path])
        let binDir = URL(fileURLWithPath: KlaudsCLI.executable).deletingLastPathComponent()
        try fm.createDirectory(at: binDir, withIntermediateDirectories: true)
        for name in ["klauds", "klauds-route"] {
            let link = binDir.appending(path: name)
            try? fm.removeItem(at: link)
            try fm.createSymbolicLink(at: link, withDestinationURL: managed.appending(path: "bin/\(name)"))
        }
        return KlaudsCLI.Output(status: 0, text: "installed klauds in \(managed.path), linked into \(binDir.path)")
    }

    private static func read(_ dir: URL, _ name: String) -> String? {
        try? String(contentsOf: dir.appending(path: name), encoding: .utf8)
            .trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// "0.10.2" -> [0, 10, 2]; a missing VERSION sorts first.
    private static func version(_ dir: URL) -> [Int] {
        (read(dir, "VERSION") ?? "").split(whereSeparator: { !$0.isNumber }).compactMap { Int($0) }
    }
}
