import Foundation
import Testing
@testable import SchleuseCore

@Test func splitsTypedDnsServers() {
    #expect(splitList(" 1.1.1.1, 9.9.9.9;8.8.8.8  ") == ["1.1.1.1", "9.9.9.9", "8.8.8.8"])
    #expect(splitList("  ") == [])
}

@Test func readsTheBackupNameWithoutTrustingPaths() {
    #expect(backupName(#"attachment; filename="schleuse-backup-20261216-1200.db""#) == "schleuse-backup-20261216-1200.db")
    #expect(backupName(#"attachment; filename="../../x.db""#) == "x.db")
    #expect(backupName(nil) == "schleuse-backup.db")
}
