package transfer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/testutil"
)

// BenchmarkTransfer measures encrypted, hashed, fsynced throughput over loopback TCP.
func BenchmarkTransfer(b *testing.B) {
	const size = 256 << 20
	src := filepath.Join(b.TempDir(), "data.bin")
	f, err := os.Create(src)
	if err != nil {
		b.Fatal(err)
	}
	buf := make([]byte, 1<<20)
	for i := range buf {
		buf[i] = byte(i * 31)
	}
	for i := 0; i < size/len(buf); i++ {
		_, _ = f.Write(buf)
	}
	_ = f.Close()
	sources, err := Collect([]string{src})
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(size)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		dest := b.TempDir()
		a, r, _, _ := testutil.SecurePair(b)
		plan, err := NewPlan(dest, r.RemoteKey(), []proto.FileMeta{sources[0].Meta})
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		done := make(chan error, 1)
		go func() {
			_, err := Receive(context.Background(), r, nil, plan, nil)
			done <- err
		}()
		if _, err := Send(context.Background(), a, sources, plan.Offsets(), nil); err != nil {
			b.Fatal(err)
		}
		if err := <-done; err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		_ = a.Close()
		_ = r.Close()
	}
}
