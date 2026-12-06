//go:build !windows

package transfer

import (
	"errors"
	"os"
)

// renameNoReplace moves src to dst and fails with os.ErrExist if dst already exists.
// Hard links make the check atomic; file systems without them fall back to check-then-rename.
func renameNoReplace(src, dst string) error {
	err := os.Link(src, dst)
	if err == nil {
		return os.Remove(src)
	}
	if errors.Is(err, os.ErrExist) {
		return err
	}
	if _, statErr := os.Lstat(dst); statErr == nil {
		return os.ErrExist
	}
	return os.Rename(src, dst)
}
