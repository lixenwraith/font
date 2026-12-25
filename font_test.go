package font

import (
	"bytes"
	"image"
	"image/draw"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"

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

// everyFace is Go's faces, and those of the system's that the tests know of
func everyFace(t testing.TB) (all []*Face) {
	files := slices.Clone(goFonts)
	for _, name := range [...]string{"NotoSansCJK-Regular.ttc", "DroidSansFallbackFull.ttf", "DejaVuSansMono.ttf", "FreeSerif.ttf"} {
		if file := system(name); file != nil {
			files = append(files, file)
			t.Log("with the system's", name)
		}
	}
	for _, file := range files {
		all = append(all, open(t, file, 0))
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
					if got := cells[i%len(cells)].draw(face, rune('!'+i)); !bytes.Equal(got, want[i]) {
						t.Errorf("%c is drawn otherwise beside others", '!'+i)
					}
				}
			})
		}
		all.Wait()
	}
}

func TestCoverAllocatesNothing(t *testing.T) {
	mask, c := make([]byte, 24*24), cells[5]
	face := open(t, goregular.TTF, 0)
	for _, runes := range [][]rune{[]rune("H"), []rune("e\u0301"), []rune("\u4e00"), []rune("H\ufe0f")} {
		if n := testing.AllocsPerRun(100, func() { face.Cover(mask, runes, c.width, c.height, c.baseline) }); n > 0 {
			t.Errorf("%+q allocates %v times", string(runes), n)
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
	if face.Cover(mask, nil, 24, 24, 19) || (*Face)(nil).Cover(mask, []rune{'x'}, 24, 24, 19) {
		t.Error("no runes are drawn, or no face draws")
	}
	if slices.ContainsFunc(mask, func(share byte) bool { return share > 0 }) {
		t.Error("the mask is written")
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

// In a face that places no mark one stands over the letter's middle, clear of a tall one and of
// a mark that is there, wherever the font has its origin
func TestAMarkWithNoPlaceStandsClearOverItsLetter(t *testing.T) {
	low, tall := block(200, 0, 800, 1000), block(200, 0, 800, 1500)
	for name, mark := range map[string][]byte{"start": block(400, 1100, 600, 1300), "middle": block(-100, 1100, 100, 1300), "end": block(-600, 1100, -400, 1300)} {
		face := open(t, join(outlined("xH\u0301\u0338", []int{0, 1000, 1000, 0, 0}, nil, low, tall, mark, mark), 0), 0)
		for runes, clear := range map[string]fixed.Int26_6{"x\u0301": 0, "H\u0301": 1, "x\u0301\u0301": 1, "x\u0338": 0} {
			face.lay([]rune(runes))
			last := face.glyphs[len(face.glyphs)-1]
			under := face.glyphs[len(face.glyphs)-2]
			if middle := last.x + last.middle(); middle != 500 {
				t.Errorf("%+q, from the letter's %s: the mark is over %d, and the letter's middle 500", runes, name, middle)
			}
			if gap := under.y + under.ink.Min.Y - last.y - last.ink.Max.Y; gap < 2048/16*clear {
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
