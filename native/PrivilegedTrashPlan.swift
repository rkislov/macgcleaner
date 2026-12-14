// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

import Foundation
import Darwin

struct PrivilegedTrashPlan {
    let source: URL
    let directory: URL
    let destination: URL
    let identity: String
    let command: String
}

func trashError(_ message: String) -> NSError {
    NSError(domain: "MacGCleaner.Trash", code: 1, userInfo: [NSLocalizedDescriptionKey: message])
}

func shellLiteral(_ value: String) -> String {
    "'" + value.replacingOccurrences(of: "'", with: "'\\''") + "'"
}

func checkedStat(_ url: URL) throws -> stat {
    guard url.path.hasPrefix("/"), !url.path.utf8.contains(0) else { throw trashError("Некорректный путь") }
    var cursor = url.standardizedFileURL
    var original = stat()
    var first = true
    while true {
        var metadata = stat()
        guard cursor.path.withCString({ lstat($0, &metadata) }) == 0 else { throw trashError("Не удалось проверить путь: \(cursor.path)") }
        guard metadata.st_mode & S_IFMT != S_IFLNK else { throw trashError("Путь содержит символическую ссылку: \(cursor.path)") }
        if first { original = metadata; first = false }
        if cursor.path == "/" { break }
        cursor.deleteLastPathComponent()
    }
    return original
}

// Only the test target substitutes /Applications with a disposable directory.
func makePrivilegedTrashPlan(source: URL, directory: URL, applications: URL = URL(fileURLWithPath: "/Applications"), requireAdministrator: Bool = true) throws -> PrivilegedTrashPlan {
    let source = source.standardizedFileURL
    let directory = directory.standardizedFileURL
    guard source.deletingLastPathComponent().path == applications.standardizedFileURL.path,
          source.pathExtension.lowercased() == "app" else {
        throw trashError("Авторизованный перенос разрешён только для .app непосредственно в /Applications")
    }
    let original = try checkedStat(source)
    let target = try checkedStat(directory)
    guard original.st_mode & S_IFMT == S_IFDIR else { throw trashError("Выбранный объект не является пакетом приложения") }
    guard target.st_mode & S_IFMT == S_IFDIR, target.st_uid == getuid(), target.st_mode & 0o777 == 0o700 else {
        throw trashError("Папка назначения должна быть вашей приватной папкой Корзины")
    }
    guard original.st_dev == target.st_dev else { throw trashError("Авторизованный перенос поддерживается только в Корзину на том же диске") }
    let destination = directory.appendingPathComponent(source.lastPathComponent)
    guard !FileManager.default.fileExists(atPath: destination.path) else { throw trashError("Объект с таким именем уже есть в папке назначения") }
    let identity = "\(original.st_dev):\(original.st_ino)"
    let targetIdentity = "\(target.st_dev):\(target.st_ino)"
    let leaf = "./" + source.lastPathComponent
    // cd anchors the destination even if its pathname is renamed concurrently.
    // The source parent /Applications is system-owned. Only immutable OS tools
    // run as root: no executable from this app is executed with elevated rights.
    let command = """
    set -eu
    \(requireAdministrator ? "[ \"$(/usr/bin/id -u)\" = '0' ]" : ":")
    cd -P \(shellLiteral(directory.path))
    [ "$(/usr/bin/stat -f '%d:%i' .)" = \(shellLiteral(targetIdentity)) ]
    [ "$(/usr/bin/stat -f '%u' .)" = \(shellLiteral(String(getuid()))) ]
    [ "$(/usr/bin/stat -f '%Lp' .)" = '700' ]
    [ ! -L \(shellLiteral(source.path)) ]
    [ -d \(shellLiteral(source.path)) ]
    [ "$(/usr/bin/stat -f '%d:%i' \(shellLiteral(source.path)))" = \(shellLiteral(identity)) ]
    [ ! -e \(shellLiteral(leaf)) ]
    [ ! -L \(shellLiteral(leaf)) ]
    /bin/mv -n -h \(shellLiteral(source.path)) \(shellLiteral(leaf))
    [ ! -e \(shellLiteral(source.path)) ]
    [ "$(/usr/bin/stat -f '%d:%i' \(shellLiteral(leaf)))" = \(shellLiteral(identity)) ]
    /usr/bin/printf '%s' 'macgcleaner-moved'
    """
    return PrivilegedTrashPlan(source: source, directory: directory, destination: destination, identity: identity, command: command)
}

func removeEmptyTrashDirectory(_ directory: URL) {
    if let entries = try? FileManager.default.contentsOfDirectory(atPath: directory.path), entries.isEmpty {
        try? FileManager.default.removeItem(at: directory)
    }
}
