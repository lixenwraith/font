package system

import (
	"cmp"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"math"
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

// facesMost is the faces of a file that are looked at, and the tables of a face, as font has them
const facesMost = 256

// faces are those of a file, each read in the room that buf has
func faces(path string, buf *[]byte) (all []*installed) {
	f, size, err := regular(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	from, seen := &file{path: path}, map[[2]uint32][][2]rune{} // the runes by their table's place and length, which faces may share
	for index, place := range places(f) {
		one, cmap := described(f, size, place, *buf)
		names, err := font.Names(one)
		if *buf = one; err != nil {
			return nil
		}
		i := &installed{Name: names[0], file: from, index: index}
		var ok bool
		if i.runes, ok = seen[cmap]; !ok {
			if runes, err := font.Runes(one); err == nil {
				i.runes = slices.Clip(runes[0])
			}
			seen[cmap] = i.runes
		}
		i.wide = wide(i.runes)
		for _, family := range i.Family {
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

// places are where in a file each of its faces lists its tables
func places(f io.ReaderAt) (places []uint32) {
	var list [12 + 4*facesMost]byte
	n, _ := f.ReadAt(list[:], 0)
	if n < 12 || string(list[:4]) != "ttcf" {
		return []uint32{0}
	}
	for i := range min(binary.BigEndian.Uint32(list[8:]), facesMost, uint32(n-12)/4) {
		places = append(places, binary.BigEndian.Uint32(list[12+4*i:]))
	}
	return places
}

// describing are the tables that say what a face is and what it has
var describing = []string{"OS/2", "cmap", "head", "name", "post"}

// described is a font file of those tables alone of the face at a place in f, which has size bytes, the
// others empty, in the room that to has; and where in f its table of runes is and how long. It is read by
// calls, which let the rest of the program run: a mapped page that the disk has yet to bring stops its
// thread, and with it a collection of garbage and so all others.
func described(f io.ReaderAt, size int, place uint32, to []byte) (file []byte, cmap [2]uint32) {
	const tableMost = 1 << 20
	to = to[:0]
	read := func(at uint32, n int) (whole bool) { // n bytes to to's end, or those there are
		from := len(to)
		to = slices.Grow(to, n)[:from+n]
		got, _ := f.ReadAt(to[from:], int64(at))
		to = to[:from+got]
		return got == n
	}
	read(place, 12+16*facesMost)
	to = append(to, make([]byte, max(12-len(to), 0))...) // one that is not there lists none
	tables := min(int(binary.BigEndian.Uint16(to[4:])), (len(to)-12)/16, facesMost)
	binary.BigEndian.PutUint32(to, 0x00010000) // whatever it says, which may be a list of faces
	binary.BigEndian.PutUint16(to[4:], uint16(tables))
	to = to[:12+16*tables]
	for i := range tables {
		entry := 12 + 16*i
		tag, at, n := string(to[entry:][:4]), binary.BigEndian.Uint32(to[entry+8:]), binary.BigEndian.Uint32(to[entry+12:])
		now, length := uint32(0), uint32(0)
		switch {
		case int64(at)+int64(n) > int64(size):
			now = math.MaxUint32 // past any file's end, as in f, by a length of none too
			length = min(n, 1) * math.MaxUint32
		case slices.Contains(describing, tag):
			now, length = uint32(len(to)), min(n, tableMost)
			if !read(at, int(length)) {
				length = math.MaxUint32
			}
			if tag == "cmap" {
				cmap = [2]uint32{at, n}
			}
		}
		binary.BigEndian.PutUint32(to[entry+8:], now)
		binary.BigEndian.PutUint32(to[entry+12:], length)
	}
	return to, cmap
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
