//go:build !linux && !freebsd && !windows

package system

import "os"

func mapFile(*os.File, int) (file []byte, free func()) { return nil, nil }
