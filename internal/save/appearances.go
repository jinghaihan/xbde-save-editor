package save

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
)

const (
	systemName  = "bfssystem.sav"
	systemLooks = 0x164
	gameLooks   = 0x1494c0
)

// Only named styles with a model and a valid slot are selectable. Appearance
// IDs are local to a character and slot, even when display names coincide.
type Appearance struct {
	CharacterID, Slot int
	Name              string
	index             int
}

type AppearanceSelection struct {
	items []Appearance
}

func (a Appearance) Only() AppearanceSelection {
	if !slices.Contains(allStyles.items, a) {
		return AppearanceSelection{}
	}
	return AppearanceSelection{[]Appearance{a}}
}

var allStyles = func() AppearanceSelection {
	var styles []Appearance
	offsets := [...]int{0, 30, 90, 150, 210, 270}
	blocks := map[int]int{1: 0, 2: 1, 3: 2, 4: 3, 5: 4, 6: 5, 7: 6, 8: 7, 14: 10, 15: 9}
	seen := map[int]bool{}
	for _, fields := range rows("appearances") {
		pc, row := number(fields[0]), number(fields[1])
		block, ok := blocks[pc]
		for _, part := range fields[2] {
			slot := int(part - '0')
			if !ok || slot < 0 || slot >= len(offsets) || row < 1 || row > 60 || slot == 0 && row > 30 {
				panic("invalid appearance catalog row")
			}
			index := block*330 + offsets[slot] + row - 1
			if seen[index] {
				panic("duplicate appearance")
			}
			seen[index] = true
			styles = append(styles, Appearance{pc, slot, fields[3], index})
		}
	}
	return AppearanceSelection{styles}
}()

func AllAppearances() AppearanceSelection { return allStyles }

func CharacterAppearances(id int) AppearanceSelection {
	return allStyles.Filter(func(a Appearance) bool { return a.CharacterID == id })
}

func (sel AppearanceSelection) Len() int { return len(sel.items) }

func (sel AppearanceSelection) Filter(keep func(Appearance) bool) AppearanceSelection {
	var result AppearanceSelection
	for _, item := range sel.items {
		if keep(item) {
			result.items = append(result.items, item)
		}
	}
	return result
}

func (sel AppearanceSelection) Items() []Appearance { return slices.Clone(sel.items) }

func (sel AppearanceSelection) mask() [908]byte {
	var mask [908]byte
	for _, item := range sel.items {
		// Only the low bit of each two-bit record is the unlock flag.
		mask[item.index/4] |= 1 << (2 * (item.index % 4))
	}
	return mask
}

func (s *Session) AppearanceUnlocked(item Appearance) bool {
	return s.system != nil && s.system[systemLooks+item.index/4]&(1<<(2*(item.index%4))) != 0
}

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

func (s *Session) Appearances(sel AppearanceSelection) (AppearanceProgress, bool) {
	var p AppearanceProgress
	if len(sel.items) == 0 || s.system == nil || !s.Document.CampaignSupported() {
		return p, false
	}
	for i, mask := range sel.mask() {
		p.Total += bits.OnesCount8(mask)
		p.System += bits.OnesCount8(s.system[systemLooks+i] & mask)
		p.Current += bits.OnesCount8(s.original[gameLooks+i] & mask)
	}
	return p, true
}

// Keep a separate mask for unlocks pending in the shared system save.
// The game-side preview participates in ordinary edits and Save As copies.
func (s *Session) StageAppearances(sel AppearanceSelection) error {
	if _, ok := s.Appearances(sel); !ok {
		return fmt.Errorf("a compatible game and system save are required")
	}
	for i, mask := range sel.mask() {
		change := mask &^ s.system[systemLooks+i]
		s.pendingLooks[i] |= change
		s.Document.data[gameLooks+i] |= change
	}
	return nil
}

func (s *Session) AppearancePending(item Appearance) bool {
	return s.pendingLooks[item.index/4]&(1<<(2*(item.index%4))) != 0
}

func (s *Session) PendingAppearances() int {
	n := 0
	for _, mask := range s.pendingLooks {
		n += bits.OnesCount8(mask)
	}
	return n
}

func (s *Session) UndoAppearances(sel AppearanceSelection) {
	for i, mask := range sel.mask() {
		undo := mask & s.pendingLooks[i]
		s.pendingLooks[i] &^= undo
		s.Document.data[gameLooks+i] &^= undo &^ s.original[gameLooks+i]
	}
}

func (s *Session) saveWithAppearances() error {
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
		return err
	}
	backup, err := os.MkdirTemp(dir, "xbde-backup-*")
	if err != nil {
		return err
	}
	for name, data := range map[string][]byte{systemName: s.system, filepath.Base(s.Path): s.original} {
		if err := replaceFile(filepath.Join(backup, name), data, nil); err != nil {
			return err
		}
	}

	game, system := s.Document.Bytes(), bytes.Clone(s.system)
	for i, mask := range s.pendingLooks {
		system[systemLooks+i] |= mask
	}
	gameChanged := !bytes.Equal(game, s.original)
	if gameChanged {
		if err := replaceFile(s.Path, game, check); err != nil {
			return err
		}
	}
	if !bytes.Equal(system, s.system) {
		err := replaceFile(systemPath, system, func() error {
			if !bytes.Equal(readSystemSave(dir), s.system) {
				return fmt.Errorf("%s changed on disk; reopen the save", systemName)
			}
			return checkOriginal(s.Path, game)
		})
		if err != nil {
			if gameChanged {
				rollback := replaceFile(s.Path, s.original, func() error { return checkOriginal(s.Path, game) })
				if rollback != nil {
					return fmt.Errorf("%w (could not restore the game save: %v; backup: %s)", err, rollback, backup)
				}
			}
			return err
		}
	}
	s.original, s.system = game, system
	clear(s.pendingLooks[:])
	s.LastBackup = backup
	return nil
}
