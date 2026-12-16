// swift-tools-version: 6.2
import PackageDescription

let package = Package(
    name: "SchleuseBar",
    platforms: [.macOS(.v26)],
    targets: [
        .target(name: "SchleuseCore"),
        .executableTarget(name: "SchleuseBar", dependencies: ["SchleuseCore"]),
        .testTarget(name: "SchleuseCoreTests", dependencies: ["SchleuseCore"]),
    ]
)
