//go:build linux || freebsd

package system

import (
	"bytes"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/lixenwraith/font"
)

// A font may be written over in place while a face reads it from its map, whose bytes past the
// new end are then a fault to touch: a glyph there is refused, and the program goes on
func TestAMappedFileCutShortIsNoCrash(t *testing.T) {
	path := put(t, t.TempDir(), "font.ttf", goregular.TTF)
	file, free, err := mapped(path)
	if err != nil {
		t.Fatal(err)
	}
	defer free()
	face, err := font.Open(file, 0)
	if err != nil || drawn(face, 'x') == nil {
		t.Fatalf("x is not drawn from the map: %v", err)
	}
	if err := os.Truncate(path, 4096); err != nil {
		t.Fatal(err)
	}
	if drawn(face, 'x') != nil {
		t.Error("x is drawn from bytes that are gone")
	}
	if face, err := font.Open(file, 0); face != nil || err == nil {
		t.Error("a file that is gone opens")
	}
	if names, err := font.Names(file); names != nil || err == nil {
		t.Error("a file that is gone is named")
	}
}

func TestAPipeIsNotOpened(t *testing.T) {
	path := t.TempDir() + "/pipe.ttf"
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skip(err)
	}
	if face, err := OpenFile(path, 0); face != nil || err == nil {
		t.Errorf("a pipe opens: %v", err)
	}
}

func TestAFileIsLetGoWithItsFace(t *testing.T) {
	path := put(t, t.TempDir(), "font.ttf", goregular.TTF)
	held := func() bool {
		maps, _ := os.ReadFile("/proc/self/maps")
		return bytes.Contains(maps, []byte(path))
	}
	face, err := OpenFile(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !held() {
		t.Skip("the system does not say what is mapped")
	}
	runtime.KeepAlive(face)
	for end := time.Now().Add(10 * time.Second); held(); time.Sleep(time.Millisecond) {
		if runtime.GC(); time.Now().After(end) {
			t.Fatal("the file of a face that is gone is mapped still")
		}
	}
}
