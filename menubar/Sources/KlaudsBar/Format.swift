import SwiftUI

enum Format {
    /// A warning color from 60% up; below that usage gets no color of its own.
    static func level(_ used: Double) -> Color? {
        used >= 80 ? .red : used >= 60 ? .orange : nil
    }

    static func symbol(for used: Double?) -> String {
        guard let used else { return "gauge.with.dots.needle.0percent" }
        switch used {
        case ..<25: return "gauge.with.dots.needle.0percent"
        case ..<45: return "gauge.with.dots.needle.33percent"
        case ..<60: return "gauge.with.dots.needle.50percent"
        case ..<80: return "gauge.with.dots.needle.67percent"
        default: return "gauge.with.dots.needle.100percent"
        }
    }

    static func until(_ date: Date, now: Date = .now) -> String {
        let left = Int(date.timeIntervalSince(now))
        guard left > 0 else { return "now" }
        let days = left / 86_400, hours = left % 86_400 / 3_600, minutes = left % 3_600 / 60
        if days > 0 { return "\(days)d \(hours)h" }
        if hours > 0 { return "\(hours)h \(String(format: "%02d", minutes))m" }
        return "\(minutes)m"
    }

    static func ago(_ date: Date) -> String {
        date.formatted(.relative(presentation: .named))
    }

    static func tokens(_ count: Int) -> String {
        switch count {
        case 1_000_000...: return String(format: "%.1fM", Double(count) / 1_000_000)
        case 1_000...: return "\(count / 1_000)k"
        default: return "\(count)"
        }
    }

    static func cost(_ usd: Double) -> String {
        String(format: "$%.2f", usd)
    }

    static func path(_ path: String) -> String {
        let home = KlaudsCLI.home
        return path == home ? "~" : path.hasPrefix(home + "/") ? "~" + path.dropFirst(home.count) : path
    }

    static func expand(_ path: String) -> String {
        path == "~" ? KlaudsCLI.home : path.hasPrefix("~/") ? KlaudsCLI.home + path.dropFirst(1) : path
    }
}
