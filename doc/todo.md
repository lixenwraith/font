# TODO

Each item states what is owed and the smallest thing that would close it. Delete
an item when it lands; this file is not a changelog.

Priorities: P1 is wanted next, P2 is convenient follow-up, P3 is an idea.

## The engine

- Priority: P1
- Affected files: `font.go`, `go.mod`, `README.md`, `AGENTS.md`

`Open` refuses every file. Closes with `golang.org/x/image` behind the two calls, its
`font/sfnt` reading the file and its `vector` filling the outlines. It requires
`golang.org/x/text` and `golang.org/x/sys`, which `go.mod` then names too. `Has`,
whether a face draws a rune, and `Metrics`, the cell it asks for at a height, come with
it where something calls them. So does what finds a face by its family's name, for
alterm's `fallback_fonts` to take one in a path's place: a name survives the update of a
font that renumbers its file's faces.

A number the file has no face for is refused, never taken as the first, and the error
says it and how many there are: x/image's own, `sfnt: not found`, reads as if the file
were missing.

`Cover` is to allocate nothing: terminal's `glyph` asks a face at each draw of a cell,
until it keeps what the face covered, once a rune, a size and a style and within a bound.
Its `Texture` takes no face's glyph either, so a GPU's window and a phone's view draw
U+FFFD whatever this module draws. Its own item owes both.

## What x/image refuses or cannot draw

- Priority: P1, with the engine
- Affected files: `font.go`

Found of its v0.49.0 over the fonts of a Linux desktop:

- A file with a table off a four-byte boundary is refused: each face of WenQuanYi Zen
  Hei (`wqy-zenhei.ttc`) is, and FreeType opens all three.
- A broken file may panic: nil bytes do, and so does one byte changed in the kerning
  (`GPOS`) of Noto Sans Hebrew. `Open` recovers, and says the file is broken.
- A file made to harm is not held off, as x/image says of itself: 828 bytes of glyphs
  made of glyphs take over a second and 370 MB to draw one.
- A variable font is drawn in its default style alone, and one whose outlines are `CFF2`
  is refused: x/image reads neither that table nor the styles'.
- A glyph in colors may have no outline to draw. Each picture of Noto Color Emoji (`CBDT`)
  is an error. One that a `COLR`, `sbix` or `SVG` table draws, of which x/image reads
  none, is no error: it loads as the outline its font has in one color, as Bungee Spice's
  do, or as an empty one, as Twemoji's do and a space's does, and that table's own list of
  glyphs tells the last two apart.
- A mark is not placed on its base: of `GPOS` the kerning alone is read, and `GSUB` not
  at all. Most faces draw a mark over the letter before it by its own outline; Noto
  Sans Mono and Noto Sans Hebrew leave its place to `GPOS`, and a mark of DejaVu Sans
  Mono has a letter's width of its own.

Closes with each drawn, or refused by `Open` or by `Cover`, and a test that says which.

## A glyph in colors is drawn by no face

- Priority: P3
- Affected files: `font.go`, terminal's `glyph/`

An emoji's glyph is pixels and not a mask. Closes with a second interface, which `glyph`
finds by assertion on a face, and no change to `Cover`.
