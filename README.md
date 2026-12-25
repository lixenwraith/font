# font

Reads a TrueType or OpenType face from a file's bytes at run time and draws a cell's
runes with it: how much of each pixel of the cell they cover, a byte a pixel, for the
renderer of a grid of cells. It was made for
[lixenwraith/terminal](https://github.com/lixenwraith/terminal), whose windows draw
with a face baked into the program: a face of a file's is for what that one lacks, a
wide rune first of all.

## Status

Both calls draw, by `golang.org/x/image`: its `font/sfnt` reads the file, and its `vector`
fills the outlines, with no hinting.
[doc/todo.md](doc/todo.md) has what is not drawn.

## Install

```
go get github.com/lixenwraith/font
```

Go 1.27.4 or newer. It brings `golang.org/x/image`, the engine, and `golang.org/x/text`, by
which a letter and its mark are known for one rune. A program is 450 KiB larger for it,
stripped.

## Use

```go
face, err := font.Open(file, 2) // face 2 of a collection's bytes, counted from 0
mask := make([]byte, 24*24)     // a wide rune's cell, two columns of 12 by 24 pixels
drawn := face.Cover(mask, []rune{'字'}, 24, 24, 19)
```

- `Open` takes the bytes of a `.ttf` or an `.otf`, whose one face is 0, or of a
  collection, `.ttc` or `.otc`: Noto Sans CJK is one of ten faces, which draw a
  character as each region writes it. A number the file has no face for is refused, never
  taken as the first. The face reads its glyphs from the bytes as they are asked for, so
  they may be a mapped file's and are left as they are.
- `Cover` lays out all the runes of one cell together, a base and its marks. Each byte
  is a pixel's share, 255 for all of it, rows top first. Letters stand on the line under
  the first `baseline` rows, here 19, so a face lines up with another beside it, and
  what would pass the cell is drawn smaller. It is false, and the mask as it was, where
  the face does not draw them all. Any goroutine may call it, several at once, and one
  waits for another's glyph.
- An em is `baseline/0.88` pixels, at which an ideograph's square ends at the cell's top: 21.6
  here. A glyph wider than the cell by its advance is drawn at the size that fits, so a
  face of one width is as large in a column as the font it stands beside.
- Runes that Unicode has one for are drawn as that where the face has it: é, が, or 한 from
  its three letters. Else a mark stands where the font's `GPOS` table has it, and in a font
  with no place for it over the letter's middle, clear of a tall one and of other marks.
- A selector or a joiner shows nothing, and is no reason to refuse. What a font joins or
  moves by its `GSUB` table is refused: an emoji made of two, an Indic vowel sign.
- A glyph that is a picture in colors is drawn in one where the font has an outline for it,
  and refused where it has none, as is a rune whose glyph is empty and is no space: another
  face may have it. A variable font is drawn in its default style.

A `*font.Face` is what terminal's `glyph.Font` takes in its `Fallback`, with neither
module importing the other:

```go
cells := atlas.HackFamily()
cells.Fallback = []glyph.Face{face} // before a window is opened with it
```

## A file made to harm

A font file may be made to harm: in x/image alone 832 bytes of glyphs made of glyphs take
all the memory there is. Whatever the bytes, `Open` gives a face or an error, `Cover`
returns, neither panics, and neither reads or writes past what it was handed.

- `Open` reads no more of a file than its length and a megabyte, and allocates no more than
  8 MB and eight times the length. The worst file made for it took 6 ms and 10 ns a byte.
- `Cover` has x/image make no more than 32,768 points and curves for a cell. The dearest
  glyph of the 18 million in those packages counts 22,689. The worst made for it took 7 ms
  in a cell of 24 by 24, 12 the first time, and 5 MB, and a cell of `n` pixels `5n` bytes more.

## License

See `LICENSE`.
