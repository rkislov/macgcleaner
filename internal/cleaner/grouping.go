// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

package cleaner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Read bundle metadata only: grouping never changes the cleanup allowlist.
func (e *Engine) applicationNames() map[string]string {
	names := make(map[string]string)
	for _, root := range e.appRoots {
		if safePath(root) != nil {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".app") {
				continue
			}
			var info struct {
				BundleID string `json:"bundleID"`
				Name     string `json:"name"`
			}
			if json.Unmarshal([]byte(bundleInfo(filepath.Join(root, entry.Name()))), &info) != nil || info.BundleID == "" {
				continue
			}
			name := info.Name
			if name == "" {
				name = strings.TrimSuffix(entry.Name(), ".app")
			}
			names[strings.ToLower(info.BundleID)] = name
			names[strings.ToLower(name)] = name
		}
	}
	return names
}

func applicationGroup(category, name string, applications map[string]string) string {
	switch category {
	case "go":
		return "Go"
	case "brew":
		return "Homebrew"
	case "npm":
		return "npm"
	case "gradle":
		return "Gradle"
	case "xcode", "xcode-archives":
		return "Xcode"
	case "android-cache":
		return "Android"
	case "ios-backups":
		return "iPhone / iPad"
	case "installers":
		return "Установщики"
	}
	key := strings.ToLower(name)
	key = strings.TrimSuffix(key, ".shipit")
	key = strings.TrimSuffix(key, ".savedstate")
	if value := applications[key]; value != "" {
		return value
	}
	aliases := map[string]string{"google": "Google", "google chrome": "Google", "com.google.chrome": "Google", "codex": "Codex", "codex-runtimes": "Codex", "cursor": "Cursor", "com.todesktop.230313mzl4w4u92": "Cursor", "pip": "Python / pip", "puppeteer": "Puppeteer", "winetricks": "Wine", "fontconfig": "Fontconfig"}
	if value := aliases[key]; value != "" {
		return value
	}
	return name
}
