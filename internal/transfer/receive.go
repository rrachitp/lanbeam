package transfer

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/secure"
)

// PartialDir is the hidden folder inside the download folder that holds incomplete files.
const PartialDir = ".lanbeam-partial"

// Planned is one incoming file.
type Planned struct {
	Meta   proto.FileMeta
	Rel    string
	Part   string
	Offset int64
}

// Plan is the receiver's view of an accepted offer.
type Plan struct {
	Dir   string
	Files []Planned
	Total int64
	Have  int64
}

// Offsets lists the resume offset of each file.
func (p *Plan) Offsets() []int64 {
	out := make([]int64, len(p.Files))
	for i, f := range p.Files {
		out[i] = f.Offset
	}
	return out
}

// ValidateOffer checks an offer's file list without touching the disk.
func ValidateOffer(files []proto.FileMeta) (total int64, err error) {
	if len(files) == 0 || len(files) > MaxFiles {
		return 0, fmt.Errorf("an offer must have between 1 and %d files", MaxFiles)
	}
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		if f.Size < 0 || f.Size > MaxFileSize {
			return 0, fmt.Errorf("%q has an invalid size", f.Path)
		}
		rel, err := SafeRelPath(f.Path)
		if err != nil {
			return 0, fmt.Errorf("%q: %w", f.Path, err)
		}
		key := strings.ToLower(rel)
		if seen[key] {
			return 0, fmt.Errorf("%q is listed twice", f.Path)
		}
		seen[key] = true
		total += f.Size
		if total > MaxFileSize {
			return 0, errors.New("offer is too large")
		}
	}
	return total, nil
}

// NewPlan validates an offer and finds partial files that can be resumed.
func NewPlan(dir string, sender []byte, files []proto.FileMeta) (*Plan, error) {
	total, err := ValidateOffer(files)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, PartialDir), 0o700); err != nil {
		return nil, err
	}
	p := &Plan{Dir: dir, Total: total}
	for _, f := range files {
		rel, _ := SafeRelPath(f.Path)
		part := filepath.Join(dir, PartialDir, partName(sender, f))
		var off int64
		if info, err := os.Lstat(part); err == nil && info.Mode().IsRegular() {
			off = info.Size()
			if off > f.Size {
				off = 0
			}
		}
		p.Have += off
		p.Files = append(p.Files, Planned{Meta: f, Rel: rel, Part: part, Offset: off})
	}
	return p, nil
}

func partName(sender []byte, f proto.FileMeta) string {
	h := sha256.New()
	h.Write(sender)
	h.Write([]byte{0})
	h.Write([]byte(f.Path))
	h.Write([]byte{0})
	h.Write([]byte(strconv.FormatInt(f.Size, 10) + ":" + strconv.FormatInt(f.ModTime, 10)))
	return hex.EncodeToString(h.Sum(nil)[:16]) + ".part"
}

// Reader returns the next message from the peer.
type Reader func() ([]byte, error)

// Receive writes the incoming files. On success it returns the saved paths relative to the plan's folder.
// Partial files are kept on failure so the transfer can be resumed.
func Receive(ctx context.Context, c *secure.Conn, next Reader, p *Plan, progress func(int64)) ([]string, error) {
	if next == nil {
		next = c.ReadMessage
	}
	saved, err := receive(ctx, next, p, progress)
	if err != nil {
		var ce *proto.CanceledError
		if !errors.As(err, &ce) {
			if msg, encErr := proto.Encode(proto.TCancel, proto.Cancel{Reason: err.Error()}); encErr == nil {
				_ = c.WriteMessage(msg)
			}
		}
		return nil, err
	}
	msg, err := proto.Encode(proto.TDone, proto.Done{OK: true, Saved: saved})
	if err != nil {
		return nil, err
	}
	return saved, c.WriteMessage(msg)
}

func receive(ctx context.Context, next Reader, p *Plan, progress func(int64)) ([]string, error) {
	saved := make([]string, 0, len(p.Files))
	for i := range p.Files {
		name, err := receiveFile(ctx, next, p, i, progress)
		if err != nil {
			return nil, err
		}
		saved = append(saved, name)
	}
	return saved, nil
}

func receiveFile(ctx context.Context, next Reader, p *Plan, index int, progress func(int64)) (string, error) {
	f := p.Files[index]
	fh, h, err := openPart(f)
	if err != nil {
		return "", err
	}
	closed := false
	defer func() {
		if !closed {
			_ = fh.Close()
		}
	}()
	pos := f.Offset
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		msg, err := next()
		if err != nil {
			return "", err
		}
		kind, _ := proto.Kind(msg)
		if kind == proto.TChunk {
			ch, err := proto.DecodeChunk(msg)
			if err != nil {
				return "", err
			}
			if int(ch.Index) != index || ch.Offset != pos || pos+int64(len(ch.Data)) > f.Meta.Size {
				return "", errors.New("received data out of order")
			}
			if _, err := fh.Write(ch.Data); err != nil {
				return "", err
			}
			h.Write(ch.Data)
			pos += int64(len(ch.Data))
			if progress != nil {
				progress(int64(len(ch.Data)))
			}
			continue
		}
		var end proto.FileEnd
		if err := proto.Decode(msg, proto.TFileEnd, &end); err != nil {
			return "", err
		}
		if end.Index != index || pos != f.Meta.Size {
			return "", fmt.Errorf("%s ended early", f.Rel)
		}
		if err := fh.Sync(); err != nil {
			return "", err
		}
		closed = true
		if err := fh.Close(); err != nil {
			return "", err
		}
		if subtle.ConstantTimeCompare(end.SHA256, h.Sum(nil)) != 1 {
			_ = os.Remove(f.Part)
			return "", fmt.Errorf("%s failed the integrity check and was discarded", f.Rel)
		}
		return finalize(p.Dir, f)
	}
}

func openPart(f Planned) (*os.File, hash.Hash, error) {
	fh, err := os.OpenFile(f.Part, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, nil, err
	}
	h := sha256.New()
	if f.Offset > 0 {
		if _, err := io.CopyN(h, fh, f.Offset); err != nil {
			_ = fh.Close()
			return nil, nil, err
		}
	}
	if err := fh.Truncate(f.Offset); err != nil {
		_ = fh.Close()
		return nil, nil, err
	}
	if _, err := fh.Seek(f.Offset, io.SeekStart); err != nil {
		_ = fh.Close()
		return nil, nil, err
	}
	return fh, h, nil
}

func finalize(dir string, f Planned) (string, error) {
	target := filepath.Join(dir, f.Rel)
	if !within(dir, target) {
		return "", ErrUnsafePath
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return "", err
	}
	ext := filepath.Ext(target)
	stem := strings.TrimSuffix(target, ext)
	for n := 0; n < 1000; n++ {
		candidate := target
		if n > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		if _, err := os.Lstat(candidate); err == nil {
			continue
		}
		if err := renameNoReplace(f.Part, candidate); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", err
		}
		rel, err := filepath.Rel(dir, candidate)
		if err != nil {
			return "", err
		}
		return filepath.ToSlash(rel), nil
	}
	return "", fmt.Errorf("could not find a free name for %s", f.Rel)
}
