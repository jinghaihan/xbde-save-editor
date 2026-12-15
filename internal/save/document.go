package save

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const FileSize = 0x153860
const FileSizeV10 = 0x153f30

// Format 10 moves only the party, character and art records we edit.
// Keep these base offsets relative to the original format 7 layout.
const PartyOffset = 0x152318
const CharacterOffset = 0x152368
const CharacterSize = 0x138
const ArtsOffset = 0x1536e8
const MaximumCurrency = 999999999
const Capacity = 500

type Document struct {
	data         []byte
	campaignHint string
}

func (d *Document) clone() *Document {
	copy := *d
	copy.data = d.Bytes()
	return &copy
}

type editError string

func (e editError) Error() string { return string(e) }
func require(ok bool, message string) {
	if !ok {
		panic(editError(message))
	}
}
func Parse(b []byte) (d *Document, err error) {
	defer catch(&err)
	require(len(b) == FileSize || len(b) == FileSizeV10, fmt.Sprintf("Expected a %d- or %d-byte game save. System saves and thumbnails are not supported.", FileSize, FileSizeV10))
	version := binary.LittleEndian.Uint32(b)
	expectedSize := FileSize
	if version == 10 {
		expectedSize = FileSizeV10
	}
	require(len(b) == expectedSize, "Save format and file size do not match.")
	d = &Document{data: bytes.Clone(b)}
	count := d.u8(d.partyOffset() + 24)
	require(count >= 1 && count <= 12, "Unrecognized party layout. This save cannot be edited safely.")
	seen := map[int]bool{}
	for _, id := range d.Party() {
		require(id >= 1 && id <= 27 && !seen[id], "Unrecognized character IDs in the saved party.")
		seen[id] = true
		if id <= 15 {
			l := d.u32(d.characterOffset(id))
			require(l >= 1 && l <= 99, fmt.Sprintf("Character %d has an unsupported level or record layout.", id))
		}
	}
	return d, nil
}
func Open(path string) (*Document, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	d, err := Parse(b)
	if err != nil {
		return nil, err
	}
	if d.NeedsCampaign() {
		d.campaignHint = campaignFromFilename(path)
	}
	return d, nil
}
func catch(err *error) {
	if p := recover(); p != nil {
		if e, ok := p.(editError); ok {
			*err = e
		} else {
			panic(p)
		}
	}
}

// Edit stages changes so a rejected batch cannot partially change the document.
func (d *Document) Edit(fn func(*Document)) (err error) {
	defer catch(&err)
	staged := d.clone()
	fn(staged)
	require(d.supportedFormat() || bytes.Equal(staged.data, d.data), "Editing requires save format 7 or 10.")
	d.data = staged.data
	return nil
}
func (d *Document) Bytes() []byte { return bytes.Clone(d.data) }
func (d *Document) SHA256() string {
	s := sha256.Sum256(d.data)
	return strings.ToUpper(hex.EncodeToString(s[:]))
}
func (d *Document) Version() int          { return int(d.u32(0)) }
func (d *Document) Size() int             { return len(d.data) }
func (d *Document) supportedFormat() bool { return d.Version() == 7 || d.Version() == 10 }
func (d *Document) recordShift() int {
	if d.Version() == 10 {
		return 0x3c0
	}
	return 0
}
func (d *Document) partyOffset() int { return PartyOffset + d.recordShift() }
func (d *Document) characterOffset(id int) int {
	return CharacterOffset + d.recordShift() + (id-1)*CharacterSize
}
func (d *Document) artOffset(id int) int {
	return ArtsOffset + d.recordShift() + (id-1)*2
}
func (d *Document) Party() []int {
	base := d.partyOffset()
	ids := []int{}
	for i := 0; i < d.u8(base+24); i++ {
		ids = append(ids, d.u16(base+i*2))
	}
	return ids
}

var slotName = regexp.MustCompile(`(?i)^bfs(game|meria)[0-9]{2}a?\.sav$`)

func campaignFromFilename(path string) string {
	match := slotName.FindStringSubmatch(filepath.Base(path))
	if match == nil {
		return ""
	}
	if strings.EqualFold(match[1], "meria") {
		return "FutureConnected"
	}
	return "MainStory"
}

func (d *Document) Campaign() string {
	sharedOnly := true
	for _, id := range d.Party() {
		if id >= 14 {
			return "FutureConnected"
		}
		if id != 1 && id != 7 {
			sharedOnly = false
		}
	}
	if !sharedOnly {
		return "MainStory"
	}
	if d.supportedFormat() {
		// Shulk and Melia appear in both campaigns. Cross-check the two fixed
		// talent art records against Enchant, which is absent in Future Connected.
		first, second := d.u16(d.artOffset(1)), d.u16(d.artOffset(2))
		enchant := d.u8(d.artOffset(4))
		switch {
		case first == 0x0001 && second == 0x0001 && enchant >= 1 && enchant <= 10:
			return "MainStory"
		case first == 0x0101 && second == 0x0101 && enchant == 0:
			return "FutureConnected"
		}
	}
	if d.campaignHint != "" {
		return d.campaignHint
	}
	return "Unknown"
}

func (d *Document) NeedsCampaign() bool {
	return d.supportedFormat() && d.Campaign() == "Unknown"
}

// ConfirmCampaign supplies a session-only choice. Never override detected data.
func (d *Document) ConfirmCampaign(campaign string) error {
	if !d.NeedsCampaign() {
		return fmt.Errorf("only unconfirmed campaigns in supported saves can be selected")
	}
	if campaign != "MainStory" && campaign != "FutureConnected" {
		return fmt.Errorf("invalid campaign")
	}
	d.campaignHint = campaign
	return nil
}

func (d *Document) CampaignSupported() bool { return d.supportedFormat() && d.Campaign() != "Unknown" }
func (d *Document) MainSupported() bool     { return d.supportedFormat() && d.Campaign() == "MainStory" }
func (d *Document) Money() int              { return d.u32(0x151b40) }
func (d *Document) Noponstones() int        { return d.u32(0x10) }
func (d *Document) SetResources(money, noponstones *int) {
	for _, x := range []struct {
		p int
		v *int
	}{{0x151b40, money}, {0x10, noponstones}} {
		if x.v != nil {
			require(*x.v >= 0 && *x.v <= MaximumCurrency, "Currency must be between 0 and 999,999,999.")
			d.w32(x.p, *x.v)
		}
	}
}
func (d *Document) Characters() []Character {
	out := []Character{}
	for _, id := range d.Party() {
		if id <= 15 {
			out = append(out, Character{d, id})
		}
	}
	return out
}
func (d *Document) Character(id int) Character {
	for _, c := range d.Characters() {
		if c.ID == id {
			return c
		}
	}
	panic(editError("Only characters already present in this party can be edited."))
}
func (d *Document) u8(p int) int        { return int(d.data[p]) }
func (d *Document) u16(p int) int       { return int(binary.LittleEndian.Uint16(d.data[p:])) }
func (d *Document) u32(p int) int       { return int(binary.LittleEndian.Uint32(d.data[p:])) }
func (d *Document) w8(p, v int)         { d.data[p] = byte(v) }
func (d *Document) w16(p, v int)        { binary.LittleEndian.PutUint16(d.data[p:], uint16(v)) }
func (d *Document) w32(p, v int)        { binary.LittleEndian.PutUint32(d.data[p:], uint32(v)) }
func (d *Document) bit(p, bit int) bool { return d.data[p+bit/8]&(1<<uint(bit%8)) != 0 }
func (d *Document) setBit(p, bit int)   { d.data[p+bit/8] |= 1 << uint(bit%8) }

type Session struct {
	Path         string
	Document     *Document
	original     []byte
	system       []byte
	pendingLooks [908]byte
	LastBackup   string
}

func OpenSession(path string) (*Session, error) {
	p, e := filepath.Abs(path)
	if e != nil {
		return nil, e
	}
	d, e := Open(p)
	if e != nil {
		return nil, e
	}
	return &Session{Path: p, Document: d, original: d.Bytes(), system: readSystemSave(filepath.Dir(p))}, nil
}
func (s *Session) Changed() bool {
	return s.PendingAppearances() > 0 || !bytes.Equal(s.original, s.Document.data)
}

func (s *Session) isSource(path string) (bool, error) {
	if path == s.Path {
		return true, nil
	}
	target, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	source, err := os.Stat(s.Path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return os.SameFile(source, target), nil
}

func (s *Session) Save(path string) error {
	p, e := filepath.Abs(path)
	if e != nil {
		return e
	}
	if _, e = Parse(s.Document.data); e != nil {
		return e
	}
	s.LastBackup = ""
	if strings.EqualFold(filepath.Base(p), systemName) {
		return fmt.Errorf("cannot overwrite a system save with a game save")
	}
	if s.PendingAppearances() > 0 {
		same, err := s.isSource(p)
		if err != nil {
			return err
		}
		if same {
			if p != s.Path {
				return fmt.Errorf("save appearance edits to the original path")
			}
			return s.saveWithAppearances()
		}
	}
	e = replaceFile(p, s.Document.data, func() error {
		same, err := s.isSource(p)
		if err != nil || !same {
			return err
		}
		return checkOriginal(s.Path, s.original)
	})
	if e == nil {
		// Replacing a hard link can leave the original directory entry untouched.
		if replaced, _ := s.isSource(p); replaced {
			s.original = s.Document.Bytes()
		}
	}
	return e
}

func checkOriginal(path string, original []byte) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(b, original) {
		return fmt.Errorf("the source save changed on disk; reopen it before saving")
	}
	return nil
}

func replaceFile(p string, data []byte, check func() error) error {
	f, e := os.CreateTemp(filepath.Dir(p), ".xbde-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	return os.Rename(f.Name(), p)
}
