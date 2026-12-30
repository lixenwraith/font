package font

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// most is what sfnt may do for one cell, whatever the file: a point or a segment of an outline
// is one, and a look at the file eight and one for each 256 bytes of it. To open a face it has
// an eighth of that, and as much as reading the file once.
const most = 1 << 15

// tablesMost is how many tables of a face are read, as many as sfnt takes
const tablesMost = 256

var (
	errMost   = errors.New("font: it takes more to read than a font does")
	errBroken = errors.New("font: a broken file")
)

// reader is a face as sfnt is shown it: the tables it draws by alone, in the order and on the
// boundaries it asks for, whatever the file's. sfnt looks at them through ReadAt for each part
// of a glyph and each call of a subroutine, which is where a file made to harm is stopped.
type reader struct {
	tables []table // the outlines' first
	marks  []byte  // GPOS, which sfnt reads the kerning of, and may panic of
	cff    bool
	dicts  bool // a CFF font has a dict for each of several parts of its glyphs
	colors bool // some glyphs are pictures
	left   int  // of most
	charstring
}

type table struct {
	bytes []byte
	at    int // where sfnt finds it
}

// charstring is how far sfnt is in the program of a CFF font's glyph
type charstring struct {
	loading bool // a glyph of either kind of outline
	exact   bool // its segments are counted, not the bytes sfnt looks at
	glyph   int
	args    int  // on the stack
	hints   int  // declared so far, a bit each in a mask
	search  bool // sfnt is looking for the glyph's dict, for its subroutines
	found   bool
}

// faces is where in a file each of its faces has the directory of its tables, four bytes each
func faces(file []byte) ([]byte, error) {
	switch u32(file, 0) {
	case 0x00010000, 0x4f54544f, 0x74727565: // TrueType, "OTTO" and "true"
		return make([]byte, 4), nil // at its start
	case 0x74746366: // "ttcf"
		places, n := after(file, 12), u32(file, 8)
		if n < 0 || n > len(places)/4 {
			return nil, errBroken
		}
		return places[:4*n], nil
	}
	return nil, errors.New("font: no TrueType or OpenType file")
}

// directory is the tables of the face at a place in the file, by their tags, and whether every
// one that it lists is in the file
func directory(file []byte, at int) (found map[string][]byte, whole bool) {
	found, whole = map[string][]byte{}, true
	for i := range min(u16(file, at+4), tablesMost) {
		entry := after(file, at+12+16*i)
		t, n := after(file, u32(entry, 8)), u32(entry, 12)
		if len(entry) < 16 || n < 0 || n > len(t) {
			whole = false
			continue
		}
		found[string(entry[:4])] = t[:n]
	}
	return found, whole
}

// colored is whether some glyphs of a face are pictures in colors
func colored(found map[string][]byte) bool {
	return found["CBDT"] != nil || found["COLR"] != nil || found["SVG "] != nil || found["sbix"] != nil
}

func newReader(file []byte, index int) (*reader, error) {
	places, err := faces(file)
	if err != nil {
		return nil, err
	}
	if n := len(places) / 4; index < 0 || index >= n {
		return nil, fmt.Errorf("font: no face %d in a file of %d", index, n)
	}
	found, whole := directory(file, u32(places, 4*index))
	if !whole {
		return nil, errBroken
	}
	// One table is both of those sfnt will not go without: version 3 of each, all else 0
	spare := make([]byte, 96)
	spare[1] = 3
	found["OS/2"], found["post"] = spare, spare

	r := &reader{marks: found["GPOS"], cff: len(found["CFF "]) > 0, left: most>>3 + len(file)>>8,
		colors: colored(found)}
	version, outlines := uint32(0x00010000), "glyf"
	names := []string{"OS/2", "cmap", "glyf", "head", "hhea", "hmtx", "loca", "maxp", "post"}
	switch {
	case r.cff:
		version, outlines = 0x4f54544f, "CFF "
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
		if r.tables = append(r.tables, t); name == outlines {
			r.tables[0], r.tables[len(r.tables)-1] = t, r.tables[0]
		}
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
		copy(p, t.bytes[at:])
		r.left -= 8 + len(p)>>8
		switch {
		case !r.loading:
		case r.exact:
			r.run(p)
		case r.cff:
			r.left -= len(p)
		default:
			// The last point of a glyph of n contours ends their list: two bytes may repeat one 256
			// times. Closing a contour may take two segments more.
			if n := u16(p, 0); 0 < n && n < 1<<15 {
				r.left -= 1 + u16(p, 8+2*n) + 2*n
			}
		}
		if r.left < 0 {
			return 0, errMost
		}
		return len(p), nil
	}
	return 0, errBroken
}

// run goes through a charstring ahead of sfnt, from p's start to the operator by which it
// leaves p for another, and counts the segments it makes: an argument each at most.
func (r *reader) run(p []byte) {
	if r.search { // a range of glyphs and its dict, or the dict alone
		if len(p) < 5 || u16(p, 0) <= r.glyph && r.glyph < u16(p, 3) {
			r.search, r.found = false, true
		}
		return
	}
	i := 0
	for i < len(p) {
		op := p[i]
		i++
		switch op {
		case 28: // a number, as those from 32 on
			i += 2
			r.args++
		case 10, 29: // a subroutine of the dict's, or of the font's
			r.args--
			r.search = op == 10 && r.dicts && !r.found
			r.left -= i >> 4
			return
		case 11, 14: // back to the caller, or the end
			r.left -= i >> 4
			return
		case 12: // two bytes: sfnt has hflex, of 7 arguments, and hflex1, of 9
			if r.args -= 7; i < len(p) && p[i] == 36 {
				r.args -= 2
			}
			i++
			r.left -= 2
		case 1, 3, 18, 19, 20, 23: // hints, a bit each in the mask that may follow
			r.hints += r.args / 2
			if r.args = 0; op == 19 || op == 20 {
				i += (r.hints + 7) / 8
			}
		default:
			switch {
			case op == 255:
				i += 4
				r.args++
			case op >= 247:
				i++
				r.args++
			case op >= 32:
				r.args++
			default: // a path
				r.left -= 1 + r.args
				r.args = 0
			}
		}
	}
	r.left -= i >> 4
}

// cid reports whether a CFF font that sfnt opened has a dict for each of several parts of its
// glyphs: whether its top dict has the operator ROS
func cid(cff []byte) bool {
	at, dict := 4, []byte(nil)
	for range 2 { // the font's name and the dict, each alone in a list
		size := int(cff[at+2])
		end := 0
		for _, b := range cff[at+3+size:][:size] {
			end = end<<8 | int(b)
		}
		at += 3 + 2*size + end - 1
		dict = cff[at-end+1 : at]
	}
	for i := 0; i < len(dict); i++ {
		switch op := dict[i]; {
		case op == 12:
			if i++; dict[i] == 30 {
				return true
			}
		case op == 28:
			i += 2
		case op == 29:
			i += 4
		case op == 30: // a number in decimal, to a half byte of ones
			for i++; dict[i]>>4 != 15 && dict[i]&15 != 15; i++ {
			}
		case op >= 247:
			i++
		}
	}
	return false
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
