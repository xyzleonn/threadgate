import Foundation
import SchleuseCore
import UserNotifications

@MainActor
enum StatusNotifications {
    static func send(_ event: ConnectionAlerts.Event) {
        let content = UNMutableNotificationContent()
        switch event {
        case .interrupted:
            content.title = "VPN-Verbindung unbestätigt"
            content.body = "Threadgate konnte die Verbindung seit mehreren Sekunden nicht bestätigen."
        case .recovered:
            content.title = "VPN wieder verbunden"
            content.body = "Dein Server antwortet wieder durch den Tunnel."
        }
        let request = UNNotificationRequest(identifier: "vpn-status", content: content, trigger: nil)
        UNUserNotificationCenter.current().add(request) { _ in }
    }
}
