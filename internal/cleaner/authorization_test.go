// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

package cleaner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProtectedApplicationUsesSystemTrashAfterPermissionFailure(t *testing.T) {
	e, _ := testEngine(t)
	path := fakeApp(t, e.appRoots[0], "Example", "org.example.App")
	r := e.ScanApps()
	e.trash = func(string) error { return os.ErrPermission }
	called := 0
	e.trashAuthorized = func(p string) error {
		called++
		if p != path {
			t.Fatal(p)
		}
		return nil
	}
	result := e.Clean([]string{r.Apps[0].ID})
	if called != 1 || len(result.Moved) != 1 || len(result.Failed) != 0 {
		t.Fatal(called, result)
	}
}

func TestAuthorizationCancellationStopsRemainingCleanup(t *testing.T) {
	e, home := testEngine(t)
	fakeApp(t, e.appRoots[0], "Example", "org.example.App")
	put(t, filepath.Join(home, "Library/Preferences/org.example.App.plist"), e.now())
	fakeApp(t, e.appRoots[0], "Other", "org.example.Other")
	r := e.ScanApps()
	calls := 0
	e.trash = func(string) error { calls++; return os.ErrPermission }
	authCalls := 0
	e.trashAuthorized = func(string) error { authCalls++; return ErrAuthorizationCancelled }
	ids := []string{r.Apps[0].ID, r.Apps[1].ID, r.Apps[0].Related[0].ID}
	result := e.Clean(ids)
	if calls != 1 || authCalls != 1 || len(result.Moved) != 0 || len(result.Failed) != 3 {
		t.Fatal(calls, authCalls, result)
	}
}

func TestAuthorizationIsNotUsedForCachesOrOtherFailures(t *testing.T) {
	for _, app := range []bool{false, true} {
		t.Run(map[bool]string{false: "cache", true: "non-permission failure"}[app], func(t *testing.T) {
			e, _ := testEngine(t)
			var id string
			if app {
				fakeApp(t, e.appRoots[0], "Example", "org.example.App")
				id = e.ScanApps().Apps[0].ID
			} else {
				put(t, filepath.Join(e.Categories[0].Root, "cache"), e.now())
				id = e.ScanWithOptions(true).Items[0].ID
			}
			e.trash = func(string) error {
				if app {
					return errors.New("disk failure")
				}
				return os.ErrPermission
			}
			e.trashAuthorized = func(string) error { t.Fatal("unexpected authorization request"); return nil }
			if len(e.Clean([]string{id}).Moved) != 0 {
				t.Fatal("failed operation counted as moved")
			}
		})
	}
}

func TestChangedApplicationDoesNotReachAuthorization(t *testing.T) {
	e, _ := testEngine(t)
	path := fakeApp(t, e.appRoots[0], "Example", "org.example.App")
	r := e.ScanApps()
	e.trash = func(string) error { put(t, filepath.Join(path, "Contents/new-file"), e.now()); return os.ErrPermission }
	e.trashAuthorized = func(string) error { t.Fatal("changed app reached authorization"); return nil }
	if len(e.Clean([]string{r.Apps[0].ID}).Moved) != 0 {
		t.Fatal("changed app accepted")
	}
}

func TestTrashHelperResponseDoesNotConfuseAuthorizationAndMove(t *testing.T) {
	if err := decodeTrashResponse([]byte(`{"moved":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := decodeTrashResponse([]byte(`{"moved":false,"cancelled":true}`)); !errors.Is(err, ErrAuthorizationCancelled) {
		t.Fatal(err)
	}
	for _, value := range []string{`{}`, `{"moved":false,"error":"permission denied"}`, `invalid`} {
		if decodeTrashResponse([]byte(value)) == nil {
			t.Fatal("unsuccessful move counted as success", value)
		}
	}
}
