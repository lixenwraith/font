package system

import (
	"cmp"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/lixenwraith/font"
)

// Fonts is the fonts under some directories, looked for as the first of them is asked for and not
// again: one installed since is not among them. Any goroutine may call it, several at once.
type Fonts struct {
	dirs   []string
	once   sync.Once
	looked atomic.Bool
	faces  []*installed // as Drawing asks them, and of two alike by dirs, by the path and by the number in a file
	mu     sync.Mutex
	blocks map[rune][]*installed // those that have a rune of a block of 256, once one of it was asked for
}

// installed is a face of a file that is there
type installed struct {
	font.Name
	file   *file
	index  int
	called []string  // its families, folded
	runes  [][2]rune // what it has, in ranges
	wide   int       // how many of those are runes of East Asia's
	icons  bool      // it is a Nerd Font, whose private runes are icons
	coarse bool      // its glyphs are of a bitmap's squares

	once   sync.Once
	face   *Face // once opened
	err    error // or why it is not
	opened atomic.Bool
}

// System is the fonts of the directories the system has them in, the user's own ahead of those of the
// machine: under $XDG_DATA_HOME, ~/.fonts and $XDG_DATA_DIRS, /usr/local/share/fonts and
// /usr/share/fonts, or on Windows the user's and the machine's Fonts.
func System() *Fonts { return Under(dirs()...) }

// Under is the fonts of directories and of all that lie under them, whose links it follows
func Under(dirs ...string) *Fonts {
	return &Fonts{dirs: dirs, blocks: map[rune][]*installed{}}
}

// Named is the face of a family that is nearest to a regular one: upright ahead of italic, then by its
// weight, then by its width. The name is any that font.Names has for the family, in whatever case,
// with its spaces and hyphens or without. A face that does not open is passed over for the next.
func (f *Fonts) Named(family string) (*Face, error) {
	f.look()
	var faces []*installed
	for _, i := range f.faces {
		if slices.Contains(i.called, folded(family)) {
			faces = append(faces, i)
		}
	}
	slices.SortStableFunc(faces, (*installed).nearer)
	err := errors.New("font: no font of that name")
	for n, i := range faces {
		face, why := i.open()
		if why == nil {
			return face, nil
		}
		if n == 0 {
			err = why
		}
	}
	return nil, err
}

// nearer is below 0 where i is nearer to a regular face than j is
func (i *installed) nearer(j *installed) int {
	return cmp.Or(first(!i.Italic, !j.Italic), cmp.Compare(off(i.Weight, 400), off(j.Weight, 400)), cmp.Compare(off(i.Width, 5), off(j.Width, 5)))
}

// first is below 0 where a is so and b is not
func first(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}

func off(a, b int) int { return max(a-b, b-a) }

// folded is a family's name as it is compared
func folded(name string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
}

func (i *installed) open() (*Face, error) {
	i.once.Do(func() {
		i.face, i.err = i.file.open(i.index)
		i.opened.Store(true)
	})
	return i.face, i.err
}

// lookers is how many files are looked at at once: most of a file's time is the disk's
const lookers = 4

// look finds what fonts there are. A file that says nothing of its faces is none.
func (f *Fonts) look() {
	f.once.Do(func() {
		paths := files(f.dirs)
		all, next, looked := make([][]*installed, len(paths)), atomic.Int64{}, sync.WaitGroup{}
		for range lookers {
			looked.Go(func() {
				var buf []byte
				for i := next.Add(1) - 1; i < int64(len(paths)); i = next.Add(1) - 1 {
					all[i] = faces(paths[i], &buf)
				}
			})
		}
		looked.Wait()
		f.faces = slices.Concat(all...)
		slices.SortStableFunc(f.faces, (*installed).before)
		f.looked.Store(true)
	})
}

// faces are those of a file, which buf has room for
func faces(path string, buf *[]byte) (all []*installed) {
	f, size, err := regular(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	*buf = described(f, size, *buf)
	names, _ := font.Names(*buf)
	runes, _ := font.Runes(*buf)
	from := &file{path: path}
	for index, name := range names {
		i := &installed{Name: name, file: from, index: index}
		if index < len(runes) {
			i.runes, i.wide = runes[index], wide(runes[index])
		}
		for _, family := range name.Family {
			last := family[strings.LastIndexByte(family, ' ')+1:]
			i.icons = i.icons || strings.Contains(family, "Nerd Font") || last == "NF" || last == "NFM" || last == "NFP"
			i.coarse = i.coarse || strings.HasPrefix(family, "Unifont")
			i.called = append(i.called, folded(family))
		}
		i.Family, i.Style = nil, ""
		all = append(all, i)
	}
	return all
}

// describing are the tables that say what a face is and what it has
var describing = []string{"OS/2", "cmap", "head", "name", "post"}

// described is a font file of those tables alone of the faces of f, which has size bytes, the others empty,
// in the room that to has. It is read by calls, which let the rest of the program run: a mapped page that the disk has yet
// to bring stops its thread, and with it a collection of garbage and so all others.
func described(f io.ReaderAt, size int, to []byte) []byte {
	const (
		faceMost  = 256 // the faces of a file, and the tables of a face, as font has them
		tableMost = 1 << 20
		most      = 32 << 20 // of them all
	)
	to = to[:0]
	read := func(at uint32, n int) (from int) { // up to n bytes to to's end
		from = len(to)
		n = max(min(n, most-from), 0)
		to = slices.Grow(to, n)[:from+n]
		got, _ := f.ReadAt(to[from:], int64(at))
		to = to[:from+got]
		return from
	}
	number := func(at int) uint32 { // 0 past to's end, where put puts none
		if at+4 > len(to) {
			return 0
		}
		return binary.BigEndian.Uint32(to[at:])
	}
	put := func(at, n int) {
		if at+4 <= len(to) {
			binary.BigEndian.PutUint32(to[at:], uint32(n))
		}
	}
	faces, list := 1, 0                                  // and how long the list is of where each lies, which a file of one has none of
	if read(0, 12+4*faceMost); number(0) == 0x74746366 { // "ttcf"
		faces = int(min(number(8), faceMost))
		list = 12 + 4*faces
		put(8, faces)
	}
	to = to[:min(list, len(to))]
	type table struct {
		at uint32
		n  int
	}
	moved := map[table]table{} // for faces may share one
	for i := range faces {
		place := uint32(0)
		if list > 0 {
			place = number(12 + 4*i)
			put(12+4*i, len(to))
		}
		face := read(place, 12+16*faceMost)
		to = append(to, make([]byte, max(face+12-len(to), 0))...) // one that is not there lists none
		tables := min(int(number(face+4)>>16), (len(to)-face-12)/16, faceMost)
		put(face+4, tables<<16)
		to = to[:min(face+12+16*tables, len(to))]
		for entry := face + 12; entry < face+12+16*tables; entry += 16 {
			var now table
			if int64(number(entry+8))+int64(number(entry+12)) > int64(size) {
				now.n = -1 // longer than any file: it is not all there in f either
			} else if slices.Contains(describing, string(binary.BigEndian.AppendUint32(nil, number(entry)))) {
				was, ok := table{number(entry + 8), int(min(number(entry+12), tableMost))}, false
				if now, ok = moved[was]; !ok {
					now = table{uint32(len(to)), was.n}
					if at := read(was.at, was.n); len(to)-at < was.n {
						now.n = -1
					}
					moved[was] = now
				}
			}
			put(entry+8, int(now.at))
			put(entry+12, now.n)
		}
	}
	return to
}

// lookedMost is how many names of files and directories are looked at, for a link to the whole of a disk
const lookedMost = 1 << 17

// files are the font files under dirs, those of a directory by their names. A directory is looked in
// once, by whatever links it is come to, and one that cannot be read is passed over.
func files(dirs []string) (paths []string) {
	seen, looked := map[string]bool{}, 0
	var under func(dir, real string)
	under = func(dir, real string) {
		if seen[real] {
			return
		}
		seen[real] = true
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if looked++; looked > lookedMost {
				return
			}
			path, mode := filepath.Join(dir, entry.Name()), entry.Type()
			if mode&fs.ModeSymlink != 0 {
				info, err := os.Stat(path)
				if err != nil {
					continue
				}
				mode = info.Mode()
			}
			switch {
			case mode.IsDir() && entry.IsDir():
				under(path, filepath.Join(real, entry.Name()))
			case mode.IsDir():
				if real, err := filepath.EvalSymlinks(path); err == nil {
					under(path, real)
				}
			case mode.IsRegular() && slices.Contains(endings, strings.ToLower(filepath.Ext(path))):
				paths = append(paths, path)
			}
		}
	}
	for _, dir := range dirs {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			under(dir, real)
		}
	}
	return paths
}

// endings are how the names of the files end that hold outlines
var endings = []string{".ttf", ".otf", ".ttc", ".otc"}
