package system

import (
	"os"
	"syscall"
	"unsafe"
)

// mapFile is the first size bytes of a file mapped, nil where the system does not map it
func mapFile(f *os.File, size int) (file []byte, free func()) {
	section, err := syscall.CreateFileMapping(syscall.Handle(f.Fd()), nil, syscall.PAGE_READONLY, 0, uint32(size), nil)
	if err != nil {
		return nil, nil
	}
	defer syscall.CloseHandle(section) // the view holds it
	at, err := syscall.MapViewOfFile(section, syscall.FILE_MAP_READ, 0, 0, uintptr(size))
	if err != nil {
		return nil, nil
	}
	// The address is of no memory of Go's, which vet cannot know of a uintptr
	return unsafe.Slice(*(**byte)(unsafe.Pointer(&at)), size), func() { syscall.UnmapViewOfFile(at) }
}
