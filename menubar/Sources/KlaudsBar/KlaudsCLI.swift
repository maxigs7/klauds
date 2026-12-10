import Foundation

enum KlaudsCLI {
    struct Output: Sendable {
        let status: Int32
        let text: String
        var succeeded: Bool { status == 0 }
    }

    enum Failure: LocalizedError {
        case missing(String)
        case failed(String)

        var errorDescription: String? {
            switch self {
            case .missing(let path): "klauds not found at \(path) (run install.sh)"
            case .failed(let text): text
            }
        }
    }

    static let home = FileManager.default.homeDirectoryForCurrentUser.path
    static let executable = "\(home)/.local/bin/klauds"

    /// A GUI app starts with launchd's minimal PATH; klauds needs claude, jq and python3.
    /// Session variables of a parent Claude process are dropped so they never leak into an account.
    static var environment: [String: String] {
        var env = ProcessInfo.processInfo.environment.filter { key, _ in
            !key.hasPrefix("CLAUDE") && !key.hasPrefix("KLAUDS_ACCOUNT")
        }
        let preferred = ["\(home)/.local/bin", "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"]
        let current = (env["PATH"] ?? "").split(separator: ":").map(String.init)
        env["PATH"] = (preferred + current.filter { !preferred.contains($0) }).joined(separator: ":")
        return env
    }

    static func run(_ arguments: [String], environment extra: [String: String] = [:]) async throws -> Output {
        guard FileManager.default.isExecutableFile(atPath: executable) else { throw Failure.missing(executable) }
        return try await exec(executable, arguments, environment: extra)
    }

    static func exec(_ path: String, _ arguments: [String], environment extra: [String: String] = [:]) async throws -> Output {
        try await withCheckedThrowingContinuation { continuation in
            DispatchQueue.global(qos: .userInitiated).async {
                let process = Process()
                process.executableURL = URL(fileURLWithPath: path)
                process.arguments = arguments
                process.environment = environment.merging(extra) { _, new in new }
                process.currentDirectoryURL = URL(fileURLWithPath: home)
                process.standardInput = FileHandle.nullDevice
                let pipe = Pipe()
                process.standardOutput = pipe
                process.standardError = pipe
                do {
                    try process.run()
                } catch {
                    continuation.resume(throwing: error)
                    return
                }
                let data = pipe.fileHandleForReading.readDataToEndOfFile()
                process.waitUntilExit()
                continuation.resume(returning: Output(status: process.terminationStatus,
                                                      text: String(decoding: data, as: UTF8.self)))
            }
        }
    }

    static func overview() async throws -> Overview {
        let output = try await run(["overview"])
        guard output.succeeded else { throw Failure.failed(output.text.trimmingCharacters(in: .whitespacesAndNewlines)) }
        return try Overview.decode(Data(output.text.utf8))
    }
}
