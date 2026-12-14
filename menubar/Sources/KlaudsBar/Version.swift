/// Version order shared with `klauds update` (selfupdate.Older): numbers compare in order ("0.10.2" -> 0, 10, 2),
/// a pre-release ("1.0.0-alpha.1") is older than its release, and build metadata ("+abc") is ignored.
enum Version {
    static func older(_ a: String, _ b: String) -> Bool {
        let x = parse(a), y = parse(b)
        if x.core != y.core { return x.core.lexicographicallyPrecedes(y.core) }
        if x.isPre != y.isPre { return x.isPre }
        return x.pre.lexicographicallyPrecedes(y.pre)
    }

    private static func parse(_ version: String) -> (core: [Int], pre: [Int], isPre: Bool) {
        let release = version.split(separator: "+", maxSplits: 1, omittingEmptySubsequences: false).first ?? ""
        let parts = release.split(separator: "-", maxSplits: 1, omittingEmptySubsequences: false)
        return (numbers(parts.first ?? ""), parts.count > 1 ? numbers(parts[1]) : [], parts.count > 1)
    }

    private static func numbers(_ s: Substring) -> [Int] {
        s.split(whereSeparator: { !$0.isNumber }).compactMap { Int($0) }
    }
}
