# font

Reads a TrueType or OpenType face from a file's bytes at run time and draws a cell's
runes with it: how much of each pixel of the cell they cover, a byte a pixel, for the
renderer of a grid of cells. It was made for
[lixenwraith/terminal](https://github.com/lixenwraith/terminal), whose windows draw
with a face baked into the program: a face of a file's is for what that one lacks, a
wide rune first of all.

## Status

The calls are here and their engine is not: `Open` refuses every file, with an error
that says so. The engine will be `golang.org/x/image`'s, behind these calls;
[doc/todo.md](doc/todo.md) has what it owes.

## Install

```
go get github.com/lixenwraith/font
```

Go 1.27.4 or newer. Standard library only, until the engine.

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
  the face does not draw them all. Any goroutine may call it, several at once.

A `*font.Face` is what terminal's `glyph.Font` takes in its `Fallback`, with neither
module importing the other:

```go
cells := atlas.HackFamily()
cells.Fallback = []glyph.Face{face} // before a window is opened with it
```

## License

See `LICENSE`.
