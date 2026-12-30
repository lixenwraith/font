//go:build !windows

package system

import (
	"os"
	"path/filepath"
	"slices"
)

// dirs is where fonts are, as fontconfig has it by itself: the user's, then the machine's
func dirs() (dirs []string) {
	add := func(dir ...string) {
		if path := filepath.Join(dir...); filepath.IsAbs(dir[0]) && !slices.Contains(dirs, path) {
			dirs = append(dirs, path)
		}
	}
	home, data := os.Getenv("HOME"), os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local/share")
	}
	add(data, "fonts")
	add(home, ".fonts")
	for _, data := range append(filepath.SplitList(os.Getenv("XDG_DATA_DIRS")), "/usr/local/share", "/usr/share") {
		add(data, "fonts")
	}
	return dirs
}
