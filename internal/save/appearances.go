package save

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
)

const (
	systemName  = "bfssystem.sav"
	systemLooks = 0x164
	gameLooks   = 0x1494c0
)

// MNU_StyleWeaponPcXX and MNU_StyleArmorPcXX. Bit (row ID - 1) selects
// named styles with a model and an applicable slot. Never fill unused rows.
var appearanceMask = func() [908]byte {
	// Indexed by save block, not party order. Block 8 is unused.
	rows := [11][6]uint64{
		// Weapon, head, body, arms, waist, feet
		0:  {0xfff, 0x39ffffffffff, 0x3ffff3ffffff, 0x3ffff3ffffff, 0x39fff3ffffff, 0x39fff3ffffff},
		1:  {0x3ffff, 0x1ffffffffff, 0x1fff3ffffff, 0x1fff3ffffff, 0x1fff3ffffff, 0x1fff3ffffff},
		2:  {0x1, 0xdf, 0x3f, 0x3f, 0x3f, 0x3f},
		3:  {0xffff, 0x1ffffffffff, 0x1fff3ffffff, 0x1fff3ffffff, 0x1fff3ffffff, 0x1fff3ffffff},
		4:  {0x7fff, 0x1ffffffffff, 0x3fff3ffffff, 0x1fff3ffffff, 0x3fff3ffffff, 0x3fff3ffffff},
		5:  {0x3ffff, 0x1ffffffffff, 0x1fff3ffffff, 0x1fff3ffffff, 0x1fff3ffffff, 0},
		6:  {0x1ffff, 0xffffffffffff, 0x39fff3ffffff, 0x39fff3ffffff, 0x39fff3ffffff, 0x39fff3ffffff},
		7:  {0x1fff, 0x3d7c83ffff, 0x3d78000fff, 0x3d781fffff, 0x3d7803ffff, 0x2bb6db6db},
		9:  {0x7, 0, 0xf, 0, 0xf, 0}, // PC15
		10: {0x7, 0, 0xf, 0, 0xf, 0}, // PC14
	}
	offsets := [...]int{0, 30, 90, 150, 210, 270}
	var mask [908]byte
	for block, slots := range rows {
		for slot, styles := range slots {
			for ; styles != 0; styles &= styles - 1 {
				index := block*330 + offsets[slot] + bits.TrailingZeros64(styles)
				// Only the low bit of each two-bit record is the unlock flag.
				mask[index/4] |= 1 << (2 * (index % 4))
			}
		}
	}
	return mask
}()

func readSystemSave(dir string) []byte {
	path := filepath.Join(dir, systemName)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 1688 {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) != 1688 || binary.LittleEndian.Uint32(b) != 5 {
		return nil
	}
	return b
}

type AppearanceProgress struct {
	System, Current, Total int
}

func (s *Session) Appearances() (AppearanceProgress, bool) {
	var p AppearanceProgress
	if s.system == nil || !s.Document.CampaignSupported() {
		return p, false
	}
	for i, mask := range appearanceMask {
		p.Total += bits.OnesCount8(mask)
		p.System += bits.OnesCount8(s.system[systemLooks+i] & mask)
		p.Current += bits.OnesCount8(s.original[gameLooks+i] & mask)
	}
	return p, true
}

// UnlockAppearances is a separate, confirmed operation. Ordinary Save and
// Save As never write the shared unlocks or silently commit other edits.
func (s *Session) UnlockAppearances() (string, error) {
	p, ok := s.Appearances()
	if !ok || s.Changed() {
		return "", fmt.Errorf("open a supported save alongside %s and save pending edits first", systemName)
	}
	if p.System == p.Total && p.Current == p.Total {
		return "", nil
	}
	dir := filepath.Dir(s.Path)
	systemPath := filepath.Join(dir, systemName)
	check := func() error {
		info, err := os.Lstat(s.Path)
		if err != nil || !info.Mode().IsRegular() || !bytes.Equal(readSystemSave(dir), s.system) {
			return fmt.Errorf("save files changed or unavailable; reopen the save")
		}
		return checkOriginal(s.Path, s.original)
	}
	if err := check(); err != nil {
		return "", err
	}
	backup, err := os.MkdirTemp(dir, "xbde-backup-*")
	if err != nil {
		return "", err
	}
	for name, data := range map[string][]byte{systemName: s.system, filepath.Base(s.Path): s.original} {
		if err := replaceFile(filepath.Join(backup, name), data, nil); err != nil {
			return "", err
		}
	}

	game, system := bytes.Clone(s.original), bytes.Clone(s.system)
	for i, mask := range appearanceMask {
		game[gameLooks+i] |= mask
		system[systemLooks+i] |= mask
	}
	if p.Current != p.Total {
		if err := replaceFile(s.Path, game, check); err != nil {
			return backup, err
		}
	}
	if p.System != p.Total {
		err := replaceFile(systemPath, system, func() error {
			if !bytes.Equal(readSystemSave(dir), s.system) {
				return fmt.Errorf("%s changed on disk; reopen the save", systemName)
			}
			return checkOriginal(s.Path, game)
		})
		if err != nil {
			if p.Current != p.Total {
				rollback := replaceFile(s.Path, s.original, func() error { return checkOriginal(s.Path, game) })
				if rollback != nil {
					return backup, fmt.Errorf("%w (could not restore the game save: %v; backup: %s)", err, rollback, backup)
				}
			}
			return backup, err
		}
	}
	s.original, s.system = game, system
	copy(s.Document.data, game)
	return backup, nil
}
