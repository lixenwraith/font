# Agent notes

What earlier agents learned that neither `AGENTS.md` nor the docs state: traps and
techniques, a bullet each. Delete a note the code has since made impossible.

## x/image, v0.49.0

- `sfnt` refuses good files through an `io.ReaderAt` where it is shown their `GPOS`: it reads the
  kerning over a buffer it has written since. Shown neither that nor `kern`, as `reader.go` has it,
  it loads every one of 17.97 million glyphs as it does from the bytes.
- It panics of a font's kerning and of nil bytes, and with neither shown to it of nothing found:
  eleven million fuzzed files, with the recovers taken out, found no other.
- Alone it takes all of a machine's memory for one glyph of an 832-byte file: try a harmful one in
  it under `ulimit -v`, and a few levels deep.
- `reader.run` is in step with its charstrings where each return is a look at the byte after the
  call, to the caller's end. Checked so over 6.8 million glyphs: do it again for a new version.
- It has neither `OS/2`, `post` nor `name` of the file's: read those from the bytes, as `names.go`
  does. Every DejaVu's `OS/2` is below version 2, with no cap height: take the H's top from its
  outline.
- It links x/text's `encoding/charmap` whole, called or not: 86 KiB of the 390 that alterm grows
  by, stripped, where `unicode/norm` is 102.
- `post` says that FreeMono's letters are not of one width, and they are: compare the advances.

## Trying fonts

- `fc-scan --format '%{index} %{fullname[0]}\n' FILE` lists a collection's faces by the
  number `Open` takes, and a variable font's styles from 65536 up, which are no faces.
- With `%{family}`, `%{style}` and `%{slant}` it is what `Names` is to agree with, as it does over
  6,636 faces, but for control characters, which `Names` leaves out, and for names in a Mac encoding
  other than Roman, which `fc-scan` reads as Unicode's. The slant of 25, B612 Mono's among them, is
  not in `OS/2`, and is known by the style's name.
- `apt-get download` and `dpkg-deb -x` bring a package's fonts to try with nothing
  installed. All 534 `fonts-` packages of Ubuntu 24.04 are 4.6 GB, and a test that opens every
  face of them takes four seconds, one that loads every glyph two minutes.
- The files that found a bound too low: STIX, whose glyph of 1,130 segments looks at a million
  bytes; TT2020 Style G, 8,869 points; Harmattan, 1,699 lookups in its `GPOS`; SetoFont's
  extension, a thousand empty glyphs ahead of the first it draws.
- A scratch test sees the package's insides with no file of its own in the tree by `go test
  -overlay`, a JSON file that places it there, and so does a copy of `font.go` whose recovers
  panic, for a fuzzer to find what they hide.
- `hb-shape --no-glyph-names --no-clusters --features=-kern`, of `libharfbuzz-bin` and in a UTF-8
  locale, says where HarfBuzz has a mark: `Face.stand` is to agree wherever `GPOS` has a place, as
  it does over 1,100 pairs of seven Noto fonts. Where none is, HarfBuzz leaves it past the letter.
- The fuzzer minimizes a find of 150 KB for a minute, all of its workers idle:
  `-fuzzminimizetime=1x`.
- A file whose list of runes has none that it draws takes `Open` 30 ms, which looks at all of Unicode for
  one: a seed of the fuzz target altered byte by byte is one that draws its first letter.

## Font files of a system

- A page of a mapped file that the disk has yet to bring stops the thread that touches it, and a
  collection of garbage, with every goroutine, waits for that: 188 ms once, over 1,800 cold files, where
  reads by calls held no goroutine for 4. So `system` searches by `ReadAt`, and `Later` reads a file
  through ahead of its first glyph.
- Four threads that map and unmap thousands of files wait for each other: 93 ms where one takes 55,
  and 29 by reads.
- `system`'s tests run under Wine: `GOOS=windows go test -c -o s.exe ./system`, and `wine s.exe` with a
  `WINEPREFIX` that `wineboot -i` made and `/run/user/<uid>` there, without which Ubuntu's Wine aborts.
- A locked directory stops no root: the tests are run as another user too, by `go test -c` and `setpriv
  --reuid=65534 --regid=65534 --clear-groups`, in a directory that user may write.
