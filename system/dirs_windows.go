package system

import (
	"os"
	"path/filepath"
)

// dirs is where fonts are: the user's, then the machine's
func dirs() (dirs []string) {
	if own := os.Getenv("LOCALAPPDATA"); own != "" {
		dirs = append(dirs, filepath.Join(own, `Microsoft\Windows\Fonts`))
	}
	if windows := os.Getenv("WINDIR"); windows != "" {
		dirs = append(dirs, filepath.Join(windows, "Fonts"))
	}
	return dirs
}
