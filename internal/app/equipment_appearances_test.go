package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/jinghaihan/xbde-save-editor/internal/save"
)

func TestAppearanceChecks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bfsgame00.sav")
	systemPath := filepath.Join(dir, "bfssystem.sav")
	system := make([]byte, 1688)
	system[0] = 5
	system[0x164] = 1
	game := fixture(t).Save.Bytes()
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
	*a.tab("characterTabs") = 4
	tt := ui.NewTester(a.View, 1120, 780)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleAlertDialog, ""); ok {
			t.Fatal("unexpected prompt")
		}
	}
	pending := func(n int) {
		t.Helper()
		if got := a.Session.PendingAppearances(); got != n {
			t.Fatalf("pending = %d, want %d", got, n)
		}
	}
	first, ok := tt.AccessByRole(ui.RoleCheckBox, "Weapon · Monado I")
	if !ok || !first.Disabled {
		t.Fatal("existing unlock must be read-only")
	}
	click("Weapon · Monado II")
	pending(1)
	click("Weapon · Monado II")
	pending(0)
	if a.Session.Changed() {
		t.Fatal("undo left changes")
	}
	click("Weapon · Monado II")
	a.appearanceFilters = appearanceFilters{query: "orion type i", slot: 3}
	tt.Frame()
	click("Select all")
	pending(3)
	click("Torso · Orion Type I")
	pending(2)
	click("Select all")
	pending(3)
	click("Select all")
	pending(1)
	click("Torso · Orion Type I")
	pending(2)
	a.table("characters").RequestedID = "2"
	tt.Frame()
	click("Select all")
	pending(4)
	a.table("characters").RequestedID = "1"
	tt.Frame()
	click("Torso · Orion Type I")
	pending(3)
	for file, want := range map[string][]byte{path: game, systemPath: system} {
		if b, err := os.ReadFile(file); err != nil || !bytes.Equal(b, want) {
			t.Fatal("changed before save", file)
		}
	}
	a.save(false)
	pending(0)
	if a.Session.Changed() {
		t.Fatal(a.Status)
	}
	backups, _ := filepath.Glob(filepath.Join(dir, "xbde-backup-*"))
	if len(backups) != 1 {
		t.Fatal("expected one backup for all changes")
	}
	s, err := save.OpenSession(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, pc := range []int{1, 2} {
		p, ok := s.Appearances(save.CharacterAppearances(pc))
		if !ok || p.System != 2 || p.Current != pc {
			t.Fatal(pc, p)
		}
	}
}
