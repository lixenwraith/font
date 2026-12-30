package font

import (
	"cmp"
	"runtime/debug"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"golang.org/x/text/encoding/charmap"
)

// Name is what a font file says of one of its faces, with no control character
type Name struct {
	// Family is name 16 of the file's name table, the family all weights of a design share, and
	// behind it name 1, which a weight may have to itself: "Noto Sans CJK JP" finds every weight
	// of it. Each is in English first, then in the file's other languages.
	Family []string
	Style  string // name 17, or else 2, in English where the file has it so: "Light Italic"
	Weight int    // 400 for a regular, 700 for a bold
	Width  int    // 5 for a normal one, down to 1 for a condensed and up to 9 for an expanded
	Italic bool   // or oblique
	Fixed  bool   // its letters are all as wide, by its own word
	Sans   bool   // and have no serifs, by the same

	Outlines bool // it has a table of them, without which Open refuses it
	Colors   bool // some of its glyphs are pictures in colors
}

// Names is what a font file says of its faces, the i-th being the one Open takes by i. It opens
// none, so it names one that Open refuses as well, by what there is to read of it. The styles of
// a variable font are no faces, and are not among them. Of the names it reads those in Unicode,
// and the Mac's in English. It takes no more of memory and time than Open may.
func Names(file []byte) (names []Name, err error) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if recover() != nil {
			names, err = nil, errBroken
		}
	}()
	places, err := faces(file)
	if err != nil {
		return nil, err
	}
	left := 4<<20 + 4*len(file) // to allocate, each thing at the most it may take
	for ; len(places) > 0; places = places[4:] {
		name := named(file, u32(places, 0), &left)
		if left < 0 {
			return nil, errMost
		}
		names = append(names, name)
	}
	return names, nil
}

// named is what the face at a place in the file is said to be, as far as left goes
func named(file []byte, at int, left *int) (n Name) {
	if *left -= 1<<10 + min(u16(file, at+4), tablesMost)<<8; *left < 0 {
		return n
	}
	found, _ := directory(file, at)
	table := found["name"]
	texts := after(table, u16(table, 4))
	var families [6][]string // names 16 by the ranks of their texts, then names 1
	var styles [6]string
	for i := range u16(table, 2) {
		if *left -= 1 << 6; *left < 0 {
			return n
		}
		record := after(table, 6+12*i)
		id, behind := u16(record, 6), 0
		switch id {
		case 1, 2:
			behind = 3
		case 16, 17:
		default:
			continue
		}
		if *left -= 1<<8 + 16*u16(record, 8); *left < 0 {
			return n
		}
		text, rank := decoded(record, texts)
		if rank += behind; id == 1 || id == 16 {
			families[rank] = append(families[rank], text)
		} else if styles[rank] == "" {
			styles[rank] = text
		}
	}
	seen := map[string]bool{"": true}
	for _, family := range slices.Concat(families[:]...) {
		if !seen[family] {
			seen[family] = true
			n.Family = append(n.Family, family)
		}
	}
	n.Style = cmp.Or(styles[:]...)
	if os2 := found["OS/2"]; len(os2) >= 64 {
		n.Weight, n.Width, n.Italic = u16(os2, 4), u16(os2, 6), u16(os2, 62)&(1|1<<9) != 0
	} else {
		mac := u16(found["head"], 44)
		n.Weight, n.Width, n.Italic = 400+300*(mac&1), 5, mac&2 != 0
	}
	if os2 := found["OS/2"]; len(os2) >= 42 { // by what PANOSE, or else IBM, has for a face's kind
		n.Sans = os2[32] == 2 && 11 <= os2[33] && os2[33] <= 15 || os2[30] == 8
	}
	n.Fixed = u32(found["post"], 12) != 0
	n.Outlines = found["glyf"] != nil || found["CFF "] != nil
	n.Colors = colored(found)
	// Some say it nowhere else, as those of B612 Mono
	n.Italic = n.Italic || strings.Contains(n.Style, "Italic") || strings.Contains(n.Style, "Oblique")
	return n
}

// decoded is the text that a record of a name table has among texts, "" for one it does not read,
// and its rank: 0 for Windows' in English, then the Mac's, which may be an older one, then others
func decoded(record, texts []byte) (text string, rank int) {
	platform, encoding, language := u16(record, 0), u16(record, 2), u16(record, 4)
	b := after(texts, u16(record, 10))
	b = b[:min(u16(record, 8), len(b))]
	switch {
	case platform == 0, platform == 3 && (encoding < 2 || encoding == 10): // in UTF-16
		units := make([]uint16, len(b)/2)
		for i := range units {
			units[i] = uint16(u16(b, 2*i))
		}
		if text = string(utf16.Decode(units)); platform == 0 || language&0x83ff != 9 { // from 0x8000 on a tag
			rank = 2
		}
	case platform == 1 && encoding == 0 && language == 0:
		runes := make([]rune, len(b))
		for i, c := range b {
			runes[i] = charmap.Macintosh.DecodeByte(c)
		}
		text, rank = string(runes), 1
	}
	return strings.TrimSpace(strings.Map(printed, text)), rank
}

// printed is r, or nothing where a terminal that shows it would obey it
func printed(r rune) rune {
	if unicode.IsControl(r) {
		return -1
	}
	return r
}
