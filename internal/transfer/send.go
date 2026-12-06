package transfer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/secure"
)

// ChunkSize keeps each chunk inside a single Noise frame.
const ChunkSize = secure.MaxPlain - proto.ChunkHeader

// Send streams files after the receiver accepted. Offsets come from the receiver's Response.
// On a local error the receiver is told to stop, so it keeps its partial files for a later resume.
func Send(ctx context.Context, c *secure.Conn, files []Source, offsets []int64, progress func(int64)) (proto.Done, error) {
	done, err := send(ctx, c, files, offsets, progress)
	var ce *proto.CanceledError
	if err != nil && !errors.As(err, &ce) && ctx.Err() == nil {
		if msg, encErr := proto.Encode(proto.TCancel, proto.Cancel{Reason: err.Error()}); encErr == nil {
			_ = c.WriteMessage(msg)
		}
	}
	return done, err
}

func send(ctx context.Context, c *secure.Conn, files []Source, offsets []int64, progress func(int64)) (proto.Done, error) {
	if len(offsets) != len(files) {
		return proto.Done{}, errors.New("receiver sent the wrong number of offsets")
	}
	result := make(chan error, 1)
	var done proto.Done
	go func() {
		msg, err := c.ReadMessage()
		if err == nil {
			err = proto.Decode(msg, proto.TDone, &done)
		}
		result <- err
	}()
	buf := make([]byte, ChunkSize)
	out := make([]byte, 0, secure.MaxPlain)
	for i, f := range files {
		off := offsets[i]
		if off < 0 || off > f.Meta.Size {
			return proto.Done{}, errors.New("receiver sent an invalid resume offset")
		}
		sum, err := sendFile(ctx, c, i, f, off, buf, out, progress, result)
		if err != nil {
			return proto.Done{}, err
		}
		msg, err := proto.Encode(proto.TFileEnd, proto.FileEnd{Index: i, SHA256: sum})
		if err != nil {
			return proto.Done{}, err
		}
		if err := c.WriteMessage(msg); err != nil {
			return proto.Done{}, err
		}
	}
	select {
	case err := <-result:
		if err != nil {
			return proto.Done{}, err
		}
	case <-ctx.Done():
		return proto.Done{}, ctx.Err()
	}
	if !done.OK {
		return done, fmt.Errorf("the other device could not save the files: %s", done.Reason)
	}
	return done, nil
}

func sendFile(ctx context.Context, c *secure.Conn, index int, f Source, off int64, buf, out []byte, progress func(int64), early chan error) ([]byte, error) {
	fh, err := os.Open(f.AbsPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = fh.Close() }()
	info, err := fh.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() != f.Meta.Size || info.ModTime().UnixNano() != f.Meta.ModTime {
		return nil, fmt.Errorf("%s changed while sending; send it again", f.Meta.Path)
	}
	h := sha256.New()
	if off > 0 {
		if _, err := io.CopyN(h, fh, off); err != nil {
			return nil, err
		}
	}
	pos := off
	for pos < f.Meta.Size {
		select {
		case err := <-early:
			if err == nil {
				err = errors.New("the other device stopped the transfer")
			}
			return nil, err
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		n, err := io.ReadFull(fh, buf[:min(int64(len(buf)), f.Meta.Size-pos)])
		if err != nil {
			return nil, err
		}
		h.Write(buf[:n])
		out = proto.AppendChunk(out[:0], proto.Chunk{Index: uint32(index), Offset: pos, Data: buf[:n]})
		if err := c.WriteMessage(out); err != nil {
			return nil, err
		}
		pos += int64(n)
		if progress != nil {
			progress(int64(n))
		}
	}
	return h.Sum(nil), nil
}
