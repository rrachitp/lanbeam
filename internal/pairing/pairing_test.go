package pairing_test

import (
	"regexp"
	"testing"

	"github.com/rrachitp/lanbeam/internal/pairing"
	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/testutil"
)

func TestBothSidesGetTheSameCode(t *testing.T) {
	a, b, _, _ := testutil.SecurePair(t)
	ch := make(chan string, 1)
	go func() {
		code, err := pairing.Exchange(b, false)
		if err != nil {
			t.Error(err)
		}
		ch <- code
	}()
	codeA, err := pairing.Exchange(a, true)
	if err != nil {
		t.Fatal(err)
	}
	codeB := <-ch
	if codeA != codeB {
		t.Fatalf("codes differ: %s vs %s", codeA, codeB)
	}
	if !regexp.MustCompile(`^\d{3} \d{3}$`).MatchString(codeA) {
		t.Fatalf("bad code format %q", codeA)
	}
}

func TestCodesDependOnSession(t *testing.T) {
	n1 := make([]byte, 32)
	n2 := make([]byte, 32)
	n2[0] = 1
	if pairing.Code([]byte("session-a"), n1, n2) == pairing.Code([]byte("session-b"), n1, n2) {
		t.Fatal("different sessions gave the same code")
	}
}

func TestWrongRevealIsDetected(t *testing.T) {
	a, b, _, _ := testutil.SecurePair(t)
	go func() {
		msg, _ := proto.Encode(proto.TPairCommit, proto.PairBytes{Value: make([]byte, 32)})
		_ = a.WriteMessage(msg)
		_, _ = a.ReadMessage()
		reveal := make([]byte, 32)
		reveal[0] = 7
		msg, _ = proto.Encode(proto.TPairReveal, proto.PairBytes{Value: reveal})
		_ = a.WriteMessage(msg)
	}()
	if _, err := pairing.Exchange(b, false); err == nil {
		t.Fatal("a reveal that does not match the commitment was accepted")
	}
}
