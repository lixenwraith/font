// Package system opens the font files of the machine a program runs on, mapped where the system can,
// for lixenwraith/font, which itself opens no file.
package system

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"runtime"

	"github.com/lixenwraith/font"
)

// Face is a font.Face of a file. Its glyphs are read from the file as they are asked for, and the
// file is let go once the face is.
type Face struct{ *font.Face }

// fileMost is the most bytes a font file may have: no collection comes near it
const fileMost = 1 << 30

// OpenFile opens the face of a file that font.Open takes by index. No pipe nor device is opened, whose
// reading may never end. A file written over in place under its face is glyphs refused or drawn
// wrong, and one put in its place by a new file, as a package is brought up to date, is as it was.
func OpenFile(path string, index int) (*Face, error) {
	file, free, err := mapped(path)
	if err != nil {
		return nil, err
	}
	opened, err := font.Open(file, index)
	if err != nil {
		free()
		return nil, err
	}
	runtime.AddCleanup(opened, func(free func()) { free() }, free)
	return &Face{opened}, nil
}

// mapped is a file's bytes until they are freed: mapped, or read where the system maps none
func mapped(path string) (file []byte, free func(), err error) {
	if err := regular(os.Stat(path)); err != nil {
		return nil, nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err := regular(info, err); err != nil {
		return nil, nil, err
	}
	if file, free = mapFile(f, int(info.Size())); file != nil {
		return file, free, nil
	}
	file, err = io.ReadAll(io.LimitReader(f, info.Size()))
	return file, func() {}, err
}

// regular refuses what is no file a font may be in
func regular(info fs.FileInfo, err error) error {
	if err == nil && (!info.Mode().IsRegular() || info.Size() > fileMost) {
		return errors.New("font: no font file")
	}
	return err
}
