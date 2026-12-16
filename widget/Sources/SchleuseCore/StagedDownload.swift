import Foundation
import Darwin

/// A private staging directory on the destination volume makes rename atomic.
public struct StagedDownload {
    public let temporary: URL
    private let directory: URL
    private let destination: URL

    public init(destination: URL) throws {
        self.destination = destination
        directory = destination.deletingLastPathComponent().appendingPathComponent(".schleuse-" + UUID().uuidString)
        temporary = directory.appendingPathComponent("download")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: false,
                                                attributes: [.posixPermissions: 0o700])
    }

    public func commit() throws {
        defer { discard() }
        guard chmod(temporary.path, 0o600) == 0, rename(temporary.path, destination.path) == 0 else {
            throw CocoaError(.fileWriteUnknown)
        }
    }

    public func discard() { try? FileManager.default.removeItem(at: directory) }
}
