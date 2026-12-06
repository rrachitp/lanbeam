package discovery

import (
	"net"
	"testing"
)

func TestBeaconRoundTrip(t *testing.T) {
	self := Peer{ID: "ABCDEFGHJKLMNPQR", Name: "Den PC", Port: 47613}
	p, err := DecodeBeacon(EncodeBeacon(self), net.ParseIP("192.168.1.9"))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != self.ID || p.Name != "Den PC" || p.Port != 47613 || p.Addrs[0] != "192.168.1.9" {
		t.Fatalf("got %+v", p)
	}
}

func TestInvalidBeacons(t *testing.T) {
	cases := []string{
		`{"lanbeam":"1","id":"short","name":"x","port":1}`,
		`{"lanbeam":"1","id":"ABCDEFGHJKLMNPQ0","name":"x","port":1}`,
		`{"lanbeam":"1","id":"ABCDEFGHJKLMNPQR","name":"x","port":70000}`,
		`{"lanbeam":"2","id":"ABCDEFGHJKLMNPQR","name":"x","port":1}`,
		`not json`,
	}
	for _, c := range cases {
		if _, err := DecodeBeacon([]byte(c), net.IPv4(1, 2, 3, 4)); err == nil {
			t.Errorf("accepted %s", c)
		}
	}
}

func TestParseTXT(t *testing.T) {
	p := ParseTXT([]string{"id=ABCDEFGHJKLMNPQR", "name=Lab\x00 box", "v=1", "junk"}, 1234)
	if p.ID != "ABCDEFGHJKLMNPQR" || p.Name != "Lab box" || p.Port != 1234 || !p.Valid() {
		t.Fatalf("got %+v", p)
	}
}
