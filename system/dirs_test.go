//go:build !windows

package system

import (
	"slices"
	"testing"
)

// The user's own are ahead of the machine's, each once, and what is no whole path is none
func TestTheSystemsDirectoriesAreTheUsersAndThenTheMachines(t *testing.T) {
	for _, c := range []struct {
		home, own, data string
		want            []string
	}{
		{"/home/u", "", "", []string{"/home/u/.local/share/fonts", "/home/u/.fonts", "/usr/local/share/fonts", "/usr/share/fonts"}},
		{"/home/u", "/own", "/nix/share/:here:/usr/share", []string{"/own/fonts", "/home/u/.fonts", "/nix/share/fonts", "/usr/share/fonts", "/usr/local/share/fonts"}},
		{"", "", "", []string{"/usr/local/share/fonts", "/usr/share/fonts"}},
	} {
		t.Setenv("HOME", c.home)
		t.Setenv("XDG_DATA_HOME", c.own)
		t.Setenv("XDG_DATA_DIRS", c.data)
		if got := dirs(); !slices.Equal(got, c.want) {
			t.Errorf("with %q, %q and %q they are %q, want %q", c.home, c.own, c.data, got, c.want)
		}
	}
}
