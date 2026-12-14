package save

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// Construct the second layout independently of the parser. Sentinel bytes
// expose writes to the old party location or to the new, unknown tail.
func format10(v7 []byte) []byte {
	raw := bytes.Repeat([]byte{0xa5}, 0x153f30)
	copy(raw[:0x152318], v7[:0x152318])
	copy(raw[0x1526d8:], v7[0x152318:])
	binary.LittleEndian.PutUint32(raw, 10)
	return raw
}

func TestFormat10EditsMatchFormat7(t *testing.T) {
	old := fixture(t)
	old.w8(PartyOffset+24, 3)
	old.w16(PartyOffset+4, 7)
	old.w32(CharacterOffset+6*CharacterSize, 23)
	old.w8(ArtsOffset+(103-1)*2, 1)
	raw := format10(old.Bytes())
	current, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if current.Version() != 10 || current.Size() != len(raw) || !bytes.Equal(current.Bytes(), raw) {
		t.Fatal("format 10 did not round-trip")
	}
	for _, d := range []*Document{old, current} {
		if err := d.Edit(func(s *Document) {
			s.SetResources(pointer(54321), pointer(42))
			s.Character(2).SetResources(pointer(1234), nil, pointer(321))
			s.Character(1).MaxSkills(true)
			s.Affinity(1, 2).SetPoints(5000)
			s.Character(7).Art(103).SetLevel(10)
		}); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(current.Bytes(), format10(old.Bytes())) {
		t.Fatal("format 10 changed unexpected bytes")
	}
	reopened, err := Parse(current.Bytes())
	if err != nil || reopened.Character(2).AP() != 1234 || reopened.Money() != 54321 || reopened.u8(0x153aa8+96*2) != 10 {
		t.Fatal("edited format 10 failed to reopen", err)
	}
}

func TestRejectMismatchedLayouts(t *testing.T) {
	old := fixture(t).Bytes()
	current := format10(old)
	for name, mutate := range map[string]func([]byte){
		"old version":      func(b []byte) { b[0] = 7 },
		"unknown version":  func(b []byte) { b[0] = 8 },
		"empty party":      func(b []byte) { b[0x1526d8+24] = 0 },
		"duplicate member": func(b []byte) { b[0x1526d8+2] = 1 },
		"invalid level":    func(b []byte) { b[0x152728] = 100 },
	} {
		raw := bytes.Clone(current)
		mutate(raw)
		if _, err := Parse(raw); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	old[0] = 10
	for _, raw := range [][]byte{old, current[:len(current)-1], nil} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("accepted invalid size %d", len(raw))
		}
	}
	old[0] = 8
	d, err := Parse(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(func(s *Document) { s.SetResources(pointer(5), nil) }); err == nil || !bytes.Equal(old, d.Bytes()) {
		t.Fatal("unverified legacy save must remain read-only")
	}
}
