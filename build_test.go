package font

import (
	"encoding/binary"
	"maps"
	"slices"
)

// words is numbers as a font file has them, two bytes each and the high one first
func words(n ...int) (b []byte) {
	for _, n := range n {
		b = binary.BigEndian.AppendUint16(b, uint16(n))
	}
	return b
}

func longs(n ...int) (b []byte) {
	for _, n := range n {
		b = binary.BigEndian.AppendUint32(b, uint32(n))
	}
	return b
}

// cut is the tables of a file of one face
func cut(file []byte) map[string][]byte {
	tables := map[string][]byte{}
	for i := range u16(file, 4) {
		entry := file[12+16*i:]
		tables[string(entry[:4])] = file[u32(entry, 8):][:u32(entry, 12)]
	}
	return tables
}

// join is a file of one face of tables, in the order names has them, or their own where it has
// none, each off bytes past a boundary of four
func join(tables map[string][]byte, off int, names ...string) []byte {
	if names == nil {
		names = slices.Sorted(maps.Keys(tables))
	}
	version := 0x10000
	if tables["CFF "] != nil || tables["CFF2"] != nil {
		version = 0x4f54544f
	}
	file := append(longs(version), words(len(names), 0, 0, 0)...)
	file = append(file, make([]byte, 16*len(names))...)
	for i, name := range names {
		for len(file)%4 != off {
			file = append(file, 0)
		}
		copy(file[12+16*i:], name)
		copy(file[20+16*i:], longs(len(file), len(tables[name])))
		file = append(file, tables[name]...)
	}
	return file
}

// collection is a file of several faces, each a file of one
func collection(files ...[]byte) []byte {
	file := append([]byte("ttcf"), longs(0x10000, len(files))...)
	file = append(file, make([]byte, 4*len(files))...)
	for i, one := range files {
		at := len(file)
		copy(file[12+4*i:], longs(at))
		file = append(file, one...)
		for j := range u16(one, 4) {
			entry := file[at+12+16*j:]
			copy(entry[8:], longs(u32(entry, 8)+at))
		}
	}
	return file
}

// cmap maps each rune to the glyph after the last one's, the first to glyph 1
func cmap(runes []rune) []byte {
	groups := []byte(nil)
	order := slices.Sorted(slices.Values(runes))
	for _, r := range order {
		groups = append(groups, longs(int(r), int(r), slices.Index(runes, r)+1)...)
	}
	b := append(words(0, 1, 3, 10), longs(12)...)
	b = append(b, words(12, 0)...)
	return append(append(b, longs(16+len(groups), 0, len(runes))...), groups...)
}

// outlined is a TrueType font of 2048 units an em whose glyphs are outlines, as a glyf table has them, one
// for each rune behind that of none, and advances
func outlined(runes string, advances []int, outlines ...[]byte) map[string][]byte {
	glyf, loca, hmtx := []byte(nil), longs(0), []byte(nil)
	for i, outline := range outlines {
		glyf = append(glyf, outline...)
		loca = append(loca, longs(len(glyf))...)
		hmtx = append(hmtx, words(advances[i], 0)...)
	}
	head, hhea, maxp := make([]byte, 54), make([]byte, 36), make([]byte, 32)
	copy(head[18:], words(2048))
	copy(head[50:], words(1))
	copy(hhea[34:], words(len(outlines)))
	copy(maxp[4:], words(len(outlines)))
	return map[string][]byte{"cmap": cmap([]rune(runes)), "glyf": glyf, "head": head, "hhea": hhea, "hmtx": hmtx, "loca": loca, "maxp": maxp}
}

// of is a glyph's own outline in a TrueType font
func of(file []byte, r rune) (outline []byte, advance int) {
	face, err := Open(file, 0)
	if err != nil {
		panic(err)
	}
	index, _ := face.font.GlyphIndex(nil, r)
	wide, _ := face.font.GlyphAdvance(nil, index, face.unit, 0)
	t, at := cut(file), 0
	next := 0
	if u16(t["head"], 50) == 0 {
		at, next = 2*u16(t["loca"], 2*int(index)), 2*u16(t["loca"], 2*int(index)+2)
	} else {
		at, next = u32(t["loca"], 4*int(index)), u32(t["loca"], 4*int(index)+4)
	}
	return t["glyf"][at:next], int(wide)
}

// list is one of a CFF table's
func list(items ...[]byte) []byte {
	if len(items) == 0 {
		return words(0)
	}
	b, data := append(words(len(items)), 4), []byte(nil)
	b = append(b, longs(1)...)
	for _, item := range items {
		data = append(data, item...)
		b = append(b, longs(len(data)+1)...)
	}
	return append(b, data...)
}

// programmed is a CFF font of 1000 units an em whose glyphs are programs, one for each rune behind
// that of none, which call shared and own subroutines: those of its one dict, or as a CJK font has
// them of the last of dicts
func programmed(runes string, dicts int, shared, own [][]byte, programs ...[]byte) map[string][]byte {
	number := func(n int) []byte { return append([]byte{29}, longs(n)...) }
	entry := func(op []byte, n ...int) (b []byte) {
		for _, n := range n {
			b = append(b, number(n)...)
		}
		return append(b, op...)
	}
	var charstrings, private, fonts, choose int
	top := func() []byte {
		if dicts == 0 {
			return append(entry([]byte{17}, charstrings), entry([]byte{18}, 6, private)...)
		}
		b := append(entry([]byte{12, 30}, 0, 0, 0), entry([]byte{17}, charstrings)...)
		return append(append(b, entry([]byte{12, 36}, fonts)...), entry([]byte{12, 37}, choose)...)
	}
	b := []byte{1, 0, 4, 4}
	b = append(b, list([]byte("test"))...)
	at := len(b)
	for range 2 { // the second time with the places the first one found
		b = append(b[:at], list(top())...)
		b = append(append(b, list()...), list(shared...)...)
		charstrings = len(b)
		b = append(b, list(programs...)...)
		private = len(b)
		b = append(append(b, entry([]byte{19}, 6)...), list(own...)...)
		if dicts == 0 {
			continue
		}
		choose = len(b)
		b = append(append(b, 3), words(2, 0)...)
		b = append(append(append(b, 0), words(1)...), byte(dicts-1))
		b = append(b, words(len(programs))...)
		fonts = len(b)
		var each [][]byte
		for range dicts {
			each = append(each, entry([]byte{18}, 6, private))
		}
		b = append(b, list(each...)...)
	}
	advances := slices.Repeat([]int{1000}, len(programs))
	tables := outlined(runes, advances, make([][]byte, len(programs))...)
	copy(tables["head"][18:], words(1000))
	copy(tables["maxp"], longs(0x5000))
	tables["maxp"] = tables["maxp"][:6]
	delete(tables, "glyf")
	delete(tables, "loca")
	tables["CFF "] = b
	return tables
}

// standing is a GPOS table of one lookup, by which mark's point m stands on glyph on's o
func standing(kind, mark, on int, m, o [2]int) []byte {
	pair := words(1, 12, 18, 1, 24, 36, 1, 1, mark, 1, 1, on,
		1, 0, 6, 1, m[0], m[1], 1, 4, 1, o[0], o[1])
	lookup := words(kind, 0, 1, 8)
	if kind == extension { // by a lookup of another kind, further on
		lookup = append(lookup, words(1, markToBase, 0, 8)...)
	}
	return slices.Concat(words(1, 0, 0, 0, 10, 1, 4), lookup, pair)
}

// block is a glyph's outline in a glyf table: a rectangle in the font's units
func block(left, foot, right, top int) []byte {
	b := append(words(1, 0, 0, 0, 0, 3, 0), 1, 1, 1, 1)
	b = append(b, words(left, 0, right-left, 0)...)
	return append(b, words(foot, top-foot, 0, foot-top)...)
}
