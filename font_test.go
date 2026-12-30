package font

import (
	"bytes"
	"image"
	"image/draw"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomediumitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
	"golang.org/x/image/font/gofont/gosmallcapsitalic"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// A Face is lixenwraith/terminal's glyph.Face, which neither module names to the other
var _ interface {
	Cover(mask []byte, runes []rune, width, height, baseline int) bool
} = (*Face)(nil)

var goFonts = [][]byte{goregular.TTF, gobold.TTF, gobolditalic.TTF, goitalic.TTF, gomedium.TTF, gomediumitalic.TTF, gomono.TTF,
	gomonobold.TTF, gomonobolditalic.TTF, gomonoitalic.TTF, gosmallcaps.TTF, gosmallcapsitalic.TTF}

// desktop is fonts of a Linux desktop: what their faces are called, and what each face draws and
// lacks, which is nothing of a file that Open refuses
var desktop = []struct{ file, faces, draws, lacks string }{
	{"NotoSansCJK-Regular.ttc", "Noto Sans CJK JP, Noto Sans CJK KR, Noto Sans CJK SC, Noto Sans CJK TC, Noto Sans CJK HK, " +
		"Noto Sans Mono CJK JP, Noto Sans Mono CJK KR, Noto Sans Mono CJK SC, Noto Sans Mono CJK TC, Noto Sans Mono CJK HK", "永龘かア한A", "😀א"},
	{"NotoSerifCJK-Bold.ttc", "Noto Serif CJK JP, Noto Serif CJK KR, Noto Serif CJK SC, Noto Serif CJK TC, Noto Serif CJK HK", "永龘かア한A", "😀א"},
	{"wqy-zenhei.ttc", "WenQuanYi Zen Hei, WenQuanYi Zen Hei Mono, WenQuanYi Zen Hei Sharp", "永かア한A", "😀"}, // whose tables lie off their boundaries
	{"DroidSansFallbackFull.ttf", "Droid Sans Fallback", "永かア", "😀A한"},
	{"ipag.ttf", "IPAGothic", "永かアA", "한"},
	{"unifont.otf", "Unifont", "永かア한A", "😀"},
	{"DejaVuSans.ttf", "DejaVu Sans", "A😀א", "永"},
	{"DejaVuSansMono.ttf", "DejaVu Sans Mono", "Aﺕ", "永א"},
	{"FreeSerif.ttf", "FreeSerif", "Aאक", "永"},
	{"JetBrainsMono-LightItalic.ttf", "JetBrains Mono", "Aé", "永"},
	{"NotoSansMono-Regular.ttf", "Noto Sans Mono", "A", "永"},
	{"NotoSansHebrew-Regular.ttf", "Noto Sans Hebrew", "א", "永"},
	{"Symbola_hint.ttf", "Symbola", "A😀👍𝄞", "永"},
	{"NotoColorEmoji.ttf", "Noto Color Emoji", "", ""},
}

// system is a file of the system's fonts, by its name under the directories Linux and FreeBSD
// keep them in, nil where it has none
func system(name string) []byte {
	for _, root := range [...]string{"/usr/share/fonts/", "/usr/local/share/fonts/"} {
		for _, under := range [...]string{"", "*/", "*/*/"} {
			if paths, _ := filepath.Glob(root + under + name); len(paths) > 0 {
				file, _ := os.ReadFile(paths[0])
				return file
			}
		}
	}
	return nil
}

func open(t testing.TB, file []byte, index int) *Face {
	t.Helper()
	face, err := Open(file, index)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

// ofSystem opens a face of the system's, and skips the test where it has none
func ofSystem(t testing.TB, name string, index int) *Face {
	t.Helper()
	file := system(name)
	if file == nil {
		t.Skipf("the system has no %s", name)
	}
	return open(t, file, index)
}

// cell is one of a grid: a column of terminal's strikes, or the two of a wide rune's
type cell struct{ width, height, baseline int }

var cells = []cell{{6, 12, 10}, {12, 12, 10}, {8, 16, 13}, {16, 16, 13}, {12, 24, 19}, {24, 24, 19}}

func (c cell) times(n int) cell { return cell{c.width * n, c.height * n, c.baseline * n} }

// draw is a cell covered by runes, nil where the face does not draw them
func (c cell) draw(face *Face, runes ...rune) []byte {
	mask := make([]byte, c.width*c.height)
	if !face.Cover(mask, runes, c.width, c.height, c.baseline) {
		return nil
	}
	return mask
}

// box is the pixels that show anything, from the first column and row to past the last
func (c cell) box(mask []byte) (left, top, right, foot int) {
	left, top = c.width, c.height
	for i, share := range mask {
		if share > 0 {
			x, y := i%c.width, i/c.width
			left, top, right, foot = min(left, x), min(top, y), max(right, x+1), max(foot, y+1)
		}
	}
	return left, top, right, foot
}

// Operators of a charstring; a number from -107 to 107 is a byte, 139 more
const (
	hlineto, callsubr, back, endchar, hmoveto, callgsubr = 6, 10, 11, 14, 22, 29
	zero                                                 = 139
)

// squared is a CFF font whose A is a square a subroutine draws, and whose B is a program: its
// subroutines are the font's, or those of its one dict or the last of dicts
func squared(dicts int, shared bool, program []byte, routines ...[]byte) []byte {
	routines = append(routines, []byte{zero + 100, zero + 100, zero - 100, zero - 100, hlineto, back})
	call, all, own := byte(callsubr), [][]byte(nil), routines
	if shared {
		call, all, own = callgsubr, routines, nil
	}
	square := []byte{zero, hmoveto, zero - 107 + byte(len(routines)-1), call, endchar}
	return join(programmed("AB", dicts, all, own, []byte{endchar}, square, program), 0)
}

// lettered is a small TrueType font: letters of Go's, two marks and a space, a letter made of
// two others, and what more tables it is to have
func lettered(more map[string][]byte) map[string][]byte {
	outlines, advances := [][]byte{nil}, []int{1000}
	for _, r := range "Hx´.p" {
		outline, advance := of(goregular.TTF, r)
		outlines, advances = append(outlines, outline), append(advances, advance)
	}
	advances[3], advances[4] = 0, 0
	both := slices.Concat(words(-1, 0, 0, 0, 0), words(0x22, 2, 0), words(0x3, 3, 200, 40))
	tables := outlined("Hx\u0301\u0323p y", append(advances, 600, 1000), append(outlines, nil, both)...)
	for name, table := range more {
		tables[name] = table
	}
	return tables
}

// everyFace is every face the tests know of: Go's, small ones, and those of the system's desktop
func everyFace(t testing.TB) (all []*Face) {
	twice := []byte{zero, hmoveto, zero - 107, callsubr, zero + 50, hmoveto, zero - 107, callsubr, endchar}
	files := append(slices.Clone(goFonts), join(lettered(nil), 0), squared(0, false, twice), squared(3, false, twice),
		join(lettered(map[string][]byte{"GPOS": standing(markToBase, 3, 1, [2]int{300, 1200}, [2]int{800, 1500})}), 0))
	for _, font := range desktop {
		if file := system(font.file); file != nil && font.draws != "" {
			files = append(files, file)
			t.Log("with the system's", font.file)
		}
	}
	for _, file := range files {
		names, err := Names(file)
		if err != nil {
			t.Fatal(err)
		}
		for i := range names {
			all = append(all, open(t, file, i))
		}
	}
	return all
}

// atRandom has try drawn faces, runes and cells n times, and fails where it draws none
func atRandom(t *testing.T, n int, try func(face *Face, runes []rune, c cell) (drawn bool)) {
	t.Helper()
	seed := rand.Uint64()
	random := rand.New(rand.NewPCG(seed, 0))
	faces, drawn := everyFace(t), 0
	among := [][2]rune{{'!', '~'}, {'!', '~'}, {'A', 'B'}, {0xa0, 0x24f}, {0x391, 0x451}, {0x2190, 0x26ff}, {0x3041, 0x30fe}, {0x4e00, 0x9fff}, {0xac00, 0xd7a3}, {0, 0x10ffff}}
	pick := func(from [2]rune) rune { return from[0] + random.Int32N(from[1]-from[0]+1) }
	for range n {
		runes := []rune{pick(among[random.IntN(len(among))])}
		for random.IntN(3) == 0 {
			runes = append(runes, pick([2]rune{0x300, 0x33f}))
		}
		c := cell{1 + random.IntN(40), 1 + random.IntN(40), 0}
		if c.baseline = 1 + random.IntN(c.height); random.IntN(2) == 0 {
			c = cells[random.IntN(len(cells))]
		}
		if try(faces[random.IntN(len(faces))], runes, c) {
			drawn++
		}
		if t.Failed() {
			t.Fatalf("of seed %d: %+q in %+v", seed, string(runes), c)
		}
	}
	if drawn < n/10 {
		t.Errorf("of %d only %d were drawn", n, drawn)
	}
}

func TestCoverWritesTheCellAloneOrNothing(t *testing.T) {
	noise := func(b []byte) []byte {
		for i := range b {
			b[i] = byte(rand.Uint32())
		}
		return b
	}
	atRandom(t, 4000, func(face *Face, runes []rune, c cell) bool {
		n := c.width * c.height
		mask, other := noise(make([]byte, n+50)), noise(make([]byte, n+50))
		held := slices.Clone(mask)
		drawn := face.Cover(mask, runes, c.width, c.height, c.baseline)
		again := face.Cover(other, runes, c.width, c.height, c.baseline)
		switch {
		case drawn != again || drawn && !bytes.Equal(mask[:n], other[:n]):
			t.Error("the same call twice draws two cells")
		case !drawn && !bytes.Equal(mask, held):
			t.Error("a cell not drawn is written")
		case !bytes.Equal(mask[n:], held[n:]):
			t.Error("the mask is written past the cell")
		}
		return drawn
	})
}

// A cell twice the size has its glyph twice the size. An edge may lie anywhere in its pixel,
// which is two of the larger cell's.
func TestAGlyphGrowsWithItsCell(t *testing.T) {
	atRandom(t, 2000, func(face *Face, runes []rune, c cell) bool {
		small, large := c.draw(face, runes...), c.times(2).draw(face, runes...)
		if small == nil || large == nil {
			return false // the ink of a small one may be too faint to show
		}
		var a, b [4]int
		a[0], a[1], a[2], a[3] = c.box(small)
		b[0], b[1], b[2], b[3] = c.times(2).box(large)
		for i := range a {
			if off := b[i] - 2*a[i]; a[2] > 0 && (off < -2 || off > 2) {
				t.Errorf("the ink is in %v, and in twice the cell in %v", a, b)
			}
		}
		return true
	})
}

// Whatever the cell's shape its glyph is all there, in the proportions it has where there is room
func TestWhatWouldPassTheCellIsDrawnSmaller(t *testing.T) {
	roomy := cell{900, 900, 600}
	atRandom(t, 400, func(face *Face, runes []rune, c cell) bool {
		c = c.times(12)
		small, whole := c.draw(face, runes...), roomy.draw(face, runes...)
		if small == nil || whole == nil {
			return false
		}
		l, top, r, foot := c.box(small)
		wl, wt, wr, wf := roomy.box(whole)
		w, h, ww, wh := r-l, foot-top, wr-wl, wf-wt
		if off := w*wh - h*ww; r > 0 && max(off, -off) > 2*(w+h+ww+wh) {
			t.Errorf("the ink is %d by %d, and where there is room %d by %d", w, h, ww, wh)
		}
		return true
	})
}

// A stroke a pixel wide that lies half over each of two shows in both, and one over whole pixels as it is
func TestAThinStrokeIsNotGray(t *testing.T) {
	c := cell{100, 100, 88} // 20.48 units a pixel
	thin := c.draw(open(t, join(outlined("l", []int{0, 2048}, nil, block(522, 0, 543, 1500)), 0), 0), 'l')[50*100:][:100]
	for x, share := range thin {
		if in := x == 25 || x == 26; in && (share < 155 || share > 170) || !in && share > 8 {
			t.Errorf("column %d is %d", x, share)
		}
	}
	broad := c.draw(open(t, join(outlined("l", []int{0, 2048}, nil, block(512, 0, 1024, 1500)), 0), 0), 'l')[50*100:][:100]
	if !bytes.Equal(broad, slices.Concat(make([]byte, 25), bytes.Repeat([]byte{255}, 25), make([]byte, 50))) {
		t.Errorf("a stroke over whole pixels is %v", broad)
	}
}

func TestLettersStandOnTheLine(t *testing.T) {
	for _, file := range goFonts {
		face := open(t, file, 0)
		for _, c := range cells {
			for _, r := range "HIxz" {
				if _, _, _, foot := c.box(c.draw(face, r)); foot != c.baseline {
					t.Errorf("%c stands on row %d of %+v", r, foot, c)
				}
			}
			if _, _, _, foot := c.box(c.draw(face, ',')); foot <= c.baseline {
				t.Errorf("a comma ends on the line of %+v", c)
			}
		}
	}
}

func TestManyGoroutinesDrawWithOneFace(t *testing.T) {
	for _, face := range everyFace(t) {
		var want [94][]byte
		for i := range want {
			want[i] = cells[i%len(cells)].draw(face, rune('!'+i))
		}
		var all sync.WaitGroup
		for range 8 {
			all.Go(func() {
				for _, i := range rand.Perm(len(want)) {
					r := rune('!' + i)
					if got := cells[i%len(cells)].draw(face, r); !bytes.Equal(got, want[i]) || face.Has(r) != (want[i] != nil) {
						t.Errorf("%c is drawn otherwise beside others", r)
					}
				}
			})
		}
		all.Wait()
	}
}

// Has is Cover's answer for a rune alone, whatever the cell, and what both take shows something
func TestHasIsTrueWhereCoverDrawsTheRune(t *testing.T) {
	large := cell{96, 96, 78}
	atRandom(t, 20000, func(face *Face, runes []rune, c cell) bool {
		r := runes[0]
		has, drawn := face.Has(r), large.draw(face, r)
		if small := c.draw(face, r); has != (small != nil) || has != (drawn != nil) {
			t.Errorf("Has is %v, and Cover %v and %v in two cells", has, small != nil, drawn != nil)
		}
		if has && !blank(r) && !slices.ContainsFunc(drawn, func(share byte) bool { return share > 0 }) {
			t.Error("a glyph that shows nothing is drawn")
		}
		return has
	})
}

func TestCoverAndHasAllocateNothing(t *testing.T) {
	mask, c := make([]byte, 24*24), cells[5]
	face := open(t, join(lettered(map[string][]byte{"GPOS": standing(markToMark, 4, 3, [2]int{}, [2]int{})}), 0), 0)
	for _, runes := range [][]rune{[]rune("H"), []rune("x\u0301\u0323"), []rune("\u4e00"), []rune("H\ufe0f")} {
		if n := testing.AllocsPerRun(100, func() { face.Cover(mask, runes, c.width, c.height, c.baseline) }); n > 0 {
			t.Errorf("%+q allocates %v times", string(runes), n)
		}
		if n := testing.AllocsPerRun(100, func() { face.Has(runes[0]) }); n > 0 {
			t.Errorf("to know of %+q allocates %v times", runes[0], n)
		}
	}
}

// No cell is drawn that is none, whose mask is short, or whose line is outside it, nor with the
// nil face that Open leaves who drops its error
func TestNoCellIsDrawnOfNoSense(t *testing.T) {
	face, mask := open(t, goregular.TTF, 0), make([]byte, 24*24)
	for _, c := range []cell{{0, 24, 19}, {24, 0, 0}, {-24, -24, 19}, {25, 24, 19}, {math.MaxInt, 4, 3}, {24, 24, 0}, {24, 24, 25}} {
		if face.Cover(mask, []rune{'x'}, c.width, c.height, c.baseline) {
			t.Errorf("%+v is drawn", c)
		}
	}
	if face.Cover(mask, nil, 24, 24, 19) || (*Face)(nil).Cover(mask, []rune{'x'}, 24, 24, 19) || (*Face)(nil).Has('x') {
		t.Error("no runes are drawn, or no face draws")
	}
	if slices.ContainsFunc(mask, func(share byte) bool { return share > 0 }) {
		t.Error("the mask is written")
	}
}

// sfnt refuses a table off a boundary of four bytes, as every one of WenQuanYi Zen Hei's, and
// one out of its order; it reads the kerning, whose faults are no fault here, and not what
// varies a font, which is drawn as it stands
func TestAFontIsDrawnWhateverLiesAroundItsOutlines(t *testing.T) {
	want := open(t, join(lettered(nil), 0), 0)
	junk := bytes.Repeat([]byte{0xff}, 40)
	more := lettered(map[string][]byte{"GPOS": junk, "GSUB": junk, "fvar": junk, "gvar": junk, "kern": junk, "name": junk, "post": junk, "OS/2": junk})
	names := strings.Fields("post OS/2 name maxp loca kern hmtx hhea head gvar glyf fvar cmap GSUB GPOS")
	for off := range 4 {
		face := open(t, join(more, off, names...), 0)
		for _, r := range "Hxpy" {
			if c := cells[5]; !bytes.Equal(c.draw(face, r), c.draw(want, r)) {
				t.Errorf("tables %d bytes off a boundary draw another %c", off, r)
			}
		}
	}
}

func TestOpenTakesTheFaceOfACollectionAskedFor(t *testing.T) {
	files, c := [][]byte{goregular.TTF, squared(0, true, []byte{endchar}), gomono.TTF}, cells[5]
	file := collection(files...)
	for i, alone := range files {
		if !bytes.Equal(c.draw(open(t, file, i), 'A'), c.draw(open(t, alone, 0), 'A')) {
			t.Errorf("face %d is another", i)
		}
	}
}

func TestOpenSaysWhatItRefuses(t *testing.T) {
	bare := outlined("AB", []int{1000, 1000, 1000}, nil, nil, nil)
	bare["glyf"] = make([]byte, 4)
	colored := maps.Clone(bare)
	colored["COLR"] = words(0)
	for _, c := range []struct {
		what, why string
		file      []byte
		index     int
	}{
		{"nil", "no TrueType or OpenType file", nil, 0},
		{"a text", "no TrueType or OpenType file", []byte("no font at all, though it is long enough for one"), 7},
		{"a number past a font's one", "no face 1 in a file of 1", goregular.TTF, 1},
		{"a number under none", "no face -1 in a file of 1", goregular.TTF, -1},
		{"a number past a collection's last", "no face 2 in a file of 2", collection(goregular.TTF, gomono.TTF), 2},
		{"a style of a variable font", "no face 65536 in a file of 1", goregular.TTF, 65536},
		{"a file cut short", "broken", goregular.TTF[:len(goregular.TTF)/2], 0},
		{"outlines of CFF2", "CFF2", join(map[string][]byte{"CFF2": words(2), "fvar": words(1)}, 0), 0},
		{"pictures alone", "pictures in colors", join(map[string][]byte{"CBDT": words(3), "CBLC": words(3)}, 0), 0},
		{"pictures over outlines of nothing", "pictures in colors", join(colored, 0), 0},
		{"outlines of nothing", "no outlines", join(bare, 0), 0},
		{"bitmaps alone", "no outlines", join(map[string][]byte{"EBDT": words(2), "glyf": nil}, 0), 0},
	} {
		face, err := Open(c.file, c.index)
		if face != nil || err == nil || !strings.HasPrefix(err.Error(), "font: ") || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s opens as %v: %v, want %q", c.what, face != nil, err, c.why)
		}
	}
}

// Many a font has empty glyphs for the runes it draws none of, a thousand ahead of its first letter
// in SetoFont's: it opens, and those are another face's to draw
func TestAFontOfManyEmptyGlyphsOpens(t *testing.T) {
	outlines, advances, runes := make([][]byte, 5001), make([]int, 5001), make([]rune, 5000)
	for i := range runes {
		runes[i] = '\u4e00' + rune(i)
	}
	outlines[5000] = block(100, 0, 900, 900)
	face, c := open(t, join(outlined(string(runes), advances, outlines...), 0), 0), cells[5]
	if c.draw(face, runes[0]) != nil || c.draw(face, runes[4999]) == nil {
		t.Error("an empty glyph is drawn, or the one that is not is not")
	}
}

// Of a font of pictures in colors a glyph with an outline is drawn in one color, and one whose
// outline is empty is not, but for a space
func TestAPictureInColorsIsDrawnByItsOutlineOrNot(t *testing.T) {
	h, advance := of(goregular.TTF, 'H')
	tables := outlined("AB ", []int{0, advance, advance, advance}, nil, h, nil, nil)
	tables["COLR"] = words(0)
	face, c := open(t, join(tables, 0), 0), cells[4]
	if !bytes.Equal(c.draw(face, 'A'), c.draw(open(t, goregular.TTF, 0), 'H')) {
		t.Error("the outline is not drawn")
	}
	if c.draw(face, 'B') != nil {
		t.Error("an outline of nothing is drawn")
	}
	if !bytes.Equal(c.draw(face, ' '), make([]byte, c.width*c.height)) {
		t.Error("a space is not a blank cell")
	}
}

// Of a rune it does not draw a font may have a speck, which shows in a large cell alone
func TestASpeckIsNoGlyph(t *testing.T) {
	face := open(t, join(outlined("A\u00bf.", []int{0, 1000, 1000, 1000}, nil, block(0, 0, 900, 900), block(0, 0, 10, 40), block(0, 0, 60, 60)), 0), 0)
	for _, c := range append(cells, cell{96, 96, 78}) {
		if c.draw(face, '\u00bf') != nil || c.draw(face, '.') == nil {
			t.Errorf("a speck is drawn in %+v, or a dot is not", c)
		}
	}
}

// Letters and marks Unicode has one rune for are drawn as that: Go's fonts have no mark of their
// own, and Noto's Hangul and kana none that would stand on another letter
func TestRunesOfOneRuneAreDrawnAsIt(t *testing.T) {
	face, c := open(t, goregular.TTF, 0), cells[4]
	for whole, apart := range map[rune]string{'é': "e\u0301", 'Å': "A\u030a", 'ǻ': "a\u030a\u0301"} {
		if want := c.draw(face, whole); want == nil || !bytes.Equal(c.draw(face, []rune(apart)...), want) {
			t.Errorf("%+q is not drawn as %c", apart, whole)
		}
	}
	t.Run("CJK", func(t *testing.T) {
		face, c := ofSystem(t, "NotoSansCJK-Regular.ttc", 0), cells[5]
		for whole, apart := range map[rune]string{'が': "か\u3099", 'ぱ': "は\u309a", '한': "\u1112\u1161\u11ab"} {
			if want := c.draw(face, whole); want == nil || !bytes.Equal(c.draw(face, []rune(apart)...), want) {
				t.Errorf("%+q is not drawn as %c", apart, whole)
			}
		}
	})
}

func TestAMarkStandsWhereTheFontHasIt(t *testing.T) {
	m, o := [2]int{300, 1200}, [2]int{800, 1500}
	for _, kind := range []int{markToBase, extension, markToMark} {
		runes, on := []rune("x\u0301"), 2
		if kind == markToMark {
			runes, on = []rune("x\u0323\u0301"), 4
		}
		face := open(t, join(lettered(map[string][]byte{"GPOS": standing(kind, 3, on, m, o)}), 0), 0)
		if _, ok := face.lay(runes); !ok {
			t.Fatalf("lookup %d: %+q is not laid out", kind, string(runes))
		}
		last, under := face.glyphs[len(runes)-1], face.glyphs[len(runes)-2]
		if last.x-under.x != 500 || last.y-under.y != -300 {
			t.Errorf("lookup %d: the mark is at %d, %d of what it stands on, want 500, -300", kind, last.x-under.x, last.y-under.y)
		}
	}
	t.Run("Hebrew", func(t *testing.T) { // which leaves every place to the font's table
		face := ofSystem(t, "NotoSansHebrew-Regular.ttf", 0)
		for _, runes := range []string{"\u05d3\u05bc", "\u05e9\u05c1\u05b8"} {
			if _, ok := face.lay([]rune(runes)); !ok {
				t.Fatalf("%+q is not laid out", runes)
			}
			for _, g := range face.glyphs[1:] {
				if middle := g.x + g.middle(); middle < 0 || middle > face.glyphs[0].advance {
					t.Errorf("%+q: a point is at %d, off its letter", runes, middle)
				}
			}
		}
	})
}

// In a face that places no mark one stands over the letter's middle, clear of a tall one and of
// a mark that is there, wherever the font has its origin, and one with a side keeps to it
func TestAMarkWithNoPlaceStandsClearOverItsLetter(t *testing.T) {
	low, tall := block(200, 0, 800, 1000), block(200, 0, 800, 1500)
	right, both := block(-250, 1100, -50, 1300), block(-100, 1100, 100, 1300)
	for name, mark := range map[string][]byte{"start": block(400, 1100, 600, 1300), "middle": block(-100, 1100, 100, 1300), "end": block(-600, 1100, -400, 1300)} {
		face := open(t, join(outlined("xH\u0301\u0338\u0901\u0942\u0327", []int{0, 1000, 1000, 0, 0, 0, 0, 0}, nil, low, tall, mark, mark, right, both, both), 0), 0)
		for runes, want := range map[string]struct{ over, clear fixed.Int26_6 }{
			"x\u0301": {500, 0}, "H\u0301": {500, 1}, "x\u0301\u0301": {500, 1}, "x\u0338": {500, 0},
			"x\u0901": {850, 0}, "x\u0942": {1000, 0}, "x\u0327": {500, 0},
		} {
			face.lay([]rune(runes))
			last := face.glyphs[len(face.glyphs)-1]
			under := face.glyphs[len(face.glyphs)-2]
			if middle := last.x + last.middle(); middle != want.over {
				t.Errorf("%+q, from the letter's %s: the mark is over %d, want %d", runes, name, middle, want.over)
			}
			if gap := under.y + under.ink.Min.Y - last.y - last.ink.Max.Y; gap < 2048/16*want.clear {
				t.Errorf("%+q, from the letter's %s: the mark is %d above what is under it", runes, name, gap)
			}
		}
	}
}

// What takes room of its own is drawn beside a letter where it is one, and refused where it is a
// sign whose side its script tells, or joins two emoji: x/image reads no table that has either
func TestWhatIsNoMarkIsLaidBesideALetterOrRefused(t *testing.T) {
	b, c := block(100, 0, 900, 1000), cells[5]
	face := open(t, join(outlined("ก\u0e33क\u093f😀👍", []int{0, 1000, 1000, 1000, 1000, 1000, 1000}, nil, b, b, b, b, b, b), 0), 0)
	if advance, ok := face.lay([]rune("ก\u0e33")); !ok || advance != 2000 || face.glyphs[1].x != 1000 {
		t.Errorf("a letter that has no cell of its own is laid out %v, %d on", ok, advance)
	}
	for _, runes := range []string{"क\u093f", "😀\u200d👍", "😀👍", "ก\u0301"} {
		if c.draw(face, []rune(runes)...) != nil {
			t.Errorf("%+q is drawn", runes)
		}
	}
	if !bytes.Equal(c.draw(face, []rune("😀\ufe0f")...), c.draw(face, '😀')) {
		t.Error("an emoji asked for as one is drawn otherwise")
	}
}

// What fonts of a Linux desktop open as, are called and draw, where the system has them
func TestFontsOfTheSystem(t *testing.T) {
	for _, c := range desktop {
		t.Run(c.file, func(t *testing.T) {
			file := system(c.file)
			if file == nil {
				t.Skip("the system has none")
			}
			names, err := Names(file)
			if err != nil {
				t.Fatal(err)
			}
			var called []string
			for i, name := range names {
				called = append(called, name.Family[0])
				if c.draws == "" {
					if face, err := Open(file, i); face != nil || err == nil {
						t.Errorf("face %d opens", i)
					}
					continue
				}
				face := open(t, file, i)
				for _, r := range c.draws + c.lacks {
					if drawn := cells[5].draw(face, r) != nil; drawn != strings.ContainsRune(c.draws, r) {
						t.Errorf("face %d: %c is drawn: %v", i, r, drawn)
					}
				}
			}
			if got := strings.Join(called, ", "); got != c.faces {
				t.Errorf("its faces are %s, want %s", got, c.faces)
			}
		})
	}
}

// allocated is the bytes the program has had of the heap
func allocated() uint64 {
	all := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}}
	metrics.Read(all)
	return all[0].Value.Uint64()
}

// bounded has every call made of any bytes, and holds each to what it may do and to the others
func bounded(t testing.TB, file []byte, index int, runes []rune, c cell) (face *Face, drawn bool) {
	t.Helper()
	from, start := allocated(), time.Now()
	names, unnamed := Names(file)
	if got := allocated() - from; got > 4<<20+uint64(4*len(file)) {
		t.Errorf("Names allocates %d bytes over a file of %d", got, len(file))
	}
	from = allocated()
	has, unlisted := Runes(file)
	if got := allocated() - from; got > 4<<20+uint64(4*len(file)) {
		t.Errorf("Runes allocates %d bytes over a file of %d", got, len(file))
	}
	if unnamed == nil && unlisted == nil && len(has) != len(names) || unnamed != errMost && unlisted != errMost && (unnamed == nil) != (unlisted == nil) {
		t.Errorf("Runes has %d faces, %v, and Names %d, %v", len(has), unlisted, len(names), unnamed)
	}
	for i, runes := range has {
		for j, r := range runes {
			if r[0] > r[1] || j > 0 && r[0] <= runes[j-1][1]+1 {
				t.Fatalf("face %d has %U behind %U", i, r, runes[max(j-1, 0)])
			}
		}
	}
	from = allocated()
	face, err := Open(file, index)
	switch none := err != nil && strings.Contains(err.Error(), "no face"); {
	case unnamed == errMost: // of names that Open does not read
	case unnamed == nil && none != (index >= len(names)), unnamed != nil && (err == nil || err.Error() != unnamed.Error()):
		t.Errorf("Names has %d faces, %v, and Open says of face %d %v", len(names), unnamed, index, err)
	}
	if (face == nil) != (err != nil) {
		t.Fatalf("Open gives %v and %v", face, err)
	}
	if got := allocated() - from; got > 8<<20+uint64(8*len(file)) {
		t.Errorf("Open allocates %d bytes over a file of %d", got, len(file))
	}
	if face == nil {
		return nil, false
	}
	mask := bytes.Repeat([]byte{0xaa}, c.width*c.height+8)
	from = allocated()
	drawn = face.Cover(mask, runes, c.width, c.height, c.baseline)
	if got := allocated() - from; got > 8<<20 {
		t.Errorf("Cover allocates %d bytes", got)
	}
	if drawn {
		mask = mask[c.width*c.height:]
	}
	if len(bytes.Trim(mask, "\xaa")) > 0 {
		t.Errorf("the mask is written past the cell, or of a cell not drawn: %v", drawn)
	}
	if len(runes) > 0 && min(c.width, c.height, c.baseline) > 0 && c.baseline <= c.height {
		if has := face.Has(runes[0]); has != (c.draw(face, runes[0]) != nil) {
			t.Errorf("Has is %v of %+q, and Cover is not", has, runes[0])
		}
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("a file of %d bytes takes %v", len(file), took)
	}
	return face, drawn
}

// Few bytes may ask for any number of points: here glyphs of nine glyphs each, seven deep, the last
// of 512 points in four bytes, with which sfnt alone takes all the memory there is; and programs
// whose subroutines call the next forty times each, nine deep
func TestAFileMadeToHarmIsStopped(t *testing.T) {
	outlines, advances := [][]byte{nil, block(0, 0, 900, 900)}, slices.Repeat([]int{1000}, 10)
	for depth := range 7 {
		nine := slices.Concat(words(-1, 0, 0, 0, 0), bytes.Repeat(words(0x22, 3+depth, 0), 9))
		copy(nine[len(nine)-6:], words(2)) // the last says that none follows
		outlines = append(outlines, nine)
	}
	outlines = append(outlines, append(words(1, 0, 0, 0, 0, 511, 0), 0x39, 255, 0x39, 255))
	files := map[string][]byte{"glyphs of glyphs": join(outlined("AB", advances, outlines...), 0)}
	for name, c := range map[string]struct {
		dicts  int
		shared bool
	}{"its subroutines": {0, false}, "the font's": {0, true}, "one of dicts' subroutines": {3, false}, "the font's, of dicts": {3, true}} {
		call := byte(callsubr)
		if c.shared {
			call = callgsubr
		}
		var routines [][]byte
		for depth := range byte(8) {
			routines = append(routines, append(bytes.Repeat([]byte{zero - 107 + depth + 1, call}, 40), back))
		}
		program := append([]byte{zero, hmoveto}, append(bytes.Repeat([]byte{zero - 107, call}, 40), endchar)...)
		files[name] = squared(c.dicts, c.shared, program, routines...)
	}
	for name, file := range files {
		face, drawn := bounded(t, file, 0, []rune("B"), cells[5])
		if face == nil || drawn || cells[5].draw(face, 'A') == nil {
			t.Fatalf("%s, %d bytes: opened %v, drawn %v", name, len(file), face != nil, drawn)
		}
		face.file.left = most
		if _, err := face.load(2); err != errMost {
			t.Errorf("%s: stopped by %v", name, err)
		}
	}
}

// A program that calls often has sfnt look at the rest of itself each time, at far more bytes than
// it makes segments: one of STIX's at a million for a thousand. It is drawn, by the segments
// counted, which are not lost to a mask of hints that looks like the program's end.
func TestAProgramOfManyCallsIsDrawn(t *testing.T) {
	const hstem, hintmask = 1, 19
	hints := []byte{zero, zero + 1, zero, zero + 1, hstem, hintmask, endchar, zero, hmoveto}
	lines := append(bytes.Repeat([]byte{zero + 100, zero + 100, zero - 100, zero - 100}, 12), hlineto)
	program := slices.Concat(hints, bytes.Repeat([]byte{hintmask, back, zero - 107, callsubr}, 300), []byte{endchar})
	for _, dicts := range []int{0, 3} {
		face := open(t, squared(dicts, false, program, append(lines, back)), 0)
		if cells[5].draw(face, 'B') == nil || !face.file.exact {
			t.Errorf("of %d dicts: not drawn, or not counted", dicts)
		}
	}
	r := &reader{}
	if r.run(slices.Concat(hints, lines, []byte{back}, lines)); r.left != -(2 + 49 + (9+49+1)/16) {
		t.Errorf("a program of 49 segments, of 48 arguments and one, is counted %d", -r.left)
	}
}

func FuzzAnyBytesAreAFaceOrAnError(f *testing.F) {
	add := func(file []byte) { f.Add(file, uint8(0), "Bx\u0301", uint8(24), uint8(24), uint8(19)) }
	add(nil) // of which sfnt panics
	for _, file := range goFonts {
		add(file)
	}
	small := [][]byte{squared(0, true, []byte{zero, hmoveto, zero - 107, callgsubr, endchar}), squared(3, false, []byte{zero, hmoveto, zero - 107, callsubr, endchar}),
		join(lettered(map[string][]byte{"GPOS": standing(markToBase, 3, 2, [2]int{300, 1200}, [2]int{800, 1500}),
			"name": called(record{1, 0, 0, 1, "Caf\x8e"}, record{3, 1, english, 16, "Café"}, record{3, 1, japanese, 17, "細"})}), 0)}
	add(collection(small...))
	add(join(lettered(map[string][]byte{"cmap": lists(map[[2]int][]byte{{3, 1}: segments([4]int{'A', 'H', 1 - 'H', 0}, [4]int{'x', 'x', 0, 4})})}), 0))
	for _, file := range small {
		add(file)
		for i := range u16(file, 4) { // a parser's panic is found at the first bytes of a table
			entry := file[12+16*i:]
			for at := range min(8, u32(entry, 12)) {
				for value := range 256 {
					other := slices.Clone(file)
					other[u32(entry, 8)+at] = byte(value)
					add(other)
				}
			}
		}
	}
	f.Fuzz(func(t *testing.T, file []byte, index uint8, runes string, width, height, baseline uint8) {
		bounded(t, file, int(index), []rune(runes), cell{int(width), int(height), int(baseline)})
	})
}

// ideograph is one of three thousand in turn, as a screen of text brings them for the first time
func ideograph(i int) rune { return '\u4e00' + rune(i%3000)*6 }

// The two kinds of outline, as a font of ideographs has them
var kinds = []struct{ kind, name string }{{"CFF", "NotoSansCJK-Regular.ttc"}, {"TrueType", "DroidSansFallbackFull.ttf"}}

// The floor is x/image alone: a glyph found, loaded at its size and filled where it falls
func BenchmarkCover(b *testing.B) {
	for _, k := range kinds {
		for _, c := range []cell{cells[3], cells[5]} {
			name := k.kind + "/" + strconv.Itoa(c.width)
			b.Run(name+"/Cover", func(b *testing.B) {
				face, mask, runes := ofSystem(b, k.name, 0), make([]byte, c.width*c.height), make([]rune, 1)
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					runes[0] = ideograph(i)
					face.Cover(mask, runes, c.width, c.height, c.baseline)
				}
			})
			b.Run(name+"/floor", func(b *testing.B) {
				ofSystem(b, k.name, 0)
				fonts, err := sfnt.ParseCollection(system(k.name))
				if err != nil {
					b.Fatal(err)
				}
				font, err := fonts.Font(0)
				if err != nil {
					b.Fatal(err)
				}
				var buf sfnt.Buffer
				var z vector.Rasterizer
				mask := image.NewAlpha(image.Rect(0, 0, c.width, c.height))
				up, em := float32(c.baseline), fixed.Int26_6(float64(c.baseline)*64/square)
				at := func(p fixed.Point26_6) (x, y float32) { return float32(p.X) / 64, float32(p.Y)/64 + up }
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					index, _ := font.GlyphIndex(&buf, ideograph(i))
					outline, _ := font.LoadGlyph(&buf, index, em, nil)
					z.Reset(c.width, c.height)
					z.DrawOp = draw.Src
					for i := range outline {
						ax, ay := at(outline[i].Args[0])
						switch outline[i].Op {
						case sfnt.SegmentOpMoveTo:
							z.MoveTo(ax, ay)
						case sfnt.SegmentOpLineTo:
							z.LineTo(ax, ay)
						case sfnt.SegmentOpQuadTo:
							bx, by := at(outline[i].Args[1])
							z.QuadTo(ax, ay, bx, by)
						case sfnt.SegmentOpCubeTo:
							bx, by := at(outline[i].Args[1])
							cx, cy := at(outline[i].Args[2])
							z.CubeTo(ax, ay, bx, by, cx, cy)
						}
					}
					z.Draw(mask, mask.Rect, image.Opaque, image.Point{})
				}
			})
		}
	}
}

// A rune the face draws has its glyph loaded, and one it has none for is only looked up
func BenchmarkHas(b *testing.B) {
	for _, k := range kinds {
		for name, rune := range map[string]func(i int) rune{"drawn": ideograph, "lacked": func(i int) rune { return '\u1200' + rune(i%300) }} {
			b.Run(k.kind+"/"+name, func(b *testing.B) {
				face := ofSystem(b, k.name, 0)
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					face.Has(rune(i))
				}
			})
		}
	}
}

func BenchmarkOpen(b *testing.B) {
	for _, k := range kinds {
		b.Run(k.kind, func(b *testing.B) {
			ofSystem(b, k.name, 0)
			file := system(k.name)
			b.ReportAllocs()
			for b.Loop() {
				Open(file, 0)
			}
		})
	}
}

// Ten faces in the first file, and one in the other
func BenchmarkNamesAndRunes(b *testing.B) {
	for _, k := range kinds {
		for name, call := range map[string]func(file []byte){"Names": func(file []byte) { Names(file) }, "Runes": func(file []byte) { Runes(file) }} {
			b.Run(k.kind+"/"+name, func(b *testing.B) {
				ofSystem(b, k.name, 0)
				file := system(k.name)
				b.ReportAllocs()
				for b.Loop() {
					call(file)
				}
			})
		}
	}
}
