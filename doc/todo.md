# TODO

Each item states what is owed and the smallest thing that would close it. Delete
an item when it lands; this file is not a changelog.

Priorities: P1 is wanted next, P2 is convenient follow-up, P3 is an idea.

## What x/image refuses or cannot draw

- Priority: P1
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
