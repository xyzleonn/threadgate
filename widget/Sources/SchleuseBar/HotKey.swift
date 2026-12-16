import Carbon.HIToolbox

/// ⌃⌥V everywhere. Carbon needs no accessibility permission for this.
@MainActor
enum HotKey {
    private static var ref: EventHotKeyRef?

    static func register() {
        guard ref == nil else { return }
        var spec = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
        InstallEventHandler(
            GetApplicationEventTarget(),
            { _, _, _ in
                MainActor.assumeIsolated { Model.shared.toggle() }
                return noErr
            }, 1, &spec, nil, nil)
        let id = EventHotKeyID(signature: OSType(0x5343_484C), id: 1)  // "SCHL"
        RegisterEventHotKey(
            UInt32(kVK_ANSI_V), UInt32(controlKey | optionKey), id, GetApplicationEventTarget(), 0, &ref)
    }
}
