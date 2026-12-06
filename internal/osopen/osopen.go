// Package osopen shows files and folders in the system file manager.
package osopen

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Inside reports whether target is base itself or inside it.
func Inside(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	return err == nil && !filepath.IsAbs(rel) && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Reveal opens the folder containing path and selects it when the platform supports that.
func Reveal(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\"\x00") {
		return errors.New("invalid path")
	}
	return reveal(path, info.IsDir())
}
