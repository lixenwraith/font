package system

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// letters is n runes from r on
func letters(r rune, n int) string {
	var b strings.Builder
	for i := range rune(n) {
		b.WriteRune(r + i)
	}
	return b.String()
}

// Each of two fonts is ahead of the other by the first thing that tells them apart, whatever comes
// behind it: the one at a, the first by its path, in the last case alone
func TestARunesFontIsTheFirstByTheRule(t *testing.T) {
	const alef, han, icon = '\u05d0', '\u6c38', '\uf07b'
	a := made{family: "A", fixed: true, sans: true, runes: letters(alef, 20)}
	but := func(change func(*made)) made { b := a; change(&b); return b }
	for name, c := range map[string]struct {
		r        rune
		a, b     made
		ofA, ofB bool // which draws r, b before a where both do
	}{
		"an icon is a Nerd Font's":              {icon, made{family: "Awesome", runes: string(icon)}, made{family: "B Nerd Font Mono", italic: true, runes: string(icon)}, false, true},
		"or one's of a short name":              {icon, made{family: "Awesome", runes: string(icon)}, made{family: "B NF", weight: 900, runes: string(icon)}, false, true},
		"and else no font's":                    {icon, made{family: "Awesome", runes: string(icon)}, a, false, false},
		"three quarters of the runes beside it": {alef, but(func(m *made) { m.runes = letters(alef, 14) }), but(func(m *made) { m.italic = true }), true, true},
		"those of East Asia are one text":       {han, but(func(m *made) { m.runes = letters(han, 200) }), but(func(m *made) { m.weight, m.runes = 900, letters(han, 200)+letters('\uac00', 100) }), true, true},
		"no colors ahead of upright":            {alef, but(func(m *made) { m.colors = true }), but(func(m *made) { m.italic = true }), true, true},
		"upright ahead of its weight":           {alef, but(func(m *made) { m.italic = true }), but(func(m *made) { m.weight = 900 }), true, true},
		"its weight ahead of its width":         {alef, but(func(m *made) { m.weight = 500 }), but(func(m *made) { m.width = 9 }), true, true},
		"its width ahead of one for all":        {alef, but(func(m *made) { m.width = 4 }), but(func(m *made) { m.fixed = false }), true, true},
		"one for all ahead of no serifs":        {alef, but(func(m *made) { m.fixed = false }), but(func(m *made) { m.sans = false }), true, true},
		"no serifs":                             {alef, but(func(m *made) { m.sans = false }), a, true, true},
		"Unifont is the last":                   {alef, but(func(m *made) { m.family = "Unifont" }), made{family: "B", italic: true, colors: true, runes: string(alef)}, true, true},
		"an empty glyph is no font's":           {alef, but(func(m *made) { m.runes, m.empty = "x", letters(alef, 20) }), made{family: "B", italic: true, runes: string(alef)}, false, true},
		"the first by its path":                 {alef, made{family: "A", runes: "x"}, a, false, true},
	} {
		dir := tree(t, map[string]made{"c/a.ttf": c.a, "c/b.ttf": c.b})
		want := map[bool]string{true: "c/b.ttf"}[c.ofB]
		if got := at(dir, Under(dir).Drawing(c.r)); got != want {
			t.Errorf("%s: %U is drawn by %q, want %q", name, c.r, got, want)
		}
		if err := os.Remove(filepath.Join(dir, "c/b.ttf")); err != nil {
			t.Fatal(err)
		}
		want = map[bool]string{true: "c/a.ttf"}[c.ofA]
		if got := at(dir, Under(dir).Drawing(c.r)); got != want {
			t.Errorf("%s: %U is drawn by %q alone, want %q", name, c.r, got, want)
		}
	}
	dir := tree(t, map[string]made{"c/b.ttf": a, "c/a.ttf": a})
	if got := at(dir, Under(dir).Drawing(alef)); got != "c/a.ttf" {
		t.Errorf("of two alike %q draws", got)
	}
}

// A mark is drawn by a font that has it with its letter, and else by none
func TestAMarksFontHasItsLetterToo(t *testing.T) {
	fonts := map[string]made{"c/a.ttf": {family: "A", fixed: true, runes: "e"}, "c/b.ttf": {family: "B", italic: true, runes: "e\u0301"}, "c/c.ttf": {family: "C", runes: "o"}}
	for _, r := range letters('d', 20) { // more than are tried
		fonts["c/"+string(r)+".ttf"] = fonts["c/a.ttf"]
	}
	dir := tree(t, fonts)
	all := Under(dir)
	for runes, want := range map[string]string{"e": "c/a.ttf", "e\u0301": "c/b.ttf", "e\ufe0f": "c/a.ttf", "o\u0301": "", "": ""} {
		if got := at(dir, all.Drawing([]rune(runes)...)); got != want {
			t.Errorf("%+q is drawn by %q, want %q", runes, got, want)
		}
	}
}

// What draws a rune is no matter of what was asked ahead of it
func TestARunesFontIsTheSameInWhateverOrder(t *testing.T) {
	fonts := map[string]made{}
	for i, runes := range []string{"abcd", "cdefgh", "gh", "abgh", "aceg"} {
		fonts["c/"+runes+".ttf"] = heavy(runes, i)
	}
	dir := tree(t, fonts)
	want := map[rune]string{}
	for _, order := range []string{"abcdefgh", "hgfedcba", "dahbgcfe"} {
		fonts := Under(dir)
		for _, r := range order {
			got := at(dir, fonts.Drawing(r))
			if was, ok := want[r]; ok && was != got || got == "" {
				t.Errorf("%c is drawn by %q, and in another order by %q", r, got, was)
			}
			want[r] = got
		}
	}
}

// heavy is a font of runes, the heavier the higher i
func heavy(runes string, i int) made { return made{family: runes, weight: 300 + 100*i, runes: runes} }

// later is fonts as Later has them, and what tells of a call of found
func later(fonts *Fonts, first ...*Face) (*Later, chan bool) {
	found := make(chan bool, 100)
	return fonts.Later(func() { found <- true }, first...), found
}

// A rune is not drawn, and then found, and drawn from there on; one that no font has is asked for once,
// and nothing is told of it. No file is opened once a font is at hand.
func TestLaterDrawsWhatWasFound(t *testing.T) {
	dir := tree(t, map[string]made{"c/a.ttf": {family: "A", runes: "abc"}})
	fonts := Under(dir)
	none := make(chan bool, 1)
	if drawn(Under(dir).Later(func() { none <- true }), 'z') != nil {
		t.Error("what no font has is drawn")
	}
	l, found := later(fonts)
	if time.Sleep(10 * time.Millisecond); fonts.looked.Load() {
		t.Error("fonts are looked for ahead of a rune")
	}
	if drawn(l, 'z') != nil || drawn(l, 'a') != nil || drawn(l) != nil {
		t.Error("what is not found is drawn")
	}
	<-found
	if err := os.RemoveAll(filepath.Join(dir, "c")); err != nil {
		t.Skip(err) // of a file that is mapped
	}
	want := drawn(fonts.Drawing('a'), 'a')
	for _, r := range "abcab" {
		if got := drawn(l, r); got == nil || !slices.Equal(got, want) {
			t.Errorf("%c is not drawn once its font is at hand", r)
		}
	}
	if drawn(l, 'z') != nil || drawn(l, 'y') != nil {
		t.Error("what no font has is drawn")
	}
	select {
	case <-found:
	case <-none:
		t.Error("it tells of a rune that no font has")
	case <-time.After(50 * time.Millisecond):
	}
}

// Those a caller names are asked ahead of all others, in their order, and with no search where they draw.
// Whatever opened a font, the first rune it draws waits for its file to be read.
func TestLaterAsksTheNamedFirst(t *testing.T) {
	dir := tree(t, map[string]made{"c/a.ttf": {family: "A", fixed: true, sans: true, runes: "abc"}})
	other := tree(t, map[string]made{"b.ttf": {family: "B", weight: 900, runes: "ab"}, "c.ttf": {family: "C", weight: 900, runes: "ax"}})
	var first []*Face
	for _, name := range []string{"b.ttf", "c.ttf"} {
		face, err := OpenFile(filepath.Join(other, name), 0)
		if err != nil {
			t.Fatal(err)
		}
		first = append(first, face)
	}
	fonts := Under(dir)
	l, found := later(fonts, first...)
	for _, c := range []struct {
		r            rune
		by           *Face
		read, search bool // the font's file was read, and the fonts are looked for
	}{{'a', first[0], false, false}, {'b', first[0], true, false}, {'x', first[1], false, false}, {'c', nil, false, true}} {
		if c.search {
			fonts.Named("A")
		}
		if (drawn(l, c.r) != nil) != c.read {
			t.Errorf("%c is drawn ahead of its file's reading, or not after it", c.r)
		}
		if !c.read {
			<-found
		}
		if drawn(l, c.r) == nil {
			t.Fatalf("%c is found and not drawn", c.r)
		}
		if fonts.looked.Load() != c.search {
			t.Errorf("%c: the fonts were looked for: %v", c.r, !c.search)
		}
		if face := l.known[string(c.r)]; face != nil && c.by != nil && face != c.by {
			t.Errorf("%c is drawn by another", c.r)
		}
	}
}

func TestManyGoroutinesAskLater(t *testing.T) {
	fonts := map[string]made{}
	for i, r := range letters('a', 20) {
		fonts[string(r)+".ttf"] = heavy(string(r), i%7)
	}
	l, found := later(Under(tree(t, fonts)))
	go func() {
		for range found {
		}
	}()
	defer close(found)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
				left := 0
				for r := 'a'; r < 'a'+20; r++ {
					if drawn(l, r) == nil {
						left++
					}
				}
				if left == 0 {
					return
				}
				if time.Now().After(end) {
					t.Errorf("%d runes are never drawn", left)
					return
				}
			}
		})
	}
	all.Wait()
}
