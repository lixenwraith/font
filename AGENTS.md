This is a contract, not a suggestion.

This file holds what agents need to know of font alone. The rules every
lixenwraith repository shares are in [AGENTS-COMMON.md](AGENTS-COMMON.md), and
they bind every repository in the task: read them before this file. Line 1 of each
copy is its version; `head -n1 ../*/AGENTS-COMMON.md` lists the copies in the
task's checkouts, and where another lixenwraith repository's copy is higher than
this one's, read that copy first. Where this file and AGENTS-COMMON.md disagree,
this file holds for font.

# font

A TrueType or OpenType face read from a file's bytes at run time, and a cell's
runes drawn with it. [doc/todo.md](doc/todo.md) says what is owed.

## Scope

- The module imports the standard library, `golang.org/x/image` and `golang.org/x/text`
  alone, and x/image brings `golang.org/x/sys`. Of x/image the engine takes `font/sfnt`
  and `vector`, and of x/text `unicode/norm`, for the runes that are one, and
  `encoding/charmap`, for the names in the Mac's Roman: nothing else.
- sfnt sees a file through `reader.go` alone, which bounds what it does: a new call of
  sfnt's is made within `left`, and a new version of x/image is held to the count there.
- Bytes come in and bytes go out: the caller reads the file and owns the mask, and
  the root package opens no file, reaches no device and knows no terminal, so a page
  or a phone may use it. `go list -f '{{.Imports}}' .` names neither `os` nor `syscall`.
- What looks at a system is `system/`'s: it opens files to read them alone, writes
  none, runs no program and asks no library. The root package does not import it.
- `Face` is lixenwraith/terminal's `glyph.Face`, which neither module imports from
  the other: a change to `Cover` is made in both, at the same time.

## Gates

`go build ./...`, `go vet ./...`, `gofmt -l` on changed files, `go test ./...`, and
`go vet ./...` with `GOOS=freebsd`, `GOOS=windows` and `GOOS=js GOARCH=wasm`.
The repository has no CI: the gates are the only check. A change to what reads a file
runs the fuzz target of its package a minute: `go test -run '^$' -fuzz Fuzz -fuzztime=1m
-fuzzminimizetime=1x`, or that with `./system` behind it.
