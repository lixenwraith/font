package system

import (
	"cmp"
	"slices"
	"sync"
	"unicode"
)

// eastAsian is the runes a font of East Asia's scripts is made for: a text in them mixes them all, and one
// font is to draw it
var eastAsian = [...][2]rune{{0x1100, 0x11ff}, {0x2e80, 0xa4cf}, {0xac00, 0xd7ff}, {0xf900, 0xfaff}, {0xfe30, 0xfe4f}, {0xff00, 0xffef}, {0x20000, 0x3ffff}}

// among is how many runes of ranges are from first to last
func among(runes [][2]rune, first, last rune) (n int) {
	from, to := 0, len(runes) // the first range that does not end ahead of them
	for from < to {
		if i := (from + to) / 2; runes[i][1] < first {
			from = i + 1
		} else {
			to = i
		}
	}
	for ; from < len(runes) && runes[from][0] <= last; from++ {
		n += int(min(runes[from][1], last) - max(runes[from][0], first) + 1)
	}
	return n
}

// wide is how many runes of ranges are East Asia's
func wide(runes [][2]rune) (n int) {
	for _, r := range eastAsian {
		n += among(runes, r[0], r[1])
	}
	return n
}

// around is how many of the runes that are drawn beside r a face has: East Asia's, or r's block of 256
func (i *installed) around(r rune) int {
	for _, of := range eastAsian {
		if of[0] <= r && r <= of[1] {
			return i.wide
		}
	}
	return among(i.runes, r&^0xff, r|0xff)
}

// Drawing is the face that draws a cell's runes, a base and its marks, for a font that lacks them, nil for
// none: the same on every call, whatever was asked before. It waits for the disk, which the glyphs it is
// asked for later do not.
//
//   - Of the faces that have the first rune, those with fewer than three quarters of the runes beside it
//     that one of them has are the last asked: so a line is drawn by one.
//   - Of the others the first is one of no pictures in colors, upright, nearest a regular weight and a
//     normal width, with letters of one width and with no serifs, and then the first of the directories'.
//   - A private rune is a Nerd Font's icon, for no other font has the same there. Unifont, drawn in the
//     squares of a bitmap, is the last of all.
func (f *Fonts) Drawing(runes ...rune) *Face {
	if len(runes) == 0 {
		return nil
	}
	f.look()
	const most = 8 // that open and draw none of it, whatever they say they have
	var tried []*installed
	for len(tried) < most {
		i := f.best(runes, tried)
		if i == nil {
			return nil
		}
		i.file.fetch()
		if face, _ := i.open(); face == nil {
			continue // and best passes it over
		} else if face.draws(runes) {
			return face
		}
		tried = append(tried, i)
	}
	return nil
}

// draws is whether a face draws a cell's runes, whatever the cell
func (f *Face) draws(runes []rune) bool {
	var mask [16 * 16]byte
	return f.Cover(mask[:], runes, 16, 16, 13)
}

// before is below 0 where Drawing asks i ahead of j, of two that both have the runes and those beside them
func (i *installed) before(j *installed) int {
	return cmp.Or(first(!i.Colors, !j.Colors), i.nearer(j), first(i.Fixed, j.Fixed), first(i.Sans, j.Sans))
}

// having is the faces that have a rune of r's block of 256, kept for the next of it
func (f *Fonts) having(r rune) []*installed {
	f.mu.Lock()
	defer f.mu.Unlock()
	faces, ok := f.blocks[r>>8]
	if !ok {
		for _, i := range f.faces {
			if i.Outlines && among(i.runes, r&^0xff, r|0xff) > 0 {
				faces = append(faces, i)
			}
		}
		f.blocks[r>>8] = faces
	}
	return faces
}

// best is the first face that Drawing asks for runes, past those tried and those that do not open
func (f *Fonts) best(runes []rune, tried []*installed) (best *installed) {
	r, private := runes[0], unicode.Is(unicode.Co, runes[0])
	faces := f.having(r)
	has := func(i *installed) bool {
		return among(i.runes, r, r) > 0 && (i.icons || !private) && !(i.opened.Load() && i.face == nil) && !slices.Contains(tried, i)
	}
	most := 0
	for _, i := range faces {
		if has(i) && !i.coarse {
			most = max(most, i.around(r))
		}
	}
	least := 0
	for _, i := range faces {
		if !has(i) {
			continue
		}
		off := 0
		for _, r := range runes[1:] {
			if unicode.IsMark(r) && !unicode.Is(unicode.Variation_Selector, r) {
				off += 2 - 2*among(i.runes, r, r)
			}
		}
		if 4*i.around(r) < 3*most {
			off++
		}
		if i.coarse {
			off += 2 * len(runes)
		}
		if best == nil || off < least {
			best, least = i, off
		}
	}
	return best
}

// Later is fonts as one face, for who draws frames and may wait for no disk. Any goroutine may call it.
type Later struct {
	fonts *Fonts
	first []*Face
	found func()

	mu    sync.Mutex
	known map[string]*Face // by a cell's runes, nil where none draws them or that is not known yet
	asked []string         // those a goroutine is to answer, and whether one does
	busy  bool
}

// Later is a face that draws with those of first, in their order, and then with what Drawing finds. Its
// Cover reads no file: of runes whose face is not at hand it is false at once, and a goroutine finds
// that, reads its file, and calls found where what was asked for since it last did can be drawn now, for
// the caller to ask again. Nothing is looked for ahead of the first rune that is asked for.
func (f *Fonts) Later(found func(), first ...*Face) *Later {
	return &Later{fonts: f, first: first, found: found, known: map[string]*Face{}}
}

// Cover is font.Face's
func (l *Later) Cover(mask []byte, runes []rune, width, height, baseline int) bool {
	if len(runes) == 0 {
		return false
	}
	key := string(runes)
	l.mu.Lock()
	face, known := l.known[key]
	l.mu.Unlock()
	if known {
		return face != nil && face.Cover(mask, runes, width, height, baseline)
	}
	drawn, told := l.atHand(mask, runes, width, height, baseline)
	if !told {
		l.ask(key)
	}
	return drawn
}

// atHand is Cover by the faces whose files are read, and whether no other is to be asked
func (l *Later) atHand(mask []byte, runes []rune, width, height, baseline int) (drawn, told bool) {
	for _, face := range l.first {
		if !face.file.near.Load() {
			return false, false
		}
		if face.Cover(mask, runes, width, height, baseline) {
			return true, true
		}
	}
	if !l.fonts.looked.Load() {
		return false, false
	}
	i := l.fonts.best(runes, nil)
	if i == nil {
		return false, true
	}
	drawn = i.opened.Load() && i.file.near.Load() && i.face.Cover(mask, runes, width, height, baseline)
	return drawn, drawn
}

// knownMost is how many cells' runes are remembered: a program may ask for any
const knownMost = 1 << 16

func (l *Later) ask(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.known[key]; ok {
		return
	}
	if len(l.known) == knownMost {
		clear(l.known)
	}
	l.known[key] = nil
	if l.asked = append(l.asked, key); !l.busy {
		l.busy = true
		go l.answer()
	}
}

// answer finds what draws what is asked, until nothing is
func (l *Later) answer() {
	for {
		l.mu.Lock()
		asked := l.asked
		l.asked, l.busy = nil, len(asked) > 0
		l.mu.Unlock()
		if len(asked) == 0 {
			return
		}
		found := false
		for _, key := range asked {
			face := l.find([]rune(key))
			l.mu.Lock()
			l.known[key] = face
			l.mu.Unlock()
			found = found || face != nil
		}
		if found {
			l.found()
		}
	}
}

func (l *Later) find(runes []rune) *Face {
	for _, face := range l.first {
		if face.file.fetch(); face.draws(runes) {
			return face
		}
	}
	return l.fonts.Drawing(runes...)
}
