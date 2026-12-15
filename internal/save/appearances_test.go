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

func TestAppearanceUnlocks(t *testing.T) {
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
		if p, ok := s.Appearances(); !ok || p != (AppearanceProgress{0, 1, 1477}) {
			t.Fatal("wrong unlock counts", p)
		}
		backup, err := s.UnlockAppearances()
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
		if p, _ := s.Appearances(); p.System != 1477 || p.Current != 1477 {
			t.Fatal(p)
		}
		if again, err := s.UnlockAppearances(); err != nil || again != "" {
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
		if p, _ := again.Appearances(); p.Current != 1477 || p.System != 1477 {
			t.Fatal("lost unlocks", p)
		}
	}
}

func TestAppearanceGuards(t *testing.T) {
	game := fixture(t).Bytes()
	for _, system := range [][]byte{nil, systemFixture()[:1687], make([]byte, 1688)} {
		s := openAppearancePair(t, game, system)
		if _, ok := s.Appearances(); ok {
			t.Fatal("invalid system save accepted")
		}
		if _, err := s.UnlockAppearances(); err == nil {
			t.Fatal("unlock accepted")
		}
		if err := checkOriginal(s.Path, game); err != nil {
			t.Fatal(err)
		}
	}
	for _, changed := range []string{"game", "system", "pending", "unsupported"} {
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
			case "pending":
				s.Document.SetResources(pointer(42), nil)
			}
			if err := os.WriteFile(s.Path, before, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, system, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := s.UnlockAppearances(); err == nil {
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
