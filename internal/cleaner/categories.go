// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

package cleaner

import "path/filepath"

func defaultCategories(home string) []Category {
	category := func(id, name, description, relative string, days int, whole, review bool) Category {
		return Category{ID: id, Name: name, Description: description, Root: filepath.Join(home, relative), Days: days, Whole: whole, Review: review}
	}
	return []Category{
		category("caches", "Кэши приложений", "Восстанавливаемые данные. Перед очисткой закройте приложения.", "Library/Caches", 7, false, false),
		category("logs", "Журналы", "Старые диагностические журналы.", "Library/Logs", 30, false, false),
		category("xcode", "Сборки Xcode", "DerivedData. Следующая сборка займёт больше времени.", "Library/Developer/Xcode/DerivedData", 14, false, false),
		category("go", "Кэш Go", "Результаты компиляции. Исходники и установленные программы сохраняются.", "Library/Caches/go-build", 7, true, false),
		category("brew", "Кэш Homebrew", "Загруженные пакеты, которые можно скачать снова.", "Library/Caches/Homebrew", 7, true, false),
		category("npm", "Кэш npm", "Кэш загруженных пакетов, без настроек npm.", ".npm/_cacache", 7, true, false),
		category("gradle", "Кэш Gradle", "Зависимости и результаты сборок. Закройте IDE и Gradle.", ".gradle/caches", 7, false, false),
		category("xdg", "Кэши инструментов", "Содержимое ~/.cache. Приложения могут скачать его повторно.", ".cache", 7, false, false),
		category("installers", "Установщики", "Только .dmg и .pkg из Загрузок старше 30 дней. Выберите вручную.", "Downloads", 30, false, true),
		category("ios-backups", "Копии iPhone / iPad", "Резервные копии устройств: могут быть единственной копией данных. Только ручной выбор.", "Library/Application Support/MobileSync/Backup", 0, false, true),
		category("xcode-archives", "Архивы Xcode", "Архивы релизов и отладочные символы. Могут понадобиться для старых версий.", "Library/Developer/Xcode/Archives", 0, false, true),
		category("android-cache", "Кэш Android", "Временные файлы Android SDK, без виртуальных устройств.", ".android/cache", 7, false, false),
	}
}
