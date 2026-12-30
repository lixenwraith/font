package font

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"unicode/utf16"

	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/goregular"
)

// record is one of a name table's: name id in a language, as a platform has it encoded
type record struct {
	platform, encoding, language, id int
	text                             string
}

const english, japanese = 0x409, 0x411 // as Windows numbers them

// called is a name table
func called(records ...record) []byte {
	b, texts := words(0, len(records), 6+12*len(records)), []byte(nil)
	for _, r := range records {
		text := []byte(r.text) // the Mac's is a byte a letter
		if r.platform != 1 {
			text = nil
			for _, unit := range utf16.Encode([]rune(r.text)) {
				text = append(text, words(int(unit))...)
			}
		}
		b = append(b, words(r.platform, r.encoding, r.language, r.id, len(text), len(texts))...)
		texts = append(texts, text...)
	}
	return append(b, texts...)
}

// The i-th name is of the face Open takes by i, and a face that Open refuses is named among them
func TestNamesAreOfTheFacesOpenTakes(t *testing.T) {
	pictures := map[string][]byte{"CBDT": words(3), "name": called(record{3, 1, english, 1, "Pictures"})}
	file := collection(goregular.TTF, join(pictures, 0), gomonobolditalic.TTF, join(lettered(nil), 0))
	want := []Name{{Family: []string{"Go"}, Style: "Regular", Weight: 400, Width: 5, Sans: true, Outlines: true},
		{Family: []string{"Pictures"}, Weight: 400, Width: 5, Colors: true},
		{Family: []string{"Go Mono"}, Style: "Bold Italic", Weight: 600, Width: 5, Italic: true, Fixed: true, Outlines: true},
		{Weight: 400, Width: 5, Outlines: true}} // a file that says nothing
	names, err := Names(file)
	if err != nil || !reflect.DeepEqual(names, want) {
		t.Fatalf("its faces are %+v, %v, want %+v", names, err, want)
	}
	for i := range names {
		if _, err := Open(file, i); (err != nil) != (i == 1) {
			t.Errorf("face %d: %v", i, err)
		}
	}
	if _, err := Open(file, len(names)); err == nil {
		t.Error("a face past the last one named opens")
	}
}

func TestAFamilyIsFirstTheOneAllItsWeightsShare(t *testing.T) {
	names, err := Names(join(lettered(map[string][]byte{"name": called(
		record{0, 3, 0, 1, "Unicode's Light"},
		record{1, 0, 0, 0, "A notice"},
		record{1, 0, 0, 1, "The Mac's Caf\x8e"},
		record{1, 1, 11, 1, "\x8c\xb9"}, // Japanese, in an encoding that is not read
		record{3, 1, japanese, 1, "源 Light"},
		record{3, 2, japanese, 1, "Neither is this one"},
		record{3, 1, english, 1, "Café\x1b Light\n"}, // which would do more in a terminal than show
		record{3, 1, english, 2, "Regular"},
		record{3, 1, japanese, 16, "源"},
		record{3, 1, japanese, 17, "細"},
		record{3, 1, english, 16, " Café\x00"},
		record{3, 1, english, 17, "Light"},
		record{3, 1, english + 0x400, 16, "Café in Britain"},
		record{3, 1, 0x8009, 16, "In a language the file has a tag for"},
	)}), 0))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Café", "Café in Britain", "源", "In a language the file has a tag for", "Café Light", "The Mac's Café", "Unicode's Light", "源 Light"}
	if got := names[0]; !slices.Equal(got.Family, want) || got.Style != "Light" {
		t.Errorf("it is %q, %q, want %q, Light", got.Family, got.Style, want)
	}
}

// By its OS/2 table, or its head table where it has none, and slanted where its style is called so
func TestAFaceIsAsHeavyWideAndSlantedAsItsFileSays(t *testing.T) {
	os2 := func(weight, width, selection int) []byte {
		b := make([]byte, 78)
		copy(b[4:], words(weight, width))
		copy(b[62:], words(selection))
		return b
	}
	for _, c := range []struct {
		os2    []byte
		mac    int
		style  string
		weight int
		width  int
		italic bool
	}{
		{os2(300, 3, 0), 0, "", 300, 3, false}, {os2(700, 5, 1), 0, "", 700, 5, true}, {os2(400, 7, 1<<9), 0, "", 400, 7, true}, {os2(400, 5, 0), 3, "", 400, 5, false},
		{os2(400, 5, 0), 0, "Bold Italic", 400, 5, true}, {os2(400, 5, 0), 0, "Oblique", 400, 5, true}, {nil, 0, "", 400, 5, false}, {nil, 3, "", 700, 5, true},
	} {
		tables := lettered(map[string][]byte{"OS/2": c.os2, "name": called(record{3, 1, english, 2, c.style})})
		copy(tables["head"][44:], words(c.mac))
		names, err := Names(join(tables, 0))
		if err != nil || names[0].Weight != c.weight || names[0].Width != c.width || names[0].Italic != c.italic {
			t.Errorf("%+v is %+v, %v", c, names, err)
		}
	}
}

func TestTheStylesOfAVariableFontAreNoFaces(t *testing.T) {
	axis := append([]byte("wght"), longs(100<<16, 400<<16, 900<<16)...)
	fvar := slices.Concat(words(1, 0, 16, 2, 1, 20, 2, 8), axis, words(0, 256), words(257, 0, 100, 0), words(258, 0, 900, 0))
	names, err := Names(join(lettered(map[string][]byte{"fvar": fvar, "name": called(
		record{3, 1, english, 1, "Varied"}, record{3, 1, english, 2, "Regular"}, record{3, 1, english, 256, "Weight"},
		record{3, 1, english, 257, "Thin"}, record{3, 1, english, 258, "Black"},
	)}), 0))
	if want := []Name{{Family: []string{"Varied"}, Style: "Regular", Weight: 400, Width: 5, Outlines: true}}; err != nil || !reflect.DeepEqual(names, want) {
		t.Errorf("its faces are %+v, %v, want %+v", names, err, want)
	}
}

// A few bytes may list one face a hundred times, or have its names overlap in the file, as many as
// there may be and as long
func TestNamesTooManyOrTooLongAreRefused(t *testing.T) {
	overlapping := func(records, length int) []byte {
		b := words(0, records, 6)
		for i := range records {
			b = append(b, words(3, 1, japanese, 1, length, i)...)
		}
		return append(b, bytes.Repeat(words(0x4e00), 1<<15)...)
	}
	tables := map[string][]byte{}
	for i := range 256 {
		tables[fmt.Sprintf("%04d", i)] = nil
	}
	for what, one := range map[string][]byte{
		"tables":     join(tables, 0),
		"names":      join(map[string][]byte{"name": overlapping(1<<16-1, 8)}, 0),
		"long names": join(map[string][]byte{"name": overlapping(1000, 1<<16-2)}, 0),
	} {
		const faces = 100
		file := append([]byte("ttcf"), longs(0x10000, faces)...)
		at := len(file) + 4*faces
		file = append(append(file, bytes.Repeat(longs(at), faces)...), one...)
		for i := range u16(one, 4) {
			entry := file[at+12+16*i:]
			copy(entry[8:], longs(u32(entry, 8)+at))
		}
		bounded(t, file, 0, nil, cells[0])
		if names, err := Names(file); names != nil || err != errMost {
			t.Errorf("%s: %d faces are named, %v", what, len(names), err)
		}
	}
}

// segments is a list of format 4 in a cmap table: the first and the last rune of each, what is added to
// a rune for its glyph, and where from there a list of glyphs has it, or 0
func segments(of ...[4]int) []byte {
	of = append(of, [4]int{0xffff, 0xffff, 1, 0})
	var firsts, lasts, deltas, places []byte
	for _, s := range of {
		firsts, lasts = append(firsts, words(s[0])...), append(lasts, words(s[1])...)
		deltas, places = append(deltas, words(s[2])...), append(places, words(s[3])...)
	}
	return slices.Concat(words(4, 16+8*len(of), 0, 2*len(of), 0, 0, 0), lasts, words(0), firsts, deltas, places)
}

// lists is a cmap table of lists by their platforms and encodings
func lists(of map[[2]int][]byte) []byte {
	b, data := words(0, len(of)), []byte(nil)
	for _, on := range slices.SortedFunc(maps.Keys(of), func(a, b [2]int) int { return cmp.Or(a[0]-b[0], a[1]-b[1]) }) {
		b = append(append(b, words(on[0], on[1])...), longs(4+8*len(of)+len(data))...)
		data = append(data, of[on]...)
	}
	return append(b, data...)
}

// What a face has is by the list Open takes, in ranges as few as there may be, without the runes that a
// list has the glyph of none for
func TestRunesAreWhatEachFaceSaysItHas(t *testing.T) {
	long := func(groups ...int) []byte {
		return append(append(words(12, 0), longs(16+4*len(groups), 0, len(groups)/3)...), longs(groups...)...)
	}
	short := segments([4]int{'A', 'C', 1 - 'A', 0}, [4]int{'D', 'D', 0, 0}, [4]int{'a', 'e', -'c', 0}, [4]int{'p', 'r', 0, 4})
	short = append(short, words(7, 0, 7)...) // the glyphs of p to r, behind the last place
	want := map[string][][2]rune{
		"short": {{'A', 'D'}, {'a', 'b'}, {'d', 'e'}, {'p', 'p'}, {'r', 'r'}},
		"long":  {{'B', 'C'}, {0x1f600, 0x1f601}},
	}
	all := long('A', 'B', 0, 'C', 'C', 9, 0x1f600, 0x1f601, 3)
	var files [][]byte
	var each [][][2]rune
	for _, c := range []struct {
		cmap []byte
		has  string
	}{
		{lists(map[[2]int][]byte{{3, 1}: short}), "short"}, {lists(map[[2]int][]byte{{0, 3}: short, {1, 0}: all}), "short"},
		{lists(map[[2]int][]byte{{0, 3}: short, {3, 10}: all}), "long"}, {lists(map[[2]int][]byte{{0, 4}: all, {3, 1}: short}), "long"},
		{lists(map[[2]int][]byte{{3, 1}: short, {3, 10}: words(13, 0)}), "short"}, {lists(map[[2]int][]byte{{0, 5}: all}), ""}, {nil, ""},
	} {
		files, each = append(files, join(lettered(map[string][]byte{"cmap": c.cmap}), 0)), append(each, want[c.has])
	}
	got, err := Runes(collection(files...))
	if err != nil || !reflect.DeepEqual(got, each) {
		t.Errorf("the faces have %q, %v, want %q", got, err, each)
	}
	for _, bad := range [][]byte{nil, []byte("no font")} {
		if runes, err := Runes(bad); runes != nil || err == nil {
			t.Errorf("%q has %v", bad, runes)
		}
	}
}

// Whatever Open looks up in a file is what Runes has of it
func TestRunesAreThoseThatOpenFinds(t *testing.T) {
	files := slices.Clone(goFonts)
	for _, font := range desktop {
		if file := system(font.file); file != nil && font.draws != "" {
			files = append(files, file)
		}
	}
	for _, file := range files {
		runes, err := Runes(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, has := range runes {
			face := open(t, file, i)
			for r := range rune(0x30000) {
				face.file.left = most
				index, err := face.font.GlyphIndex(&face.buf, r)
				if len(has) > 0 && r > has[0][1] {
					has = has[1:]
				}
				if in := len(has) > 0 && has[0][0] <= r; err != nil || in != (index != 0) {
					t.Fatalf("face %d: it has %U: %v, and Open has glyph %d of it, %v", i, r, in, index, err)
				}
			}
		}
	}
}

// Each of a hundred faces may have a list of its own in a few bytes, all of which find half of the runes
// there are, every other one, among the same glyphs
func TestRunesInTooManyRangesAreRefused(t *testing.T) {
	const faces = 100
	one := func(at, glyphs int) []byte { // a face's tables, and its list in one of them
		list := segments([4]int{0, 0xfffe, 0, 0})
		copy(list[28:], words(glyphs-at-12-16-12-28))
		return slices.Concat(longs(0x10000), words(1, 0, 0, 0), []byte("cmap"), longs(0, at+28, 12+len(list)), words(0, 1, 3, 1), longs(12), list)
	}
	size := len(one(0, 0))
	file := append([]byte("ttcf"), longs(0x10000, faces)...)
	for i := range faces {
		file = append(file, longs(12+4*faces+i*size)...)
	}
	glyphs := len(file) + faces*size
	for range faces {
		file = append(file, one(len(file), glyphs)...)
	}
	file = append(file, bytes.Repeat(words(1, 0), 1<<15)...)
	bounded(t, file, 0, nil, cells[0])
	if runes, err := Runes(file); runes != nil || err != errMost {
		t.Errorf("%d faces have runes, %v", len(runes), err)
	}
}
