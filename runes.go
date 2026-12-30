package font

import (
	"runtime/debug"
	"unicode"
)

// Runes is what runes a font file says that each of its faces has, the i-th being the one Open takes by
// i: ranges of them, the first and the last of each, in their order and apart. A face may have a rune
// and draw none for it, which Has tells of one that is open, and draws none that is not here, but for a
// letter and its mark that it has as one rune. What a face has in no table of Unicode's is left out.
// Faces that share a table share its ranges. It takes no more of memory and time than Open may.
func Runes(file []byte) (runes [][][2]rune, err error) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if recover() != nil {
			runes, err = nil, errBroken
		}
	}()
	places, err := faces(file)
	if err != nil {
		return nil, err
	}
	left := 4<<20 + 4*len(file) // to allocate, and a byte for each rune looked at
	type table struct {         // where it is, and how long
		at *byte
		n  int
	}
	seen := map[table][][2]rune{}
	for ; len(places) > 0; places = places[4:] {
		at := u32(places, 0)
		if left -= 1<<10 + min(u16(file, at+4), tablesMost)<<8; left < 0 {
			return nil, errMost
		}
		found, _ := directory(file, at)
		list := listed(found["cmap"])
		var has [][2]rune
		if len(list) > 0 {
			var ok bool
			if has, ok = seen[table{&list[0], len(list)}]; !ok {
				has = ranges(list, &left)
				seen[table{&list[0], len(list)}] = has
			}
		}
		if left < 0 {
			return nil, errMost
		}
		runes = append(runes, has)
	}
	return runes, nil
}

// listed is the list of a cmap table that sfnt looks a rune up in, the first of the widest, of the two
// formats that fonts have it in
func listed(cmap []byte) (list []byte) {
	widest := 0
	for i := range u16(cmap, 2) {
		width := 0
		switch record := after(cmap, 4+8*i); u32(record, 0) { // the platform and its encoding
		case 3, 3 << 16, 3<<16 | 1: // of 16 bits
			width = 2
		case 4, 3<<16 | 10: // of all of Unicode
			width = 4
		}
		if width > widest {
			at := after(cmap, u32(cmap, 8+8*i))
			if format := u16(at, 0); format == 4 || format == 12 {
				widest, list = width, at
			}
		}
	}
	return list
}

// ranges are the runes a list has a glyph for, as far as left goes and the list is in order
func ranges(list []byte, left *int) (runes [][2]rune) {
	add := func(first, last int) {
		if n := len(runes); first > last {
			return
		} else if n > 0 && int(runes[n-1][1]) == first-1 {
			runes[n-1][1] = rune(last)
			return
		}
		*left -= 32 // of a slice that grows
		runes = append(runes, [2]rune{rune(first), rune(last)})
	}
	past := 0 // the last range's end, and one
	if u16(list, 0) == 12 {
		for i := range u32(list, 12) {
			group := after(list, 16+12*i)
			first, last, glyph := u32(group, 0), u32(group, 4), u32(group, 8)
			if len(group) < 12 || first < past || last < first || last > unicode.MaxRune || *left < 0 {
				break
			}
			if past = last + 1; glyph == 0 { // the glyph for a rune that has none
				first++
			}
			add(first, last)
		}
		return runes
	}
	n := u16(list, 6) / 2
	ends, firsts := after(list, 14), after(list, 16+2*n)
	deltas, places := after(firsts, 2*n), after(firsts, 4*n)
	for i := range n {
		first, last, delta, place := u16(firsts, 2*i), u16(ends, 2*i), u16(deltas, 2*i), u16(places, 2*i)
		if first < past || last < first || *left < 0 {
			break
		}
		past = last + 1
		if place == 0 { // the glyphs lie as the runes do, and one of them may be none
			none := -delta & 0xffff
			if none < first || none > last {
				add(first, last)
			} else {
				add(first, none-1)
				add(none+1, last)
			}
			continue
		}
		*left -= past - first
		for r := first; r <= last; r++ {
			if u16(places, 2*i+place+2*(r-first)) != 0 {
				add(r, r)
			}
		}
	}
	return runes
}
