package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEquipmentAppearanceConfirmation(t *testing.T) {
	// Always use an isolated copy, even when a real fixture directory is set.
	dir := t.TempDir()
	path := filepath.Join(dir, "bfsgame00.sav")
	systemPath := filepath.Join(dir, "bfssystem.sav")
	game := fixture(t).Save.Bytes()
	system := make([]byte, 1688)
	system[0] = 5
	if err := os.WriteFile(path, game, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(systemPath, system, 0600); err != nil {
		t.Fatal(err)
	}
	a := New()
	if err := a.Load(path); err != nil {
		t.Fatal(err)
	}
	a.Page = 1
	*a.tab("characterTabs") = 3
	tt := ui.NewTester(a.View, 860, 600)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(a.T(label)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("UnlockAppearances")
	if !a.confirmAppearances || !tt.Focused(a.T("Cancel")) {
		t.Fatal("confirmation must default to cancel")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.confirmAppearances {
		t.Fatal("dialog still open")
	}
	for f, want := range map[string][]byte{path: game, systemPath: system} {
		if got, err := os.ReadFile(f); err != nil || !bytes.Equal(got, want) {
			t.Fatal("cancel changed", f, err)
		}
	}
	click("UnlockAppearances")
	click("BackupAndSave")
	if p, ok := a.Session.Appearances(); !ok || p.System != 1477 || p.Current != 1477 || a.confirmAppearances {
		t.Fatal(a.Status, p)
	}
	if err := os.WriteFile(path, game, 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.Load(path); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	info, err := os.Stat(systemPath)
	if err != nil {
		t.Fatal(err)
	}
	click("SyncAppearances")
	click("BackupAndSave")
	if p, _ := a.Session.Appearances(); p.Current != 1477 {
		t.Fatal("sync failed", a.Status)
	}
	if after, err := os.Stat(systemPath); err != nil || !os.SameFile(info, after) {
		t.Fatal("rewrote a complete system save", err)
	}
}
