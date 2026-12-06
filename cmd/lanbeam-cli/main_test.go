package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestUsageAndErrors(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run(nil, strings.NewReader(""), &out, &errb); code != 2 || !strings.Contains(errb.String(), "Usage") {
		t.Fatalf("no args: code %d, %q", code, errb.String())
	}
	errb.Reset()
	if code := run([]string{"--config", t.TempDir(), "explode"}, strings.NewReader(""), &out, &errb); code != 1 || !strings.Contains(errb.String(), "unknown command") {
		t.Fatalf("unknown command: code %d, %q", code, errb.String())
	}
	errb.Reset()
	if code := run([]string{"--config", t.TempDir(), "send", "x"}, strings.NewReader(""), &out, &errb); code != 1 || !strings.Contains(errb.String(), "more arguments") {
		t.Fatalf("missing args: code %d, %q", code, errb.String())
	}
}

func TestIDAndDevices(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	if code := run([]string{"--config", dir, "id"}, strings.NewReader(""), &out, &errb); code != 0 || !strings.Contains(out.String(), "Fingerprint: ") {
		t.Fatalf("id: code %d, %q %q", code, out.String(), errb.String())
	}
	first := out.String()
	out.Reset()
	run([]string{"--config", dir, "id"}, strings.NewReader(""), &out, &errb)
	if out.String() != first {
		t.Fatal("identity changed between runs")
	}
	out.Reset()
	if code := run([]string{"--config", dir, "devices"}, strings.NewReader(""), &out, &errb); code != 0 || !strings.Contains(out.String(), "No paired devices") {
		t.Fatalf("devices: code %d, %q", code, out.String())
	}
}

func TestLooksLikeAddress(t *testing.T) {
	for _, s := range []string{"192.168.1.4", "192.168.1.4:47613", "fe80::1", "den.local"} {
		if !looksLikeAddress(s) {
			t.Errorf("%q should be an address", s)
		}
	}
	for _, s := range []string{"Den PC", "K3F2-9QXA", "K3F2"} {
		if looksLikeAddress(s) {
			t.Errorf("%q should not be an address", s)
		}
	}
}
