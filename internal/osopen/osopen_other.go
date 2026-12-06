//go:build !windows

package osopen

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

func reveal(path string, isDir bool) error {
	dir := path
	if !isDir {
		dir = filepath.Dir(path)
	}
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	return exec.Command(opener, dir).Start() // #nosec G204 -- fixed program, path is an argument, not a shell string
}
