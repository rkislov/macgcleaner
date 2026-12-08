// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

package cleaner

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"syscall"
)

type StorageEntry struct {
	Path        string `json:"path"`
	Name        string `json:"name"`
	Group       string `json:"group"`
	Bytes       int64  `json:"bytes"`
	Partial     bool   `json:"partial"`
	Application string `json:"application"`
}
type StorageReport struct {
	Entries  []StorageEntry `json:"entries"`
	Warnings []string       `json:"warnings"`
}

// Measure allocated blocks without following symlinks or reading file contents.
// Unreadable subtrees remain visible as partial instead of being called empty.
func allocated(path string) (int64, int) {
	var bytes int64
	var skipped int
	seen := make(map[[2]uint64]bool)
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			skipped++
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			skipped++
			return nil
		}
		if stat, ok := st.Sys().(*syscall.Stat_t); ok {
			key := [2]uint64{uint64(stat.Dev), stat.Ino}
			if !seen[key] {
				bytes += stat.Blocks * 512
				seen[key] = true
			}
		}
		return nil
	})
	return bytes, skipped
}

func (e *Engine) Storage() StorageReport {
	r := StorageReport{Entries: []StorageEntry{}, Warnings: []string{}}
	applications := e.applicationNames()
	sources := []struct{ path, group string }{
		{"Library/Application Support", "Данные приложений"}, {"Library/Containers", "Контейнеры приложений"},
		{"Library/Group Containers", "Общие контейнеры"}, {"Library/Caches", "Кэши"},
		{"Library/Developer", "Разработка Apple"}, {".cache", "Кэши инструментов"},
		{".codex", "Codex"}, {".cursor", "Cursor"}, {".local/share", "Данные инструментов"},
		{".ollama", "Модели Ollama"}, {".android", "Android"}, {"Downloads", "Загрузки"},
		{".Trash", "Корзина"},
	}
	for _, source := range sources {
		root := filepath.Join(e.home, source.path)
		if err := safePath(root); err != nil {
			if !os.IsNotExist(err) {
				r.Warnings = append(r.Warnings, err.Error())
			}
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			r.Warnings = append(r.Warnings, err.Error())
			continue
		}
		var skipped int
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			path := filepath.Join(root, entry.Name())
			bytes, count := allocated(path)
			skipped += count
			if bytes >= 10*1024*1024 || count > 0 {
				application := applicationGroup("caches", entry.Name(), applications)
				switch source.path {
				case ".codex":
					application = "Codex"
				case ".cursor":
					application = "Cursor"
				case ".ollama":
					application = "Ollama"
				case ".android":
					application = "Android"
				case "Library/Developer":
					application = "Xcode"
				case "Downloads":
					application = "Загрузки"
				case ".Trash":
					application = "Корзина"
				}
				r.Entries = append(r.Entries, StorageEntry{path, entry.Name(), source.group, bytes, count > 0, application})
			}
		}
		if skipped > 0 {
			r.Warnings = append(r.Warnings, fmt.Sprintf("%s: недоступно объектов: %d; размеры неполные", source.group, skipped))
		}
	}
	sort.Slice(r.Entries, func(i, j int) bool { return r.Entries[i].Bytes > r.Entries[j].Bytes })
	return r
}
