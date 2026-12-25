# TODO

Each item states what is owed and the smallest thing that would close it. Delete
an item when it lands; this file is not a changelog.

Priorities: P1 is wanted next, P2 is convenient follow-up, P3 is an idea.

## A file made to harm is not held off

- Priority: P1
- Affected files: `reader.go`

x/image bounds neither the points of a glyph nor the time it takes: 828 bytes of glyphs made of
glyphs take over a second and 370 MB to draw one. Closes with a bound on both for each call.

## A CFF glyph drawn with flex is refused

- Priority: P3
- Affected files: `reader.go`

`flex` and `flex1`, by which a CFF font draws a shallow curve, are the two of its operators
that x/image v0.49.0 has not: 4,250 glyphs of 76 faces in Ubuntu 24.04's packages, and more
than half of TeX Gyre Pagella's. Closes with x/image having them, or with `reader` handing
it the two curves each stands for.

## What a font joins or moves by GSUB is refused

- Priority: P3
- Affected files: `font.go`, `marks.go`

An emoji made of several is its first one, and an Indic letter with a vowel sign that takes room
of its own the letter alone, as a terminal shows what no face has whole. Closes with the
ligatures of `GSUB` read as `marks.go` reads `GPOS`, and the scripts whose signs change sides
drawn in their order, or with those left to a font that needs neither.

## A glyph in colors is drawn by no face

- Priority: P3
- Affected files: `font.go`, terminal's `glyph/`

An emoji's glyph is pixels and not a mask. Closes with a second interface, which `glyph`
finds by assertion on a face, and no change to `Cover`.
