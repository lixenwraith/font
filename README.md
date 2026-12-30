# font

Reads a TrueType or OpenType face from a file's bytes at run time and draws a cell's
runes with it: how much of each pixel of the cell they cover, a byte a pixel, for the
renderer of a grid of cells. It was made for
[lixenwraith/terminal](https://github.com/lixenwraith/terminal), whose windows draw
with a face baked into the program: a face of a file's is for what that one lacks, a
wide rune first of all.

## Status

It draws by `golang.org/x/image`, whose `font/sfnt` reads the file and whose `vector` fills
the outlines, with no hinting. Of the 6,641 faces in Ubuntu 24.04's font packages 6,624
open, and the rest are bitmaps or pictures in colors alone, or broken.
[Fonts tried](#fonts-tried) has what each kind draws, and [doc/todo.md](doc/todo.md) what
none does.

## Install

```
go get github.com/lixenwraith/font
```

Go 1.27.4 or newer. It brings `golang.org/x/image`, the engine, and `golang.org/x/text`, by
which a letter and its mark are known for one rune. A program is 460 KiB larger for it,
stripped.

## Use

```go
names, err := font.Names(file)  // what each face is called, by the number Open takes
runes, err := font.Runes(file)  // and what runes it has, in ranges
face, err := font.Open(file, 2) // face 2 of a collection's bytes, counted from 0
mask := make([]byte, 24*24)     // a wide rune's cell, two columns of 12 by 24 pixels
drawn := face.Cover(mask, []rune{'字'}, 24, 24, 19)
```

- `Open` takes the bytes of a `.ttf` or an `.otf`, whose one face is 0, or of a
  collection, `.ttc` or `.otc`: Noto Sans CJK is one of ten faces, which draw a
  character as each region writes it. A number the file has no face for is refused, never
  taken as the first. The face reads its glyphs from the bytes as they are asked for, so
  they are left as they are, and best a mapped file's: Noto Sans CJK's 19 MB are open in 1 ms
  so, and in 8 read whole.
- `Names` says what a file calls each of its faces: its families, its style, its weight and
  whether it is italic, and how wide. To find a face by its name look for that in each `Family`, whose first
  is in English the one all weights share, "JetBrains Mono" for its Light too; the one that a
  weight has to itself is behind it, and so are those in other languages. It says too whether the
  letters are of one width and without serifs, and whether there are outlines, or pictures in
  colors. No face is opened, so one that `Open` refuses is named as well.
- `Runes` says what runes a face has a glyph for, by which one is found among many: it may still be
  an empty one, which `Has` tells once the face is open.
- `Cover` lays out all the runes of one cell together, a base and its marks. Each byte
  is a pixel's share, 255 for all of it and 161 for half, rows top first: what a glyph covers
  in part is lifted by the power of 1/1.5, for an ideograph's thin strokes, which lie over parts
  of pixels, are gray otherwise beside letters whose strokes fill whole ones. Letters stand on the line under
  the first `baseline` rows, here 19, so a face lines up with another beside it, and
  what would pass the cell is drawn smaller. It is false, and the mask as it was, where
  the face does not draw them all. Any goroutine may call it, several at once, and one
  waits for another's glyph.
- `Has` says whether `Cover` draws a rune by itself, which is so in every cell or in none. An
  empty glyph is none, and so is the speck that some fonts have for a rune they do not draw.
- An em is `baseline/0.88` pixels, at which an ideograph's square ends at the cell's top: 21.6
  here. A glyph wider than the cell by its advance is drawn at the size that fits, so a
  face of one width is as large in a column as the font it stands beside.
- Runes that Unicode has one for are drawn as that where the face has it: é, が, or 한 from
  its three letters. Else a mark stands where the font's `GPOS` table has it. In a font with
  no place for it it is centered on its letter, clear of a tall one and of other marks, or
  keeps to the side its outline has it on.
- A selector or a joiner shows nothing, and is no reason to refuse. What a font joins or
  moves by its `GSUB` table is refused: an emoji made of two, an Indic vowel sign that goes
  beside its letter.
- A glyph that is a picture in colors is drawn in one where the font has an outline for it,
  and refused where it has none, as is a rune whose glyph is empty and is no space: another
  face may have it. A variable font is drawn in its default style.

### The fonts of a system

Package `font/system` opens a file by its path, a font by its family's name or one that has a rune,
on Linux, FreeBSD and Windows. The root package opens no file, and does not link this one:

```go
face, err := system.OpenFile("/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc", 2)
fonts := system.System()
face, err = fonts.Named("Noto Sans CJK SC")
face = fonts.Drawing('字') // nil for a rune that no font there draws
```

- `System` is the fonts of these directories and of all under them, in this order:
  - on Linux and FreeBSD `fonts` in `$XDG_DATA_HOME`, or in `~/.local/share`, then `~/.fonts`, then
    `fonts` in each of `$XDG_DATA_DIRS`, in `/usr/local/share` and in `/usr/share`;
  - on Windows `%LOCALAPPDATA%\Microsoft\Windows\Fonts` and `%WINDIR%\Fonts`.
- A directory that only fontconfig's `fonts.conf` names is not among them: `Under` takes any others.
- `Named` takes any name that `Names` has for the family, in whatever case, with its spaces and
  hyphens or without. Of a family's faces it opens the upright one nearest a regular weight, then
  the one nearest a normal width.
- `Drawing` finds a font for a cell's runes by the fonts that are there alone, not by the locale nor by
  what was asked before, so a machine gives the same each time:
  1. A private rune, as an icon is, comes from a font that calls itself a Nerd Font, or whose name
     ends in NF, NFM or NFP. Others have other pictures there.
  2. Of the fonts that have the rune, those with at least three quarters as many of the runes beside it
     as the best of them are ahead: beside one of East Asia's lie all of those, beside another its
     block of 256. So one font draws a line, and Noto Sans CJK all of Chinese, Japanese and Korean, in
     its first face, whose forms are Japanese. `Named` has the others.
  3. Then one with no pictures in colors, upright, nearest a regular weight, then a normal width, with
     letters of one width, without serifs, and the first by its directory and its path. Unifont is
     the last of all.
- A file is mapped and not read, where the system maps it. Of Noto Sans CJK's 19 MB a program that
  drew a thousand ideographs has 6.5 MB in memory, and 23.8 with the file read whole. It is let go
  as its face is. One cut short under its face is glyphs refused, and one that a package's update
  puts in its place is a new one: the face goes on with what it had. Windows lets no file be
  deleted or replaced while a face reads it.
- What is broken, no font, no regular file or larger than 1 GiB is passed over, as is a directory that
  cannot be read. Links are followed, to each directory once.

Who draws frames waits for no disk, and has the fonts as one face:

```go
face := fonts.Later(func() { ... }, first...) // what is to be called once more is drawn
```

Its `Cover` is false at once for a rune whose font is not at hand. A goroutine finds that, reads its file
once through, so that no glyph of it waits for the disk later, and calls the function given, for the
caller to ask again. A rune whose font is there is drawn as it is asked for. The faces of `first` are
asked ahead of all others. Nothing is looked for ahead of the first rune.

The first call that looks for a font looks through every file, by reads of the few tables that say what is
in it, and none after it does. Nothing is kept on the disk, and a font installed since is found by the
next `System`. On four cores of 2.1 GHz:

```
                                        400 fonts   1,000   2,200
the search                                  15 ms   19 ms   29 ms
with none of them in the system's cache    140 ms  340 ms  690 ms
kept in memory                             0.8 MB  1.8 MB  3.9 MB
the font of one more rune, an ideograph    0.8 µs  1.5 µs  4.2 µs
```

A `*font.Face`, or a `*system.Face`, is what terminal's `glyph.Font` takes in its `Fallback`, with neither
module importing the other:

```go
cells := atlas.HackFamily()
cells.Fallback = []glyph.Face{face} // before a window is opened with it
```

## What a call takes

The median of 24 rotated rounds on one core of 2.1 GHz, beside x/image's own load and fill
of the same glyphs, three thousand ideographs in turn. `Cover` and `Has` allocate nothing.

```
                              CFF, Noto Sans CJK    TrueType, Droid Sans Fallback
Cover, a cell of 16 by 16     8.0 µs, alone 7.0     5.5 µs, alone 4.9
Cover, a cell of 24 by 24     8.9 µs, alone 8.0     6.3 µs, alone 5.5
Has, a rune it draws          4.6 µs                3.0 µs
Has, a rune it lacks          32 ns                 28 ns
Open                          0.48 ms               0.20 ms
Names                         27 µs, of ten faces   2.6 µs, of one
Runes                         0.84 ms, of ten       3.7 µs
kept beside the bytes         634 KB                212 KB
```

`Cover` here is without its lift of what is covered in part, which takes 0.1 to 0.4 µs.

The 385 fonts of a desktop, 269 MB, are mapped and named in 9 ms: `Names` looks at two pages or
so of each, which is all the disk need read of a file not yet in memory.

A font file may be made to harm: in x/image alone 832 bytes of glyphs made of glyphs take
all the memory there is. Whatever the bytes every call returns: `Open` and `Names` with an
answer or an error, `Cover` and `Has` with false where the file is at fault. None panics, and
none reads or writes past what it was handed. A mapped file cut short under a face is a glyph
refused.

- `Open` reads no more of a file than its length and a megabyte, and allocates no more than
  8 MB and eight times the length. The worst file made for it took 6 ms and 10 ns a byte.
- `Names` and `Runes` allocate no more than 4 MB and four times the length each, and refuse what has
  more of names, of ranges or of faces. The worst file made for it took 3 ms and 3 ns a byte.
- `Cover` has x/image make no more than 32,768 points and curves for a cell. The dearest
  glyph of the 18 million in those packages counts 22,689. The worst made for it took 7 ms
  in a cell of 24 by 24, 12 the first time, and 5 MB, and a cell of `n` pixels `5n` bytes more.

## Fonts tried

Each of these files, `.ttf` where nothing else is said:

- Noto Sans CJK and Noto Serif CJK, `.ttc` of ten faces and of five, CFF: 44,800 runes, Han,
  kana and Hangul first of all.
- WenQuanYi Zen Hei and Micro Hei, `.ttc`: Han, kana and Hangul. Zen Hei's tables lie off the
  boundaries x/image asks for, as those of AR PL UMing and UKai do, which draw Han and kana.
- Droid Sans Fallback: Han and kana, and no letter. IPA Gothic, Takao and BIZ UDGothic:
  Japanese. NanumGothic: Korean, and a fifth of Han. LXGW WenKai: Han and kana.
- GNU Unifont, `.otf`: the basic plane, in the squares of a bitmap. Its Upper: every emoji.
- Symbola: every emoji and sign to Unicode 9, in one color. DejaVu Sans: the faces of
  U+1F600 on, with Hebrew and Arabic. FreeSerif: Hebrew, Arabic, Devanagari and Thai too.
- Noto Sans Mono, Hebrew, Arabic, Thai and Devanagari: letters, and marks by their `GPOS`
  tables where HarfBuzz has them.
- Inter, Cascadia Mono, Ubuntu Sans and fifteen more variable fonts: their default style.
- STIX, `.otf`: mathematics. TeX Gyre Pagella, `.otf`: 515 of its 1,198 runes, the others
  being drawn with an operator x/image has not.
- Amiri Quran Colored, `COLR`: in one color. Noto Color Emoji and EmojiOne, `CBDT`: refused,
  their glyphs pictures.
- Terminus and Creep2, `.otb`: refused, having bitmaps and no outline.

## License

See `LICENSE`.
