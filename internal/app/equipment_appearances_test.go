package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/jinghaihan/xbde-save-editor/internal/save"
	"os"
	"path/filepath"
	"testing"
)

func TestAppearanceScope(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bfsgame00.sav")
	system := make([]byte, 1688)
	system[0] = 5
	if err := os.WriteFile(path, fixture(t).Save.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bfssystem.sav"), system, 0600); err != nil {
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
	}
	count := func(id, n int) {
		t.Helper()
		p, ok := a.Session.Appearances(save.CharacterAppearances(id))
		if !ok || p.System != n || p.Current != n {
			t.Fatal(id, p, a.Status)
		}
	}
	click("Unlock Shulk · Weapon · Monado I")
	if a.appearancePrompt == nil || !tt.Focused(a.T("Cancel")) {
		t.Fatal("expected Cancel by default")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	count(1, 0)
	click("Unlock Shulk · Weapon · Monado I")
	click(a.T("BackupAndSave"))
	count(1, 1)
	count(2, 0)
	a.appearanceFilters = appearanceFilters{query: "orion type i", slot: 3, lockedOnly: true}
	tt.Frame()
	one := "Unlock Shulk · Torso · Orion Type I"
	if _, ok := tt.AccessByRole(ui.RoleButton, "Unlock Shulk · Head · Orion Type I"); ok {
		t.Fatal("wrong slot")
	}
	click(one)
	click(a.T("BackupAndSave"))
	count(1, 2)
	if _, ok := tt.AccessByRole(ui.RoleButton, one); ok {
		t.Fatal("unlocked row still selectable")
	}
	click("Unlock all for Shulk")
	click(a.T("BackupAndSave"))
	count(1, 228)
	count(2, 0)
	click(a.T("UnlockAllAppearances"))
	click(a.T("BackupAndSave"))
	count(2, 215)
}
