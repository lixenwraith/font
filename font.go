// Package font reads a TrueType or OpenType face from a file's bytes at run time and
// draws a cell's runes with it, for the renderer of a grid of cells.
package font

import (
	"errors"
	"image"
	"image/draw"
	"math"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
	"golang.org/x/text/unicode/norm"
)

// Face is one face of a font file. Any goroutine may call it, several at once.
type Face struct {
	mu   sync.Mutex // held through a call, which draws in what follows
	file *reader
	font *sfnt.Font
	unit fixed.Int26_6 // the size at which sfnt has outlines in the font's own units

	buf     sfnt.Buffer
	glyphs  []glyph
	outline sfnt.Segments       // of all of them, y down from where the first stands on the line
	ink     fixed.Rectangle26_6 // the outline's
	runes   []rune
	text    []byte
	norm    norm.Iter
	raster  vector.Rasterizer
	shares  image.Alpha
}

// glyph is one laid out: where it stands, and from there its ink and how far on the next one does
type glyph struct {
	index         sfnt.GlyphIndex
	x, y, advance fixed.Int26_6
	ink           fixed.Rectangle26_6
}

// Open reads a face from the bytes of a font file: face index of a collection (.ttc,
// .otc), counted from 0, or 0 of a file of one. It refuses an index the file has no face
// for, naming it and how many there are, and a file it can draw nothing of, a broken one
// or one whose glyphs are all pictures in colors. The face reads its glyphs from file, so
// the caller leaves it as it is.
func Open(file []byte, index int) (face *Face, err error) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true)) // a mapped file may be cut short
	defer func() {
		if recover() != nil { // sfnt does not claim to stand up to a file made to harm
			face, err = nil, errBroken
		}
	}()
	r, err := newReader(file, index)
	if err != nil {
		return nil, err
	}
	f := &Face{file: r}
	if f.font, err = sfnt.ParseReaderAt(r); err != nil {
		_, why, _ := strings.Cut(err.Error(), ": ")
		return nil, errors.New("font: " + why)
	}
	f.unit = fixed.Int26_6(f.font.UnitsPerEm())
	r.dicts = r.cff && cid(r.tables[0].bytes)
	r.left = most
	for c := '!'; c <= unicode.MaxRune && r.left >= 0; c++ {
		if _, ok := f.lay([]rune{c}); ok && !f.ink.Empty() {
			return f, nil
		}
	}
	if r.left < 0 && !r.colors { // a font may start with a thousand runes it has nothing for
		return f, nil
	}
	return nil, r.nothing()
}

// Cover lays a cell's runes out together, a base and its marks, and writes over whatever
// mask held how much of each pixel they cover, from 0 to 255 by lifted, a byte a pixel in rows
// of width, the top one first; a wide rune's width is its two columns. Letters stand on the line
// under the first baseline rows, and what would pass the cell is drawn smaller. It reports
// whether the face draws them all, mask left as it was where not, and keeps neither slice.
func (f *Face) Cover(mask []byte, runes []rune, width, height, baseline int) (drawn bool) {
	if width < 1 || height < 1 || width > len(mask)/height || baseline < 1 || baseline > height {
		return false
	}
	return f.alone(func() bool {
		advance, ok := f.lay(runes)
		if ok {
			f.fill(width, height, baseline, advance)
			for i, share := range f.shares.Pix {
				mask[i] = lifted[share]
			}
		}
		return ok
	})
}

// lifted is what a pixel is given for the share of it that is covered. The thin strokes of an ideograph
// lie where they fall, over parts of pixels, and are gray beside letters whose strokes fill whole ones.
var lifted = func() (to [256]byte) {
	for share := range to {
		to[share] = byte(math.Round(255 * math.Pow(float64(share)/255, 1/1.5)))
	}
	return to
}()

// Has reports whether Cover draws r by itself, in any cell: not where the face has no glyph for
// it, or an empty one, or one it cannot draw. It loads the glyph to know, which is half of what
// Cover does, and allocates nothing.
func (f *Face) Has(r rune) bool {
	return f.alone(func() bool {
		_, ok := f.lay([]rune{r})
		return ok
	})
}

// alone has draw run while no other call does, within what a cell may take, and is false where the
// file has it panic
func (f *Face) alone(draw func() bool) (drawn bool) {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if recover() != nil {
			drawn = false
		}
	}()
	f.file.left = most
	return draw()
}

// lay sets the glyphs of runes out in the outline, and returns how far they go on and whether
// the face has them all. Past the first a rune is a mark, or a letter that has no cell of its
// own, as Thai's am, laid beside it. What takes GSUB to join or to put in its place is refused,
// as two emoji are, and an Indic vowel sign that goes beside its letter.
func (f *Face) lay(runes []rune) (advance fixed.Int26_6, ok bool) {
	f.glyphs, f.outline, f.ink = f.glyphs[:0], f.outline[:0], fixed.Rectangle26_6{}
	if len(runes) > 1 {
		runes = f.joined(runes)
	}
	letter := 0
	for i, r := range runes {
		index, err := f.font.GlyphIndex(&f.buf, r)
		if err != nil || index == 0 {
			return 0, false
		}
		g := glyph{index: index}
		if g.advance, err = f.font.GlyphAdvance(&f.buf, index, f.unit, 0); err != nil {
			return 0, false
		}
		segments, err := f.load(index)
		if err != nil {
			return 0, false
		}
		if g.ink = segments.Bounds(); f.none(g.ink) && !blank(r) {
			return 0, false // a picture in colors, or a rune the font only says it has
		}
		switch {
		case i > 0 && unicode.In(r, unicode.Mn, unicode.Me):
			f.stand(&g, r, letter)
		case i == 0 || unicode.IsLetter(r):
			g.x, letter = advance, i
			advance += g.advance
		default:
			return 0, false
		}
		f.glyphs = append(f.glyphs, g)
		at, off := len(f.outline), fixed.Point26_6{X: g.x, Y: g.y}
		f.outline = append(f.outline, segments...)
		if !g.ink.Empty() {
			f.ink = f.ink.Union(g.ink.Add(off))
		}
		if i > 0 {
			for j := range f.outline[at:] {
				args := &f.outline[at+j].Args
				for k := range args {
					args[k] = args[k].Add(off)
				}
			}
		}
	}
	return advance, len(runes) > 0
}

// none is whether a glyph's outline stands for none: an empty one, or a speck of a few units, as
// fonts have for a rune they do not draw. Of 6,624 faces nearly every speck is within a 45th of
// an em, and the least dot is a 43rd.
func (f *Face) none(ink fixed.Rectangle26_6) bool {
	return ink.Empty() || max(ink.Max.X-ink.Min.X, ink.Max.Y-ink.Min.Y) <= f.unit/45
}

// load is a glyph's outline. A CFF font draws one by a program, whose subroutines may call
// each other ten deep and as often as they like, and sfnt counts neither its segments nor its
// time. A byte that sfnt looks at makes one segment at most: only where those bytes are too
// many, as with a thousand calls, is the glyph loaded again and the segments counted.
func (f *Face) load(index sfnt.GlyphIndex) (sfnt.Segments, error) {
	left := f.file.left
	f.file.charstring = charstring{loading: true, glyph: int(index)}
	segments, err := f.font.LoadGlyph(&f.buf, index, f.unit, nil)
	if err == errMost && f.file.cff {
		f.file.left = left
		f.file.charstring = charstring{loading: true, glyph: int(index), exact: true}
		segments, err = f.font.LoadGlyph(&f.buf, index, f.unit, nil)
	}
	f.file.loading = false
	return segments, err
}

// joined is runes less those that show nothing, and those that Unicode has one rune for as
// that, where the face draws it: a letter and its mark, or a syllable of Hangul's letters
func (f *Face) joined(runes []rune) []rune {
	f.runes, f.text = f.runes[:0], f.text[:0]
	for _, r := range runes {
		if !hidden(r) {
			f.runes, f.text = append(f.runes, r), utf8.AppendRune(f.text, r)
		}
	}
	apart := len(f.runes)
	f.norm.Init(norm.NFC, f.text)
	for !f.norm.Done() {
		for text := f.norm.Next(); len(text) > 0; {
			r, n := utf8.DecodeRune(text)
			if index, err := f.font.GlyphIndex(&f.buf, r); err != nil || index == 0 {
				return f.runes[:apart]
			}
			f.runes, text = append(f.runes, r), text[n:]
		}
	}
	return f.runes[apart:]
}

// hidden is whether r shows nothing itself: a joiner, or how the rune before it is to look
func hidden(r rune) bool {
	return unicode.In(r, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}

// blank is whether a glyph of nothing draws r
func blank(r rune) bool { return unicode.Is(unicode.Zs, r) || r == '\u2800' || hidden(r) }

// stand places a mark on the letter before it, or on another mark of that letter's, where GPOS
// has it. In a face with no place for the two, one that goes above, below, through or around a
// letter is centered on it, clear of what is there, and one with a side of its own is where its
// outline has it: from the letter's end where its ink is left of its origin, its start where right.
func (f *Face) stand(g *glyph, r rune, letter int) {
	for i := len(f.glyphs) - 1; i >= letter; i-- {
		kind := markToMark
		if i == letter {
			kind = markToBase
		}
		if x, y, ok := f.attach(kind, g.index, f.glyphs[i].index); ok {
			g.x, g.y = f.glyphs[i].x+x, f.glyphs[i].y-y
			return
		}
	}
	const overlay, below, above = 1, 220, 230 // Unicode's combining classes
	f.text = utf8.AppendRune(f.text[:0], r)
	class := norm.NFC.Properties(f.text).CCC()
	on, over := f.glyphs[letter], fixed.Int26_6(0)
	switch middle, wide := g.middle(), g.ink.Max.X-g.ink.Min.X; {
	case class == overlay || class == below || class == above || unicode.Is(unicode.Me, r):
		over = on.middle() - middle
	case g.advance > 0:
		over = (on.advance - g.advance) / 2
	case middle > wide/4:
	case middle < -wide/4 || class < 10: // a vowel sign on both sides hangs from the letter's end
		over = on.advance
	default:
		over = on.advance / 2
	}
	g.x = on.x + over
	switch gap := f.unit / 16; class {
	case above:
		g.y = min(0, f.ink.Min.Y-gap-g.ink.Max.Y)
	case below:
		g.y = max(0, f.ink.Max.Y+gap-g.ink.Min.Y)
	}
}

// middle is that of the glyph's ink, or of a space's advance
func (g *glyph) middle() fixed.Int26_6 {
	if g.ink.Empty() {
		return g.advance / 2
	}
	return (g.ink.Min.X + g.ink.Max.X) / 2
}

// square is how much of an em an ideograph has above the line
const square = 0.88

// fill draws the outline in shares, at the size at which an ideograph fills the rows above the
// line or the smaller one at which the advance and the ink are within the cell
func (f *Face) fill(width, height, baseline int, advance fixed.Int26_6) {
	n := width * height
	f.shares = image.Alpha{Pix: slices.Grow(f.shares.Pix[:0], n)[:n], Stride: width, Rect: image.Rect(0, 0, width, height)}
	ink := f.ink
	if ink.Empty() {
		clear(f.shares.Pix)
		return
	}
	left, right, top, foot := float64(ink.Min.X), float64(ink.Max.X), -float64(ink.Min.Y), float64(ink.Max.Y)
	wide, up, down := float64(width), float64(baseline), float64(height-baseline)
	scale := min(up/(square*float64(f.unit)), wide/float64(advance), wide/(right-left))
	if top > 0 {
		scale = min(scale, up/top)
	}
	if foot > 0 {
		scale = min(scale, down/foot)
	}
	x := (wide - float64(advance)*scale) / 2
	if advance == 0 {
		x = (wide - (left+right)*scale) / 2
	}
	x = max(min(x, wide-right*scale), -left*scale)

	z, s, dx, dy := &f.raster, float32(scale), float32(x), float32(up)
	z.Reset(width, height)
	z.DrawOp = draw.Src
	for i := range f.outline {
		a := &f.outline[i].Args
		x0, y0 := float32(a[0].X)*s+dx, float32(a[0].Y)*s+dy
		switch f.outline[i].Op {
		case sfnt.SegmentOpMoveTo:
			z.MoveTo(x0, y0)
		case sfnt.SegmentOpLineTo:
			z.LineTo(x0, y0)
		case sfnt.SegmentOpQuadTo:
			z.QuadTo(x0, y0, float32(a[1].X)*s+dx, float32(a[1].Y)*s+dy)
		case sfnt.SegmentOpCubeTo:
			z.CubeTo(x0, y0, float32(a[1].X)*s+dx, float32(a[1].Y)*s+dy,
				float32(a[2].X)*s+dx, float32(a[2].Y)*s+dy)
		}
	}
	z.Draw(&f.shares, f.shares.Rect, image.Opaque, image.Point{})
}
