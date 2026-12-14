// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

import Foundation

@main struct PrivilegedTrashPlanTests {
    static let manager = FileManager.default

    static func run(_ command: String) throws -> (Int32, String) {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/bin/sh")
        process.arguments = ["-c", command]
        let output = Pipe()
        process.standardOutput = output
        process.standardError = Pipe()
        try process.run()
        process.waitUntilExit()
        return (process.terminationStatus, String(decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self))
    }

    static func expectFailure(_ operation: () throws -> Void) {
        do { try operation(); fatalError("Expected validation failure") } catch {}
    }

    static func main() throws {
        let root = URL(fileURLWithPath: manager.currentDirectoryPath).appendingPathComponent("build/macgcleaner-plan-" + UUID().uuidString)
        try manager.createDirectory(at: root, withIntermediateDirectories: false)
        defer { try? manager.removeItem(at: root) }
        let applications = root.appendingPathComponent("Applications")
        try manager.createDirectory(at: applications, withIntermediateDirectories: false)

        func fixture(_ name: String) throws -> URL {
            let url = applications.appendingPathComponent(name)
            try manager.createDirectory(at: url, withIntermediateDirectories: false)
            try Data("fixture".utf8).write(to: url.appendingPathComponent("test-data"))
            return url
        }
        func destination() throws -> URL {
            let url = root.appendingPathComponent(UUID().uuidString)
            try manager.createDirectory(at: url, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
            return url
        }

        // Execute the exact bounded command without elevation on owned fixtures.
        for name in ["Example.app", "Quote ' $(touch injected) `touch injected` ;\n.app"] {
            let source = try fixture(name)
            let directory = try destination()
            let protectedPlan = try makePrivilegedTrashPlan(source: source, directory: directory, applications: applications)
            let unprivileged = try run(protectedPlan.command)
            precondition(unprivileged.0 != 0 && manager.fileExists(atPath: source.path), "Production move ran without root")
            let plan = try makePrivilegedTrashPlan(source: source, directory: directory, applications: applications, requireAdministrator: false)
            let result = try run(plan.command)
            precondition(result.0 == 0 && result.1 == "macgcleaner-moved", "Move command failed")
            precondition(!manager.fileExists(atPath: source.path) && manager.fileExists(atPath: plan.destination.path))
            precondition(!manager.fileExists(atPath: directory.appendingPathComponent("injected").path), "Shell injection executed")
        }

        let original = try fixture("Changed.app")
        let changedPlan = try makePrivilegedTrashPlan(source: original, directory: destination(), applications: applications)
        try manager.moveItem(at: original, to: applications.appendingPathComponent("Retained.app"))
        _ = try fixture("Changed.app")
        let changedResult = try run(changedPlan.command)
        precondition(changedResult.0 != 0, "Replaced inode accepted")
        precondition(manager.fileExists(atPath: original.path))

        let symlink = applications.appendingPathComponent("Link.app")
        try manager.createSymbolicLink(at: symlink, withDestinationURL: original)
        expectFailure { _ = try makePrivilegedTrashPlan(source: symlink, directory: destination(), applications: applications) }
        expectFailure { _ = try makePrivilegedTrashPlan(source: original, directory: destination()) }
        let publicDirectory = try destination()
        try manager.setAttributes([.posixPermissions: 0o755], ofItemAtPath: publicDirectory.path)
        expectFailure { _ = try makePrivilegedTrashPlan(source: original, directory: publicDirectory, applications: applications) }

        let fresh = try fixture("Destination.app")
        let directory = try destination()
        let plan = try makePrivilegedTrashPlan(source: fresh, directory: directory, applications: applications)
        try manager.moveItem(at: directory, to: root.appendingPathComponent("retained-directory"))
        let otherDirectory = try destination()
        try manager.createSymbolicLink(at: directory, withDestinationURL: otherDirectory)
        let replacedDestinationResult = try run(plan.command)
        precondition(replacedDestinationResult.0 != 0, "Replaced destination accepted")
        precondition(manager.fileExists(atPath: fresh.path))
        let raceSource = try fixture("Race.app")
        let raceDirectory = try destination()
        let outside = try destination()
        let racePlan = try makePrivilegedTrashPlan(source: raceSource, directory: raceDirectory, applications: applications, requireAdministrator: false)
        // Simulate a symlink appearing after the last preflight check, exactly
        // before mv. BSD mv must not follow it into a directory outside Trash.
        let racedCommand = racePlan.command.replacingOccurrences(of: "/bin/mv -n -h", with: "/bin/ln -s " + shellLiteral(outside.path) + " " + shellLiteral("./" + raceSource.lastPathComponent) + "\n/bin/mv -n -h")
        precondition(racedCommand != racePlan.command)
        let racedResult = try run(racedCommand)
        precondition(racedResult.0 != 0 && manager.fileExists(atPath: raceSource.path), "Late destination symlink redirected move")
        precondition(!manager.fileExists(atPath: outside.appendingPathComponent(raceSource.lastPathComponent).path))
        print("Native trash checks passed: bounded move, shell quoting, scope, symlinks, source and destination identity.")
    }
}
