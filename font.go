// Package font reads a TrueType or OpenType face from a file's bytes at run time and
// draws a cell's runes with it, for the renderer of a grid of cells. Its engine is not
// built: Open refuses every file, and doc/todo.md has what is owed.
package font

import "errors"

// Face is one face of a font file. Any goroutine may call it, several at once.
type Face struct{}

// Open reads a face from the bytes of a font file: face index of a collection (.ttc,
// .otc), counted from 0, or 0 of a file of one. It refuses an index the file has no face
// for, naming it and how many there are, and a file it can draw nothing of, a broken one
// or one whose glyphs are all pictures in colors. The face reads its glyphs from file, so
// the caller leaves it as it is.
func Open(file []byte, index int) (*Face, error) {
	return nil, errors.New("font: the engine is not built yet")
}

// Cover lays a cell's runes out together, a base and its marks, and writes over whatever
// mask held how much of each pixel they cover, 0 to 255, a byte a pixel in rows of width,
// the top one first; a wide rune's width is its two columns. Letters stand on the line
// under the first baseline rows, and what would pass the cell is drawn smaller. It reports
// whether the face draws them all, mask left as it was where not, and keeps neither slice.
func (f *Face) Cover(mask []byte, runes []rune, width, height, baseline int) bool { return false }
