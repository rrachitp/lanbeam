// Package transfer streams files over a secure session with resume and integrity checks.
package transfer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/rrachitp/lanbeam/internal/proto"
)

// Limits on offers.
const (
	MaxFiles     = 10000
	MaxFileSize  = int64(1) << 44
	maxDepth     = 32
	maxComponent = 200
)

// ErrUnsafePath is returned for paths that cannot be saved safely.
var ErrUnsafePath = errors.New("unsafe file name")

var reserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// SafeRelPath turns a peer-supplied path into a relative path that is safe on Windows and Unix.
// Separators are '/', and each part is cleaned; ".", ".." and empty parts are rejected.
func SafeRelPath(p string) (string, error) {
	if p == "" || !utf8.ValidString(p) || strings.ContainsRune(p, '\\') || strings.HasPrefix(p, "/") {
		return "", ErrUnsafePath
	}
	parts := strings.Split(p, "/")
	if len(parts) > maxDepth {
		return "", ErrUnsafePath
	}
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		c, err := cleanComponent(part)
		if err != nil {
			return "", err
		}
		clean = append(clean, c)
	}
	return filepath.Join(clean...), nil
}

func cleanComponent(s string) (string, error) {
	if s == "" || s == "." || s == ".." {
		return "", ErrUnsafePath
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 0x20 || r == 0x7f:
			continue
		case strings.ContainsRune(`<>:"|?*`, r):
			b.WriteRune('_')
		case r == '\u202e' || r == '\u202d' || r == '\u200e' || r == '\u200f':
			continue
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	if out == "" || out == "." || out == ".." {
		return "", ErrUnsafePath
	}
	base := strings.ToUpper(out)
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if reserved[strings.TrimSpace(base)] {
		out = "_" + out
	}
	if len(out) > maxComponent {
		ext := path.Ext(out)
		if len(ext) > 20 {
			ext = ""
		}
		cut := maxComponent - len(ext)
		for cut > 0 && !utf8.RuneStart(out[cut]) {
			cut--
		}
		out = out[:cut] + ext
	}
	return out, nil
}

// within reports whether target is inside dir.
func within(dir, target string) bool {
	rel, err := filepath.Rel(dir, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// Source is a local file to send.
type Source struct {
	Meta    proto.FileMeta
	AbsPath string
}

// Collect expands files and folders into a flat list. Folders keep their name as the first path part.
// Symbolic links are skipped so a folder cannot leak files from elsewhere.
func Collect(paths []string) ([]Source, error) {
	var out []Source
	seen := map[string]bool{}
	add := func(abs, rel string, info fs.FileInfo) error {
		if len(out) >= MaxFiles {
			return fmt.Errorf("more than %d files", MaxFiles)
		}
		rel = filepath.ToSlash(rel)
		if seen[rel] {
			return nil
		}
		seen[rel] = true
		out = append(out, Source{AbsPath: abs, Meta: proto.FileMeta{Path: rel, Size: info.Size(), ModTime: info.ModTime().UnixNano()}})
		return nil
	}
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(abs)
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		if !info.IsDir() {
			if info.Mode().IsRegular() {
				if err := add(abs, filepath.Base(abs), info); err != nil {
					return nil, err
				}
			}
			continue
		}
		root := filepath.Dir(abs)
		err = filepath.WalkDir(abs, func(fp string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			rel, err := filepath.Rel(root, fp)
			if err != nil {
				return err
			}
			return add(fp, rel, fi)
		})
		if err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, errors.New("nothing to send: no regular files found")
	}
	return out, nil
}
