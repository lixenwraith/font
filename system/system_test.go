package system

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/lixenwraith/font"
)

// put writes a file under a directory of the test's, and those it lies in
func put(t testing.TB, dir, name string, file []byte) (path string) {
	t.Helper()
	if runtime.GOOS == "windows" { // which deletes no file that a face of the test's has mapped
		t.Cleanup(runtime.GC)
	}
	path = filepath.Join(dir, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, file, 0o600)); err != nil {
		t.Fatal(err)
	}
	return path
}

// drawn is a rune in a cell of 12 by 24, nil where the face does not draw it
func drawn(face interface {
	Cover(mask []byte, runes []rune, width, height, baseline int) bool
}, runes ...rune) []byte {
	mask := make([]byte, 12*24)
	if !face.Cover(mask, runes, 12, 24, 19) {
		return nil
	}
	return mask
}

func TestAFilesFaceIsThatOfItsBytes(t *testing.T) {
	face, err := OpenFile(put(t, t.TempDir(), "go.ttf", goregular.TTF), 0)
	if err != nil {
		t.Fatal(err)
	}
	of, _ := font.Open(goregular.TTF, 0)
	for r := '!'; r <= '~'; r++ {
		runtime.GC() // which lets no file go that a face reads
		if got := drawn(face, r); got == nil || !bytes.Equal(got, drawn(of, r)) {
			t.Fatalf("%c is drawn otherwise", r)
		}
	}
}

// What is not there, no font or no file at all is told apart, and a pipe's reading is not begun
func TestOpenFileSaysWhatItRefuses(t *testing.T) {
	dir := t.TempDir()
	huge := put(t, dir, "huge.ttf", nil)
	if err := os.Truncate(huge, fileMost+1); err != nil {
		t.Skip(err)
	}
	for path, why := range map[string]string{
		dir: "font: no font file", huge: "font: no font file", os.DevNull: "font: no font file",
		put(t, dir, "empty.ttf", nil):             "font: no TrueType or OpenType file",
		put(t, dir, "text.ttf", []byte("a text")): "font: no TrueType or OpenType file",
		put(t, dir, "go.ttf", goregular.TTF):      "font: no face 1 in a file of 1",
	} {
		if face, err := OpenFile(path, 1); face != nil || err == nil || !strings.HasPrefix(err.Error(), why) {
			t.Errorf("%s opens as %v: %v, want %q", path, face != nil, err, why)
		}
	}
	if _, err := OpenFile(filepath.Join(dir, "gone.ttf"), 0); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
}
