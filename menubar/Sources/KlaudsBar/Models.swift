import Foundation

struct Overview: Decodable, Sendable {
    let generatedAt: Date
    let configHome: String
    let accounts: [Account]

    static func decode(_ data: Data) throws -> Overview {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        decoder.dateDecodingStrategy = .iso8601
        return try decoder.decode(Overview.self, from: data)
    }
}

struct Account: Decodable, Sendable, Identifiable {
    let name: String
    let configDir: String
    let isDefault: Bool
    let email: String?
    let organization: String?
    let sessions: Int?
    let routes: [String]
    let recentDirs: [String]
    let settingsOverride: String?
    let limits: Limits?
    let activity: Activity

    var id: String { name }
    var signedIn: Bool { email != nil }

    /// Windows that reset since they were last seen no longer say anything about current usage.
    var peakUsage: Double? {
        [limits?.fiveHour, limits?.sevenDay].compactMap { $0 }.filter { !$0.resetPassed }.map(\.used).max()
    }

    /// Claude names a personal account's organization "<email>'s Organization".
    var organizationLabel: String {
        guard let organization, !organization.hasSuffix("'s Organization"),
              email.map({ !organization.contains($0) }) ?? true
        else { return "Personal" }
        return organization
    }

    /// Recent folders first, then the account's route prefixes; never "*".
    var sessionFolders: [String] {
        var out: [String] = []
        for dir in recentDirs + routes.filter({ $0 != "*" }).map(Format.expand) where !out.contains(dir) {
            out.append(dir)
        }
        return out
    }
}

struct Limits: Decodable, Sendable {
    let fiveHour: LimitWindow?
    let sevenDay: LimitWindow?
    let updatedAt: Date
}

struct LimitWindow: Decodable, Sendable {
    let used: Double
    let resetsAt: Date?
    let resetPassed: Bool
}

struct Activity: Decodable, Sendable {
    let today: Totals
    let week: Totals
    let lastActive: Date?
}

struct Totals: Decodable, Sendable {
    let sessions: Int
    let costUsd: Double
    let inputTokens: Int
    let outputTokens: Int
    let linesAdded: Int
    let linesRemoved: Int
}
