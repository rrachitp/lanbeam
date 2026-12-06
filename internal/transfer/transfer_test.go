package transfer

import (
	"bytes"
	"context"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rrachitp/lanbeam/internal/identity"
	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/secure"
	"github.com/rrachitp/lanbeam/internal/testutil"
)

func metas(paths ...string) []proto.FileMeta {
	out := make([]proto.FileMeta, len(paths))
	for i, p := range paths {
		out[i] = proto.FileMeta{Path: p, Size: 1}
	}
	return out
}

func writeRandom(t *testing.T, path string, n int) []byte {
	t.Helper()
	data := make([]byte, n)
	_, _ = rand.Read(data)
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, data, 0o644))
	return data
}

type result struct {
	saved []string
	err   error
}

// run sends sources from a to b and returns what each side reported.
func run(t *testing.T, a, b *secure.Conn, sources []Source, dest string) (proto.Done, result, error) {
	t.Helper()
	metasOf := make([]proto.FileMeta, len(sources))
	for i, s := range sources {
		metasOf[i] = s.Meta
	}
	plan, err := NewPlan(dest, b.RemoteKey(), metasOf)
	if err != nil {
		t.Fatal(err)
	}
	ch := make(chan result, 1)
	go func() {
		saved, err := Receive(context.Background(), b, nil, plan, nil)
		ch <- result{saved, err}
	}()
	done, sendErr := Send(context.Background(), a, sources, plan.Offsets(), nil)
	res := <-ch
	return done, res, sendErr
}

func TestSendAndReceiveFolder(t *testing.T) {
	src := t.TempDir()
	big := writeRandom(t, filepath.Join(src, "pics", "big.bin"), 3*ChunkSize+17)
	small := writeRandom(t, filepath.Join(src, "pics", "deep", "small.txt"), 10)
	must(t, os.WriteFile(filepath.Join(src, "pics", "empty.txt"), nil, 0o644))
	sources, err := Collect([]string{filepath.Join(src, "pics")})
	must(t, err)
	a, b, _, _ := testutil.SecurePair(t)
	dest := t.TempDir()
	done, res, err := run(t, a, b, sources, dest)
	must(t, err)
	must(t, res.err)
	if !done.OK || len(done.Saved) != 3 {
		t.Fatalf("done = %+v", done)
	}
	assertFile(t, filepath.Join(dest, "pics", "big.bin"), big)
	assertFile(t, filepath.Join(dest, "pics", "deep", "small.txt"), small)
	assertFile(t, filepath.Join(dest, "pics", "empty.txt"), nil)
	entries, _ := os.ReadDir(filepath.Join(dest, PartialDir))
	if len(entries) != 0 {
		t.Fatalf("partial files left behind: %d", len(entries))
	}
}

func TestExistingFilesAreNotOverwritten(t *testing.T) {
	src := t.TempDir()
	data := writeRandom(t, filepath.Join(src, "report.pdf"), 100)
	dest := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dest, "report.pdf"), []byte("keep me"), 0o644))
	sources, _ := Collect([]string{filepath.Join(src, "report.pdf")})
	a, b, _, _ := testutil.SecurePair(t)
	_, res, err := run(t, a, b, sources, dest)
	must(t, err)
	must(t, res.err)
	assertFile(t, filepath.Join(dest, "report.pdf"), []byte("keep me"))
	assertFile(t, filepath.Join(dest, "report (1).pdf"), data)
}

// cutConn closes the connection after limit bytes have been written.
type cutConn struct {
	net.Conn
	mu    sync.Mutex
	limit int
}

func (c *cutConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limit <= 0 {
		_ = c.Close()
		return 0, net.ErrClosed
	}
	if len(p) > c.limit {
		n, _ := c.Conn.Write(p[:c.limit])
		c.limit = 0
		_ = c.Close()
		return n, net.ErrClosed
	}
	c.limit -= len(p)
	return c.Conn.Write(p)
}

func TestInterruptedTransferResumes(t *testing.T) {
	src := t.TempDir()
	data := writeRandom(t, filepath.Join(src, "movie.bin"), 10*ChunkSize)
	sources, _ := Collect([]string{filepath.Join(src, "movie.bin")})
	dest := t.TempDir()
	ia, _ := identity.Generate()
	ib, _ := identity.Generate()

	ra, rb := testutil.TCPPair(t)
	cut := &cutConn{Conn: ra, limit: 1 << 30}
	a, b, _, _ := testutil.SecureOver(t, cut, rb, ia, ib)
	cut.mu.Lock()
	cut.limit = 4*ChunkSize + 1000
	cut.mu.Unlock()
	_ = b.SetDeadline(time.Now().Add(5 * time.Second))
	_, res, sendErr := run(t, a, b, sources, dest)
	if sendErr == nil || res.err == nil {
		t.Fatal("expected the first attempt to fail")
	}

	plan, err := NewPlan(dest, ia.Key.Public, []proto.FileMeta{sources[0].Meta})
	must(t, err)
	if plan.Have < 3*int64(ChunkSize) || plan.Have >= int64(len(data)) {
		t.Fatalf("expected a partial file, have %d bytes", plan.Have)
	}

	ra2, rb2 := testutil.TCPPair(t)
	a2, b2, _, _ := testutil.SecureOver(t, ra2, rb2, ia, ib)
	_, res, err = run(t, a2, b2, sources, dest)
	must(t, err)
	must(t, res.err)
	assertFile(t, filepath.Join(dest, "movie.bin"), data)
}

func TestCorruptPartialFileFailsIntegrityCheck(t *testing.T) {
	src := t.TempDir()
	writeRandom(t, filepath.Join(src, "doc.bin"), 2*ChunkSize)
	sources, _ := Collect([]string{filepath.Join(src, "doc.bin")})
	dest := t.TempDir()
	a, b, _, _ := testutil.SecurePair(t)
	plan, err := NewPlan(dest, b.RemoteKey(), []proto.FileMeta{sources[0].Meta})
	must(t, err)
	must(t, os.WriteFile(plan.Files[0].Part, bytes.Repeat([]byte{0xAA}, 1000), 0o600))
	_, res, _ := run(t, a, b, sources, dest)
	if res.err == nil || !strings.Contains(res.err.Error(), "integrity") {
		t.Fatalf("expected an integrity error, got %v", res.err)
	}
	if _, err := os.Stat(filepath.Join(dest, "doc.bin")); err == nil {
		t.Fatal("a corrupt file was saved")
	}
}

func TestFileChangedDuringSendIsReported(t *testing.T) {
	src := t.TempDir()
	path := filepath.Join(src, "notes.txt")
	writeRandom(t, path, 100)
	sources, _ := Collect([]string{path})
	writeRandom(t, path, 200)
	a, b, _, _ := testutil.SecurePair(t)
	_, _, err := run(t, a, b, sources, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("expected a changed-file error, got %v", err)
	}
}

func assertFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: content differs (%d vs %d bytes)", path, len(got), len(want))
	}
}
