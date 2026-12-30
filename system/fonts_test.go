package system

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/lixenwraith/font"
)

// made is a font of a test's: what it says of itself, and the runes it draws, x where none is said
type made struct {
	family                      string
	weight, width               int // 0 for a regular's
	italic, fixed, sans, colors bool
	runes, empty                string // of the second it has a glyph with nothing in it
}

func numbers(n any) []byte     { b, _ := binary.Append(nil, binary.BigEndian, n); return b }
func words(n ...uint16) []byte { return numbers(n) }
func longs(n ...uint32) []byte { return numbers(n) }

func (m made) file() []byte {
	const em = 1000
	glyphs := map[rune]uint32{}
	for _, r := range m.empty {
		glyphs[r] = 2
	}
	for _, r := range cmp.Or(m.runes, "x") {
		glyphs[r] = 1
	}
	groups := []byte(nil)
	for _, r := range slices.Sorted(maps.Keys(glyphs)) {
		groups = append(groups, longs(uint32(r), uint32(r), glyphs[r])...)
	}
	name := utf16.Encode([]rune(m.family))
	os2 := make([]byte, 78)
	copy(os2[4:], words(uint16(cmp.Or(m.weight, 400)), uint16(cmp.Or(m.width, 5))))
	if m.italic {
		os2[63] = 1
	}
	if m.sans {
		os2[32], os2[33] = 2, 11
	}
	post := make([]byte, 32)
	if m.fixed {
		post[15] = 1
	}
	block := slices.Concat(words(1, 0, 0, 0, 0, 3, 0), []byte{1, 1, 1, 1}, words(0, em/2, 0, 0x10000-em/2, 0, 0, em/2, 0))
	tables := []struct {
		tag   string
		bytes []byte
	}{
		{"OS/2", os2},
		{"cmap", slices.Concat(words(0, 1, 3, 10), longs(12), words(12, 0), longs(uint32(16+len(groups)), 0, uint32(len(glyphs))), groups)},
		{"glyf", block},
		{"head", slices.Concat(make([]byte, 18), words(em), make([]byte, 30), words(1, 0))},
		{"hhea", append(make([]byte, 34), words(3)...)},
		{"hmtx", words(em, 0, em, 0, em, 0)},
		{"loca", longs(0, 0, uint32(len(block)), uint32(len(block)))},
		{"maxp", append(words(1, 0, 3), make([]byte, 26)...)},
		{"name", slices.Concat(words(0, 1, 18, 3, 1, 0x409, 1, uint16(2*len(name)), 0), words(name...))},
		{"post", post},
	}
	if m.colors {
		tables = append(tables, struct {
			tag   string
			bytes []byte
		}{"COLR", words(0)})
	}
	file := append(longs(0x10000), words(uint16(len(tables)), 0, 0, 0)...)
	file = append(file, make([]byte, 16*len(tables))...)
	for i, table := range tables {
		file = append(file, make([]byte, -len(file)&3)...)
		copy(file[12+16*i:], slices.Concat([]byte(table.tag), longs(0, uint32(len(file)), uint32(len(table.bytes)))))
		file = append(file, table.bytes...)
	}
	return file
}

// collection is a file of several faces, each a file of one
func collection(files ...[]byte) []byte {
	file := append([]byte("ttcf"), longs(0x10000, uint32(len(files)))...)
	file = append(file, make([]byte, 4*len(files))...)
	for i, one := range files {
		at := uint32(len(file))
		binary.BigEndian.PutUint32(file[12+4*i:], at)
		file = append(file, one...)
		for j := range int(binary.BigEndian.Uint16(one[4:])) {
			place := file[int(at)+20+16*j:]
			binary.BigEndian.PutUint32(place, binary.BigEndian.Uint32(place)+at)
		}
	}
	return file
}

// tree is a directory of what a system may have: fonts by their paths, beside files that are none or
// broken, a link that loops, one to nothing and one to a directory that is there, and a directory that
// no one may read
func tree(t testing.TB, fonts map[string]made) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for name, font := range fonts {
		put(t, dir, name, font.file())
	}
	broken := made{family: "Broken"}.file()
	put(t, dir, "a/bare.ttf", bytes.Replace(broken, []byte("glyf"), []byte("flyg"), 1))
	put(t, dir, "a/cut.ttf", broken[:len(broken)-8])
	put(t, dir, "a/empty.otf", nil)
	put(t, dir, "a/text.ttc", []byte("ttcf, and no more of a collection than its name"))
	put(t, dir, "a/README", made{family: "No Font"}.file())
	put(t, dir, "locked/font.ttf", made{family: "Locked"}.file())
	if err := os.Chmod(filepath.Join(dir, "locked"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Join(dir, "locked"), 0o700) })
	for link, to := range map[string]string{"a/loop": "..", "a/self": "self", "a/gone.ttf": "nowhere", "a/twice": "."} {
		if err := os.Symlink(to, filepath.Join(dir, link)); err != nil && runtime.GOOS != "windows" {
			t.Fatal(err)
		}
	}
	return dir
}

// at is where under dir the file of a face is
func at(dir string, face *Face) string {
	if face == nil {
		return ""
	}
	path, _ := filepath.Rel(dir, face.file.path)
	return filepath.ToSlash(path)
}

func TestAFontIsFoundByItsFamilysName(t *testing.T) {
	dir := tree(t, map[string]made{
		"a/one-Black.ttf": {family: "One Mono", weight: 900}, "a/one-Italic.ttf": {family: "One Mono", italic: true},
		"a/one-Medium.TTF": {family: "One Mono", weight: 500}, "a/one-Narrow.ttf": {family: "One Mono", weight: 500, width: 3},
		"b/deep/down/two.otf": {family: "Two-Sans 源", italic: true}, "b/three.ttf": {family: "Three"}, "c/three.ttf": {family: "Three"},
	})
	fonts := Under(filepath.Join(dir, "nowhere"), dir)
	for name, want := range map[string]string{
		"One Mono": "a/one-Medium.TTF", "one mono": "a/one-Medium.TTF", "OneMono": "a/one-Medium.TTF", "one-mono ": "a/one-Medium.TTF",
		"Two Sans 源": "b/deep/down/two.otf", "Three": "b/three.ttf", "One": "", "": "", "No Font": "",
	} {
		face, err := fonts.Named(name)
		if at(dir, face) != want || (err == nil) != (want != "") {
			t.Errorf("%q is %q, %v, want %q", name, at(dir, face), err, want)
		}
		if again, _ := fonts.Named(name); again != face {
			t.Errorf("%q is opened twice", name)
		}
	}
	if face, _ := Under(filepath.Join(dir, "c"), dir).Named("Three"); at(dir, face) != "c/three.ttf" {
		t.Errorf("of two directories the font is from %q, not the first", at(dir, face))
	}
}

// A face of the name that does not open gives way to the next, and is told of where there is none
func TestABrokenFontIsPassedOver(t *testing.T) {
	dir := tree(t, map[string]made{"b/broken.ttf": {family: "Broken", weight: 900}})
	if face, err := Under(dir).Named("Broken"); at(dir, face) != "b/broken.ttf" {
		t.Errorf("it is %q, %v", at(dir, face), err)
	}
	if _, err := Under(tree(t, nil)).Named("Broken"); err == nil || err.Error() != "font: it has no outlines" {
		t.Errorf("a font whose one file is broken: %v", err)
	}
}

func TestALinkToADirectoryIsFollowedOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a user may make no link there, and Wine follows none that it made")
	}
	dir, other := tree(t, nil), tree(t, map[string]made{"far.ttf": {family: "Far"}})
	if err := os.Symlink(other, filepath.Join(dir, "a/away")); err != nil {
		t.Fatal(err)
	}
	if face, err := Under(dir).Named("Far"); at(dir, face) != "a/away/far.ttf" {
		t.Errorf("a font behind a link is %q, %v", at(dir, face), err)
	}
	seen := map[fs.FileInfo]string{}
	for _, path := range files([]string{dir, dir, other}) {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		for was, before := range seen {
			if os.SameFile(was, info) {
				t.Errorf("%s is %s again", path, before)
			}
		}
		seen[info] = path
	}
}

// What is read of each face of a file says of it what all of the file does, whatever bytes it is
func FuzzWhatIsReadOfAFileSaysWhatItDoes(f *testing.F) {
	one := made{family: "One", weight: 300, width: 3, italic: true, runes: "xyz"}.file()
	f.Add([]byte(nil))
	f.Add(one)
	f.Add(collection(one, made{family: "Two"}.file()))
	f.Fuzz(func(t *testing.T, file []byte) {
		from := bytes.NewReader(file)
		at := places(from)
		names, unnamed := font.Names(file)
		runes, unlisted := font.Runes(file)
		if unnamed == nil && len(at) != min(len(names), facesMost) {
			t.Fatalf("it has %d faces, want %d", len(at), len(names))
		}
		for i, place := range at {
			of, _ := described(from, len(file), place, nil)
			if len(of) > 1<<13+5*len(file) {
				t.Fatalf("%d bytes are read for a face in a file of %d", len(of), len(file))
			}
			// All faces at once may be too many to read
			if name, err := font.Names(of); unnamed == nil && err == nil && !reflect.DeepEqual(name[0], names[i]) {
				t.Fatalf("face %d is %+v, want %+v", i, name[0], names[i])
			}
			if has, err := font.Runes(of); unlisted == nil && err == nil && !slices.Equal(has[0], runes[i]) {
				t.Fatalf("face %d has %U, want %U", i, has[0], runes[i])
			}
		}
	})
}
