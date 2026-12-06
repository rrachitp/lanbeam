// Package proto defines the messages exchanged inside a secure session.
package proto

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
)

// Version is the protocol version announced in Hello.
const Version = 1

// Type identifies a message.
type Type byte

// Message types.
const (
	THello Type = iota + 1
	THelloAck
	TPairCommit
	TPairNonce
	TPairReveal
	TPairResult
	TOffer
	TResponse
	TChunk
	TFileEnd
	TDone
	TCancel
)

// Purposes for Hello.
const (
	PurposeProbe = "probe"
	PurposePair  = "pair"
	PurposeSend  = "send"
)

// Hello is the first message from the connecting side.
type Hello struct {
	Version int    `json:"v"`
	Name    string `json:"name"`
	Port    int    `json:"port"`
	Purpose string `json:"purpose"`
}

// HelloAck answers Hello.
type HelloAck struct {
	Version int    `json:"v"`
	Name    string `json:"name"`
	Port    int    `json:"port"`
	Trusted bool   `json:"trusted"`
	Error   string `json:"error,omitempty"`
}

// PairBytes carries a commitment or a nonce.
type PairBytes struct {
	Value []byte `json:"value"`
}

// PairResult tells the peer whether its user confirmed the code.
type PairResult struct {
	Accepted bool `json:"accepted"`
}

// FileMeta describes one file of an offer. Path uses forward slashes.
type FileMeta struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
}

// Offer proposes files or a text snippet.
type Offer struct {
	TransferID string     `json:"id"`
	Files      []FileMeta `json:"files,omitempty"`
	Text       string     `json:"text,omitempty"`
}

// Response accepts or declines an offer. Offsets give the resume point for each file.
type Response struct {
	Accepted bool    `json:"accepted"`
	Offsets  []int64 `json:"offsets,omitempty"`
	Reason   string  `json:"reason,omitempty"`
}

// FileEnd closes a file with the SHA-256 of its full contents.
type FileEnd struct {
	Index  int    `json:"index"`
	SHA256 []byte `json:"sha256"`
}

// Done reports the receiver's final result for each file.
type Done struct {
	OK     bool     `json:"ok"`
	Saved  []string `json:"saved,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// Cancel aborts a transfer.
type Cancel struct {
	Reason string `json:"reason"`
}

// Chunk is a slice of file data.
type Chunk struct {
	Index  uint32
	Offset int64
	Data   []byte
}

// ChunkHeader is the number of bytes before Data in an encoded chunk.
const ChunkHeader = 1 + 4 + 8

// Encode marshals a control message.
func Encode(t Type, v any) ([]byte, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return append([]byte{byte(t)}, body...), nil
}

// AppendChunk encodes a chunk into dst.
func AppendChunk(dst []byte, c Chunk) []byte {
	dst = append(dst, byte(TChunk))
	dst = binary.BigEndian.AppendUint32(dst, c.Index)
	dst = binary.BigEndian.AppendUint64(dst, uint64(c.Offset))
	return append(dst, c.Data...)
}

// Kind returns the message type of an encoded message.
func Kind(msg []byte) (Type, error) {
	if len(msg) == 0 {
		return 0, errors.New("proto: empty message")
	}
	return Type(msg[0]), nil
}

// Decode unmarshals a control message, checking its type.
func Decode(msg []byte, want Type, v any) error {
	t, err := Kind(msg)
	if err != nil {
		return err
	}
	if t == TCancel && want != TCancel {
		var c Cancel
		_ = json.Unmarshal(msg[1:], &c)
		return &CanceledError{Reason: c.Reason}
	}
	if t != want {
		return fmt.Errorf("proto: expected message %d, got %d", want, t)
	}
	return json.Unmarshal(msg[1:], v)
}

// DecodeChunk parses a chunk. Data aliases msg.
func DecodeChunk(msg []byte) (Chunk, error) {
	if len(msg) < ChunkHeader || Type(msg[0]) != TChunk {
		return Chunk{}, errors.New("proto: bad chunk")
	}
	off := int64(binary.BigEndian.Uint64(msg[5:13]))
	if off < 0 {
		return Chunk{}, errors.New("proto: negative offset")
	}
	return Chunk{Index: binary.BigEndian.Uint32(msg[1:5]), Offset: off, Data: msg[ChunkHeader:]}, nil
}

// CanceledError is returned when the peer cancels.
type CanceledError struct{ Reason string }

func (e *CanceledError) Error() string {
	if e.Reason == "" {
		return "canceled by the other device"
	}
	return "canceled by the other device: " + e.Reason
}
