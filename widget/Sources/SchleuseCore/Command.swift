import Darwin
import Foundation

/// Run only on a background worker. Keep output in memory and bound both
/// the read and the wait for exit, even if a descendant inherits stdout.
func commandOutput(_ path: String, _ arguments: [String], timeout: Duration = .seconds(3)) -> String? {
    let process = Process()
    process.executableURL = URL(fileURLWithPath: path)
    process.arguments = arguments
    let pipe = Pipe()
    process.standardOutput = pipe
    process.standardError = FileHandle.nullDevice
    process.standardInput = FileHandle.nullDevice
    do { try process.run() } catch { return nil }
    defer {
        if process.isRunning { kill(process.processIdentifier, SIGKILL) }
        try? pipe.fileHandleForReading.close()
    }

    let deadline = ContinuousClock.now + timeout
    var fd = pollfd(fd: pipe.fileHandleForReading.fileDescriptor, events: Int16(POLLIN), revents: 0)
    var buffer = [UInt8](repeating: 0, count: 8192)
    var output = Data()
    while ContinuousClock.now < deadline {
        let ready = poll(&fd, 1, 50)
        if ready == 0 || (ready < 0 && errno == EINTR) { continue }
        guard ready > 0 else { return nil }
        let count = read(fd.fd, &buffer, buffer.count)
        guard count >= 0 else { return nil }
        if count == 0 {
            while process.isRunning && ContinuousClock.now < deadline { Thread.sleep(forTimeInterval: 0.01) }
            guard !process.isRunning, process.terminationReason == .exit, process.terminationStatus == 0 else { return nil }
            return String(decoding: output, as: UTF8.self)
        }
        guard output.count + count <= 1_048_576 else { return nil }
        output.append(contentsOf: buffer.prefix(count))
    }
    return nil
}
