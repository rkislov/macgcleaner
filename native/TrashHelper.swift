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

@main struct TrashHelper {
    static func main() {
        guard CommandLine.arguments.count == 2, CommandLine.arguments[1].hasPrefix("/") else {
            respond(moved: false, error: "Ожидается абсолютный путь к выбранной программе")
        }
        let source = URL(fileURLWithPath: CommandLine.arguments[1]).standardizedFileURL
        guard source.deletingLastPathComponent().path == "/Applications", source.pathExtension.lowercased() == "app" else {
            respond(moved: false, error: "Авторизованный перенос разрешён только для .app непосредственно в /Applications")
        }
        let application = NSApplication.shared
        application.setActivationPolicy(.accessory)
        DispatchQueue.main.async { perform(source) }
        application.run()
    }

    static func perform(_ source: URL) {
        let manager = FileManager.default
        let trash = manager.homeDirectoryForCurrentUser.appendingPathComponent(".Trash")
        let directory = trash.appendingPathComponent("MacGCleaner " + UUID().uuidString)
        do {
            _ = try checkedStat(source)
            _ = try checkedStat(trash)
            try manager.createDirectory(at: directory, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
            let plan = try makePrivilegedTrashPlan(source: source, directory: directory)
            // Fixed script; the validated command is passed as a descriptor,
            // never interpolated into AppleScript. No password is supplied.
            let handler = "authorized_move_" + UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
            let text = """
            on \(handler)(commandText, promptText)
                return do shell script commandText with administrator privileges with prompt promptText
            end \(handler)
            """
            guard let script = NSAppleScript(source: text) else { throw trashError("Не удалось подготовить системную авторизацию") }
            let event = NSAppleEventDescriptor(eventClass: 0x61736372, eventID: 0x70736272, targetDescriptor: nil, returnID: -1, transactionID: 0)
            event.setParam(NSAppleEventDescriptor(string: handler), forKeyword: 0x736e616d)
            let arguments = NSAppleEventDescriptor.list()
            arguments.insert(NSAppleEventDescriptor(string: plan.command), at: 1)
            arguments.insert(NSAppleEventDescriptor(string: "MacGCleaner: переместить «\(source.lastPathComponent)» из /Applications в вашу Корзину. Отмена сохранит программу."), at: 2)
            event.setParam(arguments, forKeyword: 0x2d2d2d2d)
            var failure: NSDictionary?
            let result = script.executeAppleEvent(event, error: &failure)
            if let failure {
                let code = (failure[NSAppleScript.errorNumber] as? NSNumber)?.intValue ?? 0
                let cancelled = code == -128 || code == -60006
                let message = failure[NSAppleScript.errorMessage] as? String ?? "Системная авторизация или перенос не выполнены"
                removeEmptyTrashDirectory(directory)
                respond(moved: false, error: message, cancelled: cancelled)
            }
            guard result.stringValue == "macgcleaner-moved", !manager.fileExists(atPath: source.path) else {
                throw trashError("Системный перенос не подтвердил перемещение программы")
            }
            let moved = try checkedStat(plan.destination)
            guard "\(moved.st_dev):\(moved.st_ino)" == plan.identity else { throw trashError("Идентификатор перемещённой программы не совпал") }
            respond(moved: true, trashPath: plan.destination.path)
        } catch {
            removeEmptyTrashDirectory(directory)
            respond(moved: false, error: error.localizedDescription)
        }
    }
}
