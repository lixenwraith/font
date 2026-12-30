package font

import (
	"bytes"
	"fmt"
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
	want := []Name{{[]string{"Go"}, "Regular", 400, 5, false}, {[]string{"Pictures"}, "", 400, 5, false},
		{[]string{"Go Mono"}, "Bold Italic", 600, 5, true}, {Weight: 400, Width: 5}} // the last a file that says nothing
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
	if want := []Name{{[]string{"Varied"}, "Regular", 400, 5, false}}; err != nil || !reflect.DeepEqual(names, want) {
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
