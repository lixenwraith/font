package font

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var errBroken = errors.New("font: a broken file")

// reader is a face as sfnt is shown it: the tables it draws by alone, in the order and on the
// boundaries it asks for, whatever the file's
type reader struct {
	tables []table
	marks  []byte // GPOS, which sfnt reads the kerning of, and may panic of
	colors bool   // some glyphs are pictures
}

type table struct {
	bytes []byte
	at    int // where sfnt finds it
}

func newReader(file []byte, index int) (*reader, error) {
	at, faces := 0, 1
	switch u32(file, 0) {
	case 0x00010000, 0x4f54544f, 0x74727565: // TrueType, "OTTO" and "true"
	case 0x74746366: // "ttcf"
		at, faces = u32(file, 12+4*index), u32(file, 8)
	default:
		return nil, errors.New("font: no TrueType or OpenType file")
	}
	if index < 0 || index >= faces {
		return nil, fmt.Errorf("font: no face %d in a file of %d, counted from 0", index, faces)
	}
	found := map[string][]byte{}
	for i := range min(u16(file, at+4), 256) { // the most sfnt takes
		entry := after(file, at+12+16*i)
		t, n := after(file, u32(entry, 8)), u32(entry, 12)
		if len(entry) < 16 || n < 0 || n > len(t) {
			return nil, errBroken
		}
		found[string(entry[:4])] = t[:n]
	}
	// One table is both of those sfnt will not go without: version 3 of each, all else 0
	spare := make([]byte, 96)
	spare[1] = 3
	found["OS/2"], found["post"] = spare, spare

	r := &reader{marks: found["GPOS"], colors: found["CBDT"] != nil || found["COLR"] != nil || found["SVG "] != nil || found["sbix"] != nil}
	version := uint32(0x00010000)
	names := []string{"OS/2", "cmap", "glyf", "head", "hhea", "hmtx", "loca", "maxp", "post"}
	switch {
	case len(found["CFF "]) > 0:
		version = 0x4f54544f
		names = []string{"CFF ", "OS/2", "cmap", "head", "hhea", "hmtx", "maxp", "post"}
	case len(found["glyf"]) > 0:
	case found["CFF2"] != nil:
		return nil, errors.New("font: its outlines are in a CFF2 table, which is not read")
	default:
		return nil, r.nothing()
	}
	head := binary.BigEndian.AppendUint32(nil, version)
	head = binary.BigEndian.AppendUint16(head, uint16(len(names)))
	head = append(head, 0, 0, 0, 0, 0, 0)
	next := len(head) + 16*len(names)
	for _, name := range names {
		t := table{found[name], next}
		head = append(append(head, name...), 0, 0, 0, 0)
		head = binary.BigEndian.AppendUint32(head, uint32(t.at))
		head = binary.BigEndian.AppendUint32(head, uint32(len(t.bytes)))
		r.tables = append(r.tables, t)
		next += (len(t.bytes) + 3) &^ 3
	}
	r.tables = append(r.tables, table{bytes: head})
	return r, nil
}

// nothing says why the face draws no rune
func (r *reader) nothing() error {
	if r.colors {
		return errors.New("font: its glyphs are pictures in colors")
	}
	return errors.New("font: it has no outlines")
}

// ReadAt is sfnt's every look at the file
func (r *reader) ReadAt(p []byte, off int64) (int, error) {
	for i := range r.tables {
		t := &r.tables[i]
		at := int(off) - t.at
		if at < 0 || at > len(t.bytes)-len(p) {
			continue
		}
		return copy(p, t.bytes[at:]), nil
	}
	return 0, errBroken
}

func u16(b []byte, i int) int {
	if i < 0 || i > len(b)-2 {
		return 0
	}
	return int(binary.BigEndian.Uint16(b[i:]))
}

func u32(b []byte, i int) int {
	if i < 0 || i > len(b)-4 {
		return 0
	}
	return int(binary.BigEndian.Uint32(b[i:]))
}

// after is b from i on, nil where that is past its end
func after(b []byte, i int) []byte {
	if i < 0 || i > len(b) {
		return nil
	}
	return b[i:]
}
