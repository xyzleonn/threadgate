import Foundation
import Testing
@testable import SchleuseCore

@Test func failedDownloadPreservesOriginal() throws {
    let path = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: path) }
    try Data([1]).write(to: path)
    let failed = try StagedDownload(destination: path)
    #expect(throws: CocoaError.self) { try failed.commit() }
    #expect(try Data(contentsOf: path) == Data([1]))
    let success = try StagedDownload(destination: path)
    try Data([2]).write(to: success.temporary)
    try success.commit()
    #expect(try Data(contentsOf: path) == Data([2]))
    let attributes = try FileManager.default.attributesOfItem(atPath: path.path)
    #expect(attributes[.posixPermissions] as? Int == 0o600)
}
