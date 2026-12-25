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

// join is a file of one face of tables, in the order names has them, or their own where it has
// none, each off bytes past a boundary of four
func join(tables map[string][]byte, off int, names ...string) []byte {
	if names == nil {
		names = slices.Sorted(maps.Keys(tables))
	}
	file := append(longs(0x10000), words(len(names), 0, 0, 0)...)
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
	return map[string][]byte{"cmap": cmap([]rune(runes)), "glyf": glyf, "head": head, "hhea": hhea, "hmtx": hmtx, "loca": loca, "maxp": maxp,
		"post": append(longs(0x30000), make([]byte, 28)...)}
}

// block is a glyph's outline in a glyf table: a rectangle in the font's units
func block(left, foot, right, top int) []byte {
	b := append(words(1, 0, 0, 0, 0, 3, 0), 1, 1, 1, 1)
	b = append(b, words(left, 0, right-left, 0)...)
	return append(b, words(foot, top-foot, 0, foot-top)...)
}
