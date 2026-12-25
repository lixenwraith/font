package font

import (
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// The lookups of GPOS that have a mark stand on a letter, and on another mark; the last kind
// is one of the others elsewhere in the table
const (
	markToBase = 4
	markToMark = 6
	extension  = 9
)

// attach finds the first point GPOS has a mark stand at on the glyph under it, and returns
// how far right of and above that glyph's origin the mark's is then. It reads every lookup of
// its kind, whichever script it is for.
func (f *Face) attach(kind int, mark, under sfnt.GlyphIndex) (x, y fixed.Int26_6, ok bool) {
	lookups := after(f.file.marks, u16(f.file.marks, 8))
	for i := range u16(lookups, 0) {
		if f.file.left--; f.file.left < 0 {
			break
		}
		lookup := after(lookups, u16(lookups, 2+2*i))
		for j := range u16(lookup, 4) {
			if f.file.left--; f.file.left < 0 {
				break
			}
			t, is := after(lookup, u16(lookup, 6+2*j)), u16(lookup, 0)
			if is == extension {
				t, is = after(t, u32(t, 4)), u16(t, 2)
			}
			if is != kind {
				break
			}
			m, marked := covered(after(t, u16(t, 2)), int(mark))
			if !marked {
				continue
			}
			b, based := covered(after(t, u16(t, 4)), int(under))
			if !based {
				continue
			}
			marks, bases := after(t, u16(t, 8)), after(t, u16(t, 10))
			class := u16(marks, 2+4*m)
			to := u16(bases, 2+2*(b*u16(t, 6)+class))
			if to == 0 {
				continue
			}
			on, by := after(bases, to), after(marks, u16(marks, 4+4*m))
			return s16(on, 2) - s16(by, 2), s16(on, 4) - s16(by, 4), true
		}
	}
	return 0, 0, false
}

func s16(b []byte, i int) fixed.Int26_6 { return fixed.Int26_6(int16(u16(b, i))) }

// covered is a glyph's place in one of GPOS's lists of glyphs, which holds them or ranges of them
func covered(list []byte, glyph int) (int, bool) {
	ranges := u16(list, 0) == 2
	for from, to := 0, u16(list, 2); from < to; {
		i := (from + to) / 2
		first := u16(list, 4+2*i)
		last := first
		if ranges {
			first, last = u16(list, 4+6*i), u16(list, 6+6*i)
		}
		switch {
		case glyph < first:
			to = i
		case glyph > last:
			from = i + 1
		case ranges:
			return u16(list, 8+6*i) + glyph - first, true
		default:
			return i, true
		}
	}
	return 0, false
}
