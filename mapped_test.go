//go:build linux || freebsd

package font

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// A font may be written over in place while a face reads it from its map, whose bytes past the
// new end are then a fault to touch: a glyph there is refused, and the program goes on
func TestAMappedFileCutShortIsNoCrash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "font.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	file, err := syscall.Mmap(int(f.Fd()), 0, len(goregular.TTF), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		t.Skip(err)
	}
	defer syscall.Munmap(file)
	face, c := open(t, file, 0), cells[4]
	if c.draw(face, 'x') == nil {
		t.Fatal("x is not drawn from the map")
	}
	if err := os.Truncate(path, 4096); err != nil {
		t.Fatal(err)
	}
	if c.draw(face, 'x') != nil {
		t.Error("x is drawn from bytes that are gone")
	}
	if face, err := Open(file, 0); face != nil || err == nil {
		t.Error("a file that is gone opens")
	}
	if names, err := Names(file); names != nil || err == nil {
		t.Error("a file that is gone is named")
	}
}
