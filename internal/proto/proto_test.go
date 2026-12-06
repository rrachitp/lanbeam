package proto

import (
	"bytes"
	"errors"
	"testing"
)

func TestChunkRoundTrip(t *testing.T) {
	c := Chunk{Index: 3, Offset: 1 << 40, Data: []byte("abc")}
	got, err := DecodeChunk(AppendChunk(nil, c))
	if err != nil {
		t.Fatal(err)
	}
	if got.Index != 3 || got.Offset != 1<<40 || !bytes.Equal(got.Data, c.Data) {
		t.Fatalf("got %+v", got)
	}
}

func TestBadChunks(t *testing.T) {
	if _, err := DecodeChunk([]byte{byte(TChunk), 1}); err == nil {
		t.Fatal("short chunk accepted")
	}
	neg := AppendChunk(nil, Chunk{Offset: 0})
	for i := 5; i < 13; i++ {
		neg[i] = 0xFF
	}
	if _, err := DecodeChunk(neg); err == nil {
		t.Fatal("negative offset accepted")
	}
}

func TestDecodeReportsCancel(t *testing.T) {
	msg, _ := Encode(TCancel, Cancel{Reason: "stop"})
	var r Response
	err := Decode(msg, TResponse, &r)
	var ce *CanceledError
	if !errors.As(err, &ce) || ce.Reason != "stop" {
		t.Fatalf("expected CanceledError, got %v", err)
	}
}

func TestDecodeWrongType(t *testing.T) {
	msg, _ := Encode(THello, Hello{Name: "x"})
	var r Response
	if err := Decode(msg, TResponse, &r); err == nil {
		t.Fatal("wrong type accepted")
	}
}
