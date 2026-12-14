package save

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func newSession(t *testing.T) *Session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bfsgame00.sav")
	if err := os.WriteFile(path, fixture(t).Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenSession(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Document.SetResources(pointer(123), nil)
	return s
}

func TestSaveProtectsSource(t *testing.T) {
	for _, name := range []string{"exact", "case variant", "hard link"} {
		t.Run(name, func(t *testing.T) {
			s := newSession(t)
			target := s.Path
			switch name {
			case "case variant":
				target = filepath.Join(filepath.Dir(s.Path), "BFSGAME00.SAV")
				if _, err := os.Stat(target); os.IsNotExist(err) {
					t.Skip("case-sensitive filesystem")
				}
			case "hard link":
				target = filepath.Join(filepath.Dir(s.Path), "linked.sav")
				if err := os.Link(s.Path, target); err != nil {
					t.Skipf("hard links unavailable: %v", err)
				}
			}
			external := fixture(t)
			external.SetResources(pointer(456), nil)
			if err := os.WriteFile(s.Path, external.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			if err := s.Save(target); err == nil {
				t.Fatal("accepted a save changed on disk")
			}
			got, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(got, external.Bytes()) || !s.Changed() {
				t.Fatal("failed save must preserve both the disk file and pending edits", err)
			}
		})
	}
}

func TestSaveTracksOnlySourceReplacements(t *testing.T) {
	s := newSession(t)
	target := filepath.Join(filepath.Dir(s.Path), "BFSGAME00.SAV")
	_, err := os.Stat(target)
	alias := err == nil
	if err := s.Save(target); err != nil {
		t.Fatal(err)
	}
	if s.Changed() == alias {
		t.Fatal("the session must only become clean when the source was replaced")
	}
	s.Document.SetResources(pointer(789), nil)
	if err := s.Save(s.Path); err != nil || s.Changed() {
		t.Fatal("subsequent save should use the latest source contents", err)
	}
}
