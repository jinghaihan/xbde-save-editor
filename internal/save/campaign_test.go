package save

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCampaignDetection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		member  int
		talent  int
		enchant int
		want    string
	}{
		{"bfsmeria00.sav", 2, 0x101, 0, "MainStory"},
		{"bfsgame00.sav", 14, 1, 1, "FutureConnected"},
		{"bfsmeria01.sav", 0, 1, 1, "MainStory"},
		{"bfsgame01.sav", 7, 0x101, 0, "FutureConnected"},
		{"copy.sav", 7, 0x101, 0, "FutureConnected"},
		{"early.sav", 0, 1, 1, "MainStory"},
		{"bfsgame02.sav", 0, 0, 0, "MainStory"},
		{"BFSMERIA00A.SAV", 7, 0, 0, "FutureConnected"},
		{"edited-bfsgame01.sav", 0, 0, 0, "Unknown"},
		{"bfsgame00.sav.bak", 0, 1, 0, "Unknown"},
		{"custom.sav", 7, 0x101, 1, "Unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := fixture(t)
			if tc.member == 0 {
				d.w8(PartyOffset+24, 1)
			} else {
				d.w16(PartyOffset+2, tc.member)
				d.w32(d.characterOffset(tc.member), 60)
			}
			d.w16(ArtsOffset, tc.talent)
			d.w16(ArtsOffset+2, tc.talent)
			d.w8(ArtsOffset+6, tc.enchant)
			path := filepath.Join(t.TempDir(), tc.name)
			for _, data := range [][]byte{d.Bytes(), format10(d.Bytes())} {
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				opened, err := Open(path)
				if err != nil {
					t.Fatal(err)
				}
				if got := opened.Campaign(); got != tc.want {
					t.Fatalf("format %d: got %s, want %s", opened.Version(), got, tc.want)
				}
				err = opened.Edit(func(s *Document) { s.Character(1).SetResources(nil, pointer(42), nil) })
				if (err == nil) != (tc.want == "MainStory") {
					t.Fatalf("unexpected coin edit result: %v", err)
				}
			}
		})
	}
}
