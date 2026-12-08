// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "KlaudsBar",
    platforms: [.macOS(.v14)],
    targets: [
        .executableTarget(name: "KlaudsBar", path: "Sources/KlaudsBar")
    ]
)
