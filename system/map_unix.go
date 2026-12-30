//go:build linux || freebsd

package system

import (
	"os"
	"syscall"
)

// mapFile is the first size bytes of a file mapped, nil where the system does not map it
func mapFile(f *os.File, size int) (file []byte, free func()) {
	file, err := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		return nil, nil
	}
	return file, func() { syscall.Munmap(file) }
}
