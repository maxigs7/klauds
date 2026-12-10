import AppKit

/// Updates come from the GitHub releases, installed by `klauds update` (CLI and this app together).
enum Updates {
    static let latestRelease = URL(string: "https://api.github.com/repos/maxigs7/klauds/releases/latest")!

    static var current: String {
        Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "0"
    }

    /// The latest release's version when it is newer than this app, else nil.
    static func newer() async throws -> String? {
        struct Release: Decodable { let tagName: String }
        var request = URLRequest(url: latestRelease)
        request.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        let (data, response) = try await URLSession.shared.data(for: request)
        guard (response as? HTTPURLResponse)?.statusCode == 200 else { return nil }
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        let tag = try decoder.decode(Release.self, from: data).tagName
        let latest = tag.hasPrefix("v") ? String(tag.dropFirst()) : tag
        return key(current).lexicographicallyPrecedes(key(latest)) ? latest : nil
    }

    /// Replaces this app in place but leaves it running: killing it would cut the command off mid-way.
    static func install() async throws -> KlaudsCLI.Output {
        try await KlaudsCLI.run(["update"], environment: [
            "KLAUDS_APP": Bundle.main.bundlePath,
            "KLAUDS_APP_RELAUNCH": "0",
        ])
    }

    /// Quits and opens the (new) app at the same path; the detached shell outlives this process.
    @MainActor
    static func relaunch() {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/bin/sh")
        process.arguments = ["-c", "sleep 1; /usr/bin/open \"$0\"", Bundle.main.bundlePath]
        do {
            try process.run()
        } catch {
            Actions.alert("Klauds was updated", "Open Klauds again to use the new version.")
        }
        NSApp.terminate(nil)
    }

    /// "0.10.2" -> [0, 10, 2]
    private static func key(_ version: String) -> [Int] {
        version.split(whereSeparator: { !$0.isNumber }).compactMap { Int($0) }
    }
}
