// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

import AppKit
import Foundation

private func respond(moved: Bool, error: String = "", cancelled: Bool = false, trashPath: String = "") -> Never {
    let response: [String: Any] = ["moved": moved, "error": error, "cancelled": cancelled, "trashPath": trashPath]
    if let data = try? JSONSerialization.data(withJSONObject: response) {
        FileHandle.standardOutput.write(data)
        FileHandle.standardOutput.write(Data([10]))
    }
    exit(0)
}

private func wasCancelled(_ error: NSError?) -> Bool {
    guard let error else { return false }
    if error.domain == NSCocoaErrorDomain && error.code == NSUserCancelledError { return true }
    if error.domain == NSOSStatusErrorDomain && (error.code == -128 || error.code == -60006) { return true }
    return wasCancelled(error.userInfo[NSUnderlyingErrorKey] as? NSError)
}

guard CommandLine.arguments.count == 2, CommandLine.arguments[1].hasPrefix("/") else {
    respond(moved: false, error: "Ожидается абсолютный путь к выбранной программе")
}
let url = URL(fileURLWithPath: CommandLine.arguments[1])
guard url.pathExtension.lowercased() == "app" else {
    respond(moved: false, error: "Системный перенос разрешён только для пакетов .app")
}
let application = NSApplication.shared
application.setActivationPolicy(.accessory)
DispatchQueue.main.async {
    NSWorkspace.shared.recycle([url]) { movedURLs, error in
        // A non-empty result is the actual operation result, not a successful
        // authentication followed by an unprivileged retry.
        let moved = movedURLs[url] != nil
        respond(moved: moved, error: error?.localizedDescription ?? "", cancelled: !moved && wasCancelled(error as NSError?), trashPath: movedURLs[url]?.path ?? "")
    }
}
application.run()
