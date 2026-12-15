package save

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func openAppearancePair(t *testing.T, game, system []byte) *Session {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "bfsgame00.sav")
	if err := os.WriteFile(path, game, 0600); err != nil {
		t.Fatal(err)
	}
	if system != nil {
		if err := os.WriteFile(filepath.Join(dir, systemName), system, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := OpenSession(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func systemFixture() []byte {
	raw := make([]byte, 1688)
	raw[0] = 5
	return raw
}

func stageAndSave(s *Session, sel AppearanceSelection) (string, error) {
	if err := s.StageAppearances(sel); err != nil {
		return "", err
	}
	if err := s.Save(s.Path); err != nil {
		return "", err
	}
	return s.LastBackup, nil
}

func TestAppearanceUnlocks(t *testing.T) {
	appearanceMask := AllAppearances().mask()
	// Reference mask computed independently from the individual style rows.
	if fmt.Sprintf("%x", sha256.Sum256(appearanceMask[:])) != "ffd37c9371791b76c5e0bb0c835c77d1b328fd4c34da6052c6db072b0df6989a" {
		t.Fatal("appearance catalog differs from the extracted rows")
	}
	for _, game := range [][]byte{fixture(t).Bytes(), format10(fixture(t).Bytes())} {
		system := systemFixture()
		for i := range appearanceMask {
			system[systemLooks+i] = 0xaa
		}
		game[0x1494db] = 4 // Shulk, Orion Type I, body
		s := openAppearancePair(t, game, system)
		if p, ok := s.Appearances(AllAppearances()); !ok || p != (AppearanceProgress{0, 1, 1477}) {
			t.Fatal("wrong unlock counts", p)
		}
		backup, err := stageAndSave(s, AllAppearances())
		if err != nil {
			t.Fatal(err)
		}
		if backup == "" || s.Changed() {
			t.Fatal("expected backup and a clean session")
		}
		for name, original := range map[string][]byte{"bfsgame00.sav": game, systemName: system} {
			if err := checkOriginal(filepath.Join(backup, name), original); err != nil {
				t.Fatal("backup mismatch", err)
			}
			base := gameLooks
			if name == systemName {
				base = systemLooks
			}
			want := bytes.Clone(original)
			for i, mask := range appearanceMask {
				if mask&0xaa != 0 {
					t.Fatal("writing upper flags")
				}
				want[base+i] |= mask
			}
			if err := checkOriginal(filepath.Join(filepath.Dir(s.Path), name), want); err != nil {
				t.Fatal("unexpected change", err)
			}
		}
		if p, _ := s.Appearances(AllAppearances()); p.System != 1477 || p.Current != 1477 {
			t.Fatal(p)
		}
		if again, err := stageAndSave(s, AllAppearances()); err != nil || again != "" {
			t.Fatal("not idempotent", again, err)
		}
		s.Document.SetResources(pointer(100), nil)
		if err := s.Save(s.Path); err != nil {
			t.Fatal(err)
		}
		again, err := OpenSession(s.Path)
		if err != nil {
			t.Fatal(err)
		}
		if p, _ := again.Appearances(AllAppearances()); p.Current != 1477 || p.System != 1477 {
			t.Fatal("lost unlocks", p)
		}
	}
}

func TestAppearanceGuards(t *testing.T) {
	game := fixture(t).Bytes()
	for _, system := range [][]byte{nil, systemFixture()[:1687], make([]byte, 1688)} {
		s := openAppearancePair(t, game, system)
		if _, ok := s.Appearances(AllAppearances()); ok {
			t.Fatal("invalid system save accepted")
		}
		if _, err := stageAndSave(s, AllAppearances()); err == nil {
			t.Fatal("unlock accepted")
		}
		if err := checkOriginal(s.Path, game); err != nil {
			t.Fatal(err)
		}
	}
	for _, changed := range []string{"game", "system", "unsupported"} {
		t.Run(changed, func(t *testing.T) {
			before, system := bytes.Clone(game), systemFixture()
			if changed == "unsupported" {
				before[0] = 8
			}
			s := openAppearancePair(t, before, system)
			path := filepath.Join(filepath.Dir(s.Path), systemName)
			switch changed {
			case "game":
				before[50] ^= 1
			case "system":
				system[50] ^= 1
			}
			if err := os.WriteFile(s.Path, before, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, system, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := stageAndSave(s, AllAppearances()); err == nil {
				t.Fatal("unsafe unlock allowed")
			}
			if err := checkOriginal(s.Path, before); err != nil {
				t.Fatal(err)
			}
			if err := checkOriginal(path, system); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAppearanceSelectionBoundaries(t *testing.T) {
	for _, game := range [][]byte{fixture(t).Bytes(), format10(fixture(t).Bytes())} {
		system := systemFixture()
		s := openAppearancePair(t, game, system)
		var body Appearance
		for _, item := range CharacterAppearances(1).Items() {
			if item.Slot == 2 && item.Name == "Orion Type I" {
				body = item
			}
		}
		if _, err := stageAndSave(s, body.Only()); err != nil {
			t.Fatal(err)
		}
		system[0x17f] |= 4
		game[0x1494db] |= 4
		if !bytes.Equal(s.Document.data, game) || !bytes.Equal(s.system, system) {
			t.Fatal("single unlock changed unrelated bits")
		}
		if err := checkOriginal(filepath.Join(filepath.Dir(s.Path), systemName), system); err != nil {
			t.Fatal(err)
		}
		if err := checkOriginal(s.Path, game); err != nil {
			t.Fatal(err)
		}
		for _, item := range AllAppearances().Items() {
			if s.AppearanceUnlocked(item) != (item == body) {
				t.Fatalf("wrong status for %v", item)
			}
		}
		if _, err := stageAndSave(s, CharacterAppearances(1)); err != nil {
			t.Fatal(err)
		}
		if p, _ := s.Appearances(AllAppearances()); p != (AppearanceProgress{228, 228, 1477}) {
			t.Fatal(p)
		}
		for _, item := range AllAppearances().Items() {
			if s.AppearanceUnlocked(item) != (item.CharacterID == 1) {
				t.Fatalf("wrong character for %v", item)
			}
		}
		for _, sel := range []AppearanceSelection{CharacterAppearances(0), CharacterAppearances(9), Appearance{CharacterID: 2}.Only()} {
			if _, err := stageAndSave(s, sel); err == nil {
				t.Fatal("unknown appearance must never expand to all")
			}
		}
	}
}

func TestAppearanceCharacterCatalog(t *testing.T) {
	for pc, want := range map[int]int{1: 228, 2: 215, 3: 32, 4: 213, 5: 215, 6: 176, 7: 233, 8: 143, 14: 11, 15: 11} {
		if got := len(CharacterAppearances(pc).Items()); got != want {
			t.Errorf("pc %d: got %d, want %d", pc, got, want)
		}
	}
}

func TestAppearanceSystemOnly(t *testing.T) {
	game := fixture(t).Bytes()
	game[gameLooks] = 1
	s := openAppearancePair(t, game, systemFixture())
	sel := CharacterAppearances(1).Items()[0].Only()
	if err := s.StageAppearances(sel); err != nil {
		t.Fatal(err)
	}
	if !s.Changed() || !bytes.Equal(s.Document.data, game) {
		t.Fatal("expected only the system to need an update")
	}
	s.UndoAppearances(sel)
	if s.Changed() {
		t.Fatal("undo should preserve the original game flag")
	}
	if _, err := stageAndSave(s, sel); err != nil {
		t.Fatal(err)
	}
	if !s.AppearanceUnlocked(sel.Items()[0]) || s.Changed() {
		t.Fatal("system flag was not saved")
	}
}

func TestAppearanceCopyAndRetry(t *testing.T) {
	game, system := fixture(t).Bytes(), systemFixture()
	system[systemLooks] = 4
	s := openAppearancePair(t, game, system)
	dir := filepath.Dir(s.Path)
	sys := filepath.Join(dir, systemName)
	copyPath := filepath.Join(dir, "copy.sav")
	s.Document.SetResources(pointer(123456), nil)
	if err := s.StageAppearances(CharacterAppearances(1)); err != nil {
		t.Fatal(err)
	}
	want := s.Document.Bytes()
	if s.PendingAppearances() != 227 || want[gameLooks]&5 != 1 {
		t.Fatal("already unlocked styles should be left alone")
	}
	if err := s.Save(copyPath); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{s.Path: game, sys: system, copyPath: want} {
		if err := checkOriginal(path, data); err != nil {
			t.Fatal(err)
		}
	}
	if s.LastBackup != "" || !s.Changed() {
		t.Fatal("saving a copy must leave edits pending")
	}
	modified := bytes.Clone(system)
	modified[50] ^= 1
	if err := os.WriteFile(sys, modified, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(s.Path); err == nil || s.PendingAppearances() != 227 {
		t.Fatal("failed save should keep selections")
	}
	if err := checkOriginal(s.Path, game); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sys, system, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(s.Path); err != nil {
		t.Fatal(err)
	}
	if err := checkOriginal(s.Path, want); err != nil {
		t.Fatal(err)
	}
	if s.Changed() || s.LastBackup == "" {
		t.Fatal("expected all edits saved and backed up")
	}
}
