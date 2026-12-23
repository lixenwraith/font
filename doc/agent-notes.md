# Agent notes

What earlier agents learned that neither `AGENTS.md` nor the docs state: traps and
techniques, a bullet each. Delete a note the code has since made impossible.

## x/image, v0.49.0

- `vector`'s `Draw` writes nothing, and says nothing, into a mask a byte short of its
  box: cut the caller's to `mask[:width*height]` first.
- `sfnt` takes an `io.ReaderAt` too, and refuses good files through it (Noto Sans's
  regular, with `EOF`): parse the bytes.
- A glyph may have ink and no advance (Symbola's U+1D11E): centered by its advance, half
  of it lies left of the cell.
- `sfnt`'s `Metrics` has the cap and x heights of every DejaVu below 0, as of any face
  whose `OS/2` table is below version 2: take the H's top from `GlyphBounds`.
- `PostTable().IsFixedPitch` is false for FreeMono, whose letters are all of one width:
  compare the advances.
- `sfnt.Parse` takes no face's number, so a file of one opened by it drops the number
  asked for: `ParseCollection` reads both kinds, and its `Font` refuses one past the last.
- `fc-scan --format '%{index} %{fullname[0]}\n' FILE` lists a collection's faces by the
  number `Open` takes, and a variable font's styles from 65536 up, which are no faces.
- `apt-get download` and `dpkg-deb -x` bring a package's fonts to try with nothing
  installed.
- A parser's panic is found by setting each of a table's first bytes to every value in
  turn: a minute over `GPOS` finds the ones a font read whole never meets.
