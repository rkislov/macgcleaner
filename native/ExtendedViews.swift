// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

import SwiftUI
import AppKit

struct StorageEntry: Decodable, Identifiable {
    let path: String
    let name: String
    let group: String
    let bytes: Int64
    let partial: Bool
    let application: String
    var id: String { path }
}
struct StorageGroup: Identifiable {
    let name: String
    let entries: [StorageEntry]
    var id: String { name }
    var bytes: Int64 { entries.reduce(0) { $0 + $1.bytes } }
}
struct StorageReport: Decodable { let entries: [StorageEntry]; let warnings: [String] }
struct DockerDisk: Decodable, Identifiable { let id: String; let path: String; let bytes: Int64; let logical: Int64 }
struct DockerReport: Decodable { let disks: [DockerDisk]; let warnings: [String]; let running: Bool; let total: Int64 }

extension CleanerView {
    var storageResults: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("Крупные папки · от 10 МБ").font(.headline)
                Spacer()
                if !model.storageWarnings.isEmpty { Button("Ограничения доступа: \(model.storageWarnings.count)") { model.showWarnings = true }.buttonStyle(.link) }
            }.padding(16)
            Text("«Системные данные» — общая категория macOS. Здесь видны доступные данные приложений, виртуальные диски, модели и кэши. Это не список мусора: открывайте папки в Finder или используйте соответствующий раздел очистки.")
                .font(.system(size: 12)).foregroundStyle(.secondary).padding(.horizontal, 16).padding(.bottom, 14)
            Picker("Группировать", selection: $model.grouping) {
                Text("По приложению").tag("application")
                Text("По категории").tag("category")
                Text("Без группировки").tag("none")
            }.pickerStyle(.segmented).labelsHidden().frame(maxWidth: 450).padding(.horizontal,16).padding(.bottom,12)
            Divider()
            if model.busy {
                VStack(spacing: 16) { ProgressView(); Text(model.status).font(.callout) }.frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if !model.storageScanned {
                VStack(spacing: 15) {
                    Image(systemName: "chart.bar.xaxis").font(.system(size: 43, weight: .light)).foregroundStyle(accent)
                    Text("Найдём, куда ушло место").font(.title3.bold())
                    Text("Обход только метаданных. Недоступные папки будут отмечены.").font(.callout).foregroundStyle(.secondary)
                    Button("Проанализировать", action: model.scanStorage).buttonStyle(.borderedProminent)
                }.frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ScrollView {
                    LazyVStack(spacing: 0) {
                        if model.grouping == "none" {
                            ForEach(model.storageEntries) { entry in storageRow(entry) }
                        } else {
                            ForEach(model.storageGroups) { group in
                                HStack {
                                    Text(group.name).font(.system(size: 13, weight: .bold))
                                    Text("Объектов: \(group.entries.count)").font(.system(size: 10)).foregroundStyle(.secondary)
                                    Spacer()
                                    Text(sizeString(group.bytes)).font(.system(size: 12, weight: .semibold))
                                }.padding(.horizontal,16).padding(.vertical,11).background(accent.opacity(0.06))
                                ForEach(group.entries) { entry in storageRow(entry) }
                            }
                        }
                    }
                }
            }
        }.frame(maxWidth: .infinity, maxHeight: .infinity).background(Color(nsColor: .controlBackgroundColor), in: RoundedRectangle(cornerRadius: 13))
            .overlay(RoundedRectangle(cornerRadius: 13).strokeBorder(Color.primary.opacity(0.08)))
    }

    private func storageRow(_ entry: StorageEntry) -> some View {
        VStack(spacing: 0) {
            HStack(spacing: 14) {
                Image(systemName: entry.partial ? "folder.badge.questionmark" : "folder")
                    .font(.title2).foregroundStyle(entry.partial ? .orange : accent)
                VStack(alignment: .leading, spacing: 5) {
                    Text(entry.name).font(.system(size: 13, weight: .semibold))
                    Text(entry.group + " · " + entry.path.replacingOccurrences(of: NSHomeDirectory(), with: "~"))
                        .font(.system(size: 10)).foregroundStyle(.secondary).lineLimit(1).truncationMode(.middle)
                    if entry.partial { Text("Размер неполный: часть файлов недоступна").font(.system(size: 10)).foregroundStyle(.orange) }
                }
                Spacer()
                Text(sizeString(entry.bytes)).font(.system(size: 13, weight: .semibold)).monospacedDigit()
                Button("В Finder") { NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: entry.path)]) }.buttonStyle(.borderless)
            }.padding(15)
            Divider().padding(.leading, 50)
        }
    }

    var dockerResults: some View {
        VStack(alignment: .leading, spacing: 18) {
            Label("Полный сброс локальных данных", systemImage: "shippingbox").font(.title3.bold())
            Text("Удаляет виртуальные диски Docker: все контейнеры, образы, тома с базами данных и кэш сборок. Приложение Docker и файлы проектов вне его виртуальных дисков сохраняются.")
                .font(.system(size: 13)).foregroundStyle(.secondary)
            Label("Удаление без Корзины. Восстановление средствами приложения невозможно.", systemImage: "exclamationmark.triangle")
                .font(.system(size: 12, weight: .medium)).foregroundStyle(.orange)
            Divider()
            if model.busy {
                VStack(spacing: 15) { ProgressView(); Text(model.status).font(.callout) }.frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let report = model.dockerReport {
                if report.running {
                    Label("Docker работает. Выберите Quit Docker Desktop, затем повторите проверку.", systemImage: "pause.circle").foregroundStyle(.orange)
                }
                if report.disks.isEmpty {
                    VStack(spacing: 14) {
                        Image(systemName: report.warnings.isEmpty ? "checkmark.seal" : "exclamationmark.triangle").font(.system(size: 42, weight: .light)).foregroundStyle(accent)
                        Text(report.warnings.isEmpty ? "Локальные диски Docker не найдены" : "Не удалось полностью проверить Docker").font(.headline)
                        Text("Проверяется стандартная папка Docker Desktop. Диски, перенесённые в другое место, здесь не отображаются.")
                            .font(.callout).foregroundStyle(.secondary).multilineTextAlignment(.center)
                    }.frame(maxWidth: .infinity, maxHeight: .infinity)
                } else {
                    ForEach(report.disks) { disk in
                        VStack(alignment: .leading, spacing: 9) {
                            HStack { Text(URL(fileURLWithPath: disk.path).lastPathComponent).font(.headline); Spacer(); Text(sizeString(disk.bytes)).font(.title2.bold()) }
                            Text(disk.path.replacingOccurrences(of: NSHomeDirectory(), with: "~")).font(.system(size: 11)).foregroundStyle(.secondary).textSelection(.enabled)
                            Text("Занято на диске: \(sizeString(disk.bytes)). Виртуальная ёмкость: \(sizeString(disk.logical)) — это не занимаемое место.")
                                .font(.system(size: 11)).foregroundStyle(.secondary)
                        }.padding(16).background(accent.opacity(0.05), in: RoundedRectangle(cornerRadius: 10))
                    }
                    Spacer()
                }
                if !report.warnings.isEmpty { Button("Показать ограничения проверки") { model.showWarnings = true }.buttonStyle(.link) }
            } else {
                VStack(spacing: 16) {
                    Image(systemName: "shippingbox").font(.system(size: 43, weight: .light)).foregroundStyle(accent)
                    Text("Сначала проверим объём и состояние Docker").font(.headline)
                    Button("Проверить Docker", action: model.scanDocker).buttonStyle(.borderedProminent)
                }.frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }.padding(22).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .background(Color(nsColor: .controlBackgroundColor), in: RoundedRectangle(cornerRadius: 13))
            .overlay(RoundedRectangle(cornerRadius: 13).strokeBorder(Color.primary.opacity(0.08)))
    }

    var dockerConfirmationView: some View {
        VStack(alignment: .leading, spacing: 18) {
            Label("Безвозвратно удалить все данные Docker?", systemImage: "exclamationmark.triangle.fill").font(.title3.bold()).foregroundStyle(.red)
            Text("Все локальные образы, контейнеры, тома, базы данных внутри томов и кэш сборок будут потеряны. Выбранный объём на диске: \(sizeString(model.dockerReport?.total ?? 0)).")
            Text("Для подтверждения введите УДАЛИТЬ DOCKER:").font(.callout)
            TextField("УДАЛИТЬ DOCKER", text: $model.dockerConfirmation).textFieldStyle(.roundedBorder)
            HStack {
                Button("Отмена") { model.showDockerConfirm = false }.keyboardShortcut(.cancelAction)
                Spacer()
                Button("Удалить данные безвозвратно", role: .destructive, action: model.cleanDocker)
                    .buttonStyle(.borderedProminent).tint(.red).disabled(model.dockerConfirmation != "УДАЛИТЬ DOCKER")
            }
        }.padding(28).frame(width: 560)
    }
}
