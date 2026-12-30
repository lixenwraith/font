// Package system opens the font files of the machine a program runs on, mapped where the system can,
// for lixenwraith/font, which itself opens no file.
package system

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/lixenwraith/font"
)

// Face is a font.Face of a file. Its glyphs are read from the file as they are asked for, and the
// file is let go once the face is.
type Face struct {
	*font.Face
	file *file
}

// file is one that a face, or several, are read from
type file struct {
	path string
	once sync.Once
	near atomic.Bool // the system has all of it in memory
}

// fetch reads the file through, for the system to have it in memory: a glyph of a face that is mapped then
// waits for no disk, and what of the file no glyph needs takes no memory of the program's
func (f *file) fetch() {
	f.once.Do(func() {
		if from, _, err := regular(f.path); err == nil {
			io.Copy(io.Discard, from)
			from.Close()
		}
		f.near.Store(true)
	})
}

// fileMost is the most bytes a font file may have: no collection comes near it
const fileMost = 1 << 30

// OpenFile opens the face of a file that font.Open takes by index. No pipe nor device is opened, whose
// reading may never end. A file written over in place under its face is glyphs refused or drawn
// wrong, and one put in its place by a new file, as a package is brought up to date, is as it was.
func OpenFile(path string, index int) (*Face, error) { return (&file{path: path}).open(index) }

func (f *file) open(index int) (*Face, error) {
	bytes, free, err := mapped(f.path)
	if err != nil {
		return nil, err
	}
	opened, err := font.Open(bytes, index)
	if err != nil {
		free()
		return nil, err
	}
	runtime.AddCleanup(opened, func(free func()) { free() }, free)
	return &Face{opened, f}, nil
}

// mapped is a file's bytes until they are freed: mapped, or read where the system maps none
func mapped(path string) (file []byte, free func(), err error) {
	f, size, err := regular(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	if file, free = mapFile(f, size); file != nil {
		return file, free, nil
	}
	file, err = io.ReadAll(io.LimitReader(f, int64(size)))
	return file, func() {}, err
}

// regular opens a file a font may be in
func regular(path string) (f *os.File, size int, err error) {
	is := func(info fs.FileInfo, err error) error {
		if err == nil && (!info.Mode().IsRegular() || info.Size() > fileMost) {
			return errors.New("font: no font file")
		}
		size = 0
		if err == nil {
			size = int(info.Size())
		}
		return err
	}
	if err := is(os.Stat(path)); err != nil { // ahead of opening a pipe, which waits for its other end
		return nil, 0, err
	}
	if f, err = os.Open(path); err != nil {
		return nil, 0, err
	}
	if err := is(f.Stat()); err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, size, nil
}
