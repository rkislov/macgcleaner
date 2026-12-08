// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

package cleaner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDeepScanAndReviewCategories(t *testing.T) {
	e, home := testEngine(t)
	e.Categories = defaultCategories(home)
	put(t, filepath.Join(home, "Library/Caches/go-build/00/recent"), e.now())
	put(t, filepath.Join(home, "Downloads/old.dmg"), e.now().Add(-40*24*time.Hour))
	put(t, filepath.Join(home, "Downloads/document.txt"), e.now().Add(-40*24*time.Hour))
	put(t, filepath.Join(home, "Library/Application Support/MobileSync/Backup/backup/file"), e.now())
	if r := e.Scan(); len(r.Items) != 2 {
		t.Fatalf("expected old installer and backup only: %+v", r.Items)
	}
	r := e.ScanWithOptions(true)
	goCount, reviewCount := 0, 0
	for _, item := range r.Items {
		if item.Category == "go" {
			goCount++
		}
		if item.Review {
			reviewCount++
		}
		if item.Name == "document.txt" {
			t.Fatal("personal document offered as installer")
		}
		if item.Category == "caches" && item.Name == "go-build" {
			t.Fatal("Go cache counted twice")
		}
	}
	if goCount != 1 || reviewCount != 2 {
		t.Fatal(r.Items)
	}
}

func TestGroupCleanupItemsByInstalledApplication(t *testing.T) {
	e, home := testEngine(t)
	fakeApp(t, e.appRoots[0], "Example", "org.example.App")
	old := e.now().Add(-60 * 24 * time.Hour)
	put(t, filepath.Join(home, "Library/Caches/org.example.App/cache"), old)
	put(t, filepath.Join(home, "Library/Logs/Example/log"), old)
	_ = os.Chtimes(filepath.Join(home, "Library/Caches/org.example.App"), old, old)
	_ = os.Chtimes(filepath.Join(home, "Library/Logs/Example"), old, old)
	r := e.Scan()
	if len(r.Items) != 2 {
		t.Fatal(r.Items)
	}
	for _, item := range r.Items {
		if item.Application != "Example" {
			t.Fatalf("cache and logs not grouped: %+v", item)
		}
	}
	if applicationGroup("go", "go-build", nil) != "Go" {
		t.Fatal("toolchain not grouped")
	}
	if applicationGroup("caches", "unknown.folder", nil) != "unknown.folder" {
		t.Fatal("unknown folder assigned to wrong app")
	}
}

func fixtureDocker(t *testing.T) (*Engine, string, string) {
	t.Helper()
	e, home := testEngine(t)
	e.dockerBusy = func() (bool, error) { return false, nil }
	e.dockerClosed = func(string) error { return nil }
	path := filepath.Join(e.dockerRoot, "0/data/Docker.raw")
	put(t, path, e.now())
	if err := os.Truncate(path, 1024*1024*1024); err != nil {
		t.Fatal(err)
	}
	r := e.ScanDocker()
	if len(r.Disks) != 1 {
		t.Fatal(r)
	}
	if r.Disks[0].Bytes >= r.Disks[0].Logical {
		t.Fatal("sparse capacity displayed as disk use")
	}
	_ = home
	return e, path, r.Disks[0].ID
}

func TestDockerRequiresSpecificConfirmationAndSnapshot(t *testing.T) {
	e, path, id := fixtureDocker(t)
	if len(e.CleanDocker([]string{id}, "").Moved) != 0 {
		t.Fatal("unconfirmed reset accepted")
	}
	if len(e.CleanDocker([]string{path}, "УДАЛИТЬ DOCKER").Moved) != 0 {
		t.Fatal("arbitrary path accepted")
	}
	if len(e.Clean([]string{id}).Moved) != 0 {
		t.Fatal("Docker disk accepted by generic Trash operation")
	}
	result := e.CleanDocker([]string{id, id}, "УДАЛИТЬ DOCKER")
	if len(result.Moved) != 1 {
		t.Fatal(result)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("disk still exists")
	}
}

func TestDockerRejectsRunningOrUnverifiableProcesses(t *testing.T) {
	for _, failedCheck := range []bool{false, true} {
		t.Run(map[bool]string{false: "running", true: "unknown"}[failedCheck], func(t *testing.T) {
			e, path, id := fixtureDocker(t)
			e.dockerBusy = func() (bool, error) {
				if failedCheck {
					return false, errors.New("ps failed")
				}
				return true, nil
			}
			if len(e.CleanDocker([]string{id}, "УДАЛИТЬ DOCKER").Moved) != 0 {
				t.Fatal("unsafe reset accepted")
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDockerRejectsChangesDuringFinalCheck(t *testing.T) {
	e, path, id := fixtureDocker(t)
	e.dockerClosed = func(string) error { return os.Truncate(path, 4096) }
	r := e.CleanDocker([]string{id}, "УДАЛИТЬ DOCKER")
	if len(r.Moved) != 0 || len(r.Failed) != 1 {
		t.Fatal(r)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestDockerRejectsReplacedDiskSymlink(t *testing.T) {
	e, path, id := fixtureDocker(t)
	outside := filepath.Join(filepath.Dir(e.home), "outside.txt")
	put(t, outside, e.now())
	defer os.Remove(outside)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if len(e.CleanDocker([]string{id}, "УДАЛИТЬ DOCKER").Moved) != 0 {
		t.Fatal("symlink accepted")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal(err)
	}
}

func TestAllocatedDoesNotFollowLinksOrDoubleCountHardlinks(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "one")
	put(t, file, time.Now())
	before, _ := allocated(root)
	if err := os.Link(file, filepath.Join(root, "two")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/", filepath.Join(root, "outside")); err != nil {
		t.Fatal(err)
	}
	after, _ := allocated(root)
	if after != before {
		t.Fatalf("hardlink or symlink inflated size: %d != %d", after, before)
	}
}
