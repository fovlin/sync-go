package main

import (
	"net"
	"testing"

	"acovia.net/sync-go/internal/tunnel"
)

func TestIgnored(t *testing.T) {
	patterns := []string{"*.tmp", "logs/**", "cache"}
	cases := map[string]bool{
		"a.txt":          false,
		"a.tmp":          true,
		"logs/x.log":     true,
		"logs/sub/x.log": true,
		"cache/a":        true,
		"other/a.tmp":    true,
	}
	for path, want := range cases {
		if got := ignored(path, patterns); got != want {
			t.Errorf("ignored(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestTunnelRoundtrip(t *testing.T) {
	left, right := net.Pipe()
	a, err := tunnel.Wrap(left, "secret")
	if err != nil {
		t.Fatal(err)
	}
	b, err := tunnel.Wrap(right, "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	defer b.Close()

	go func() {
		if err := a.WriteJSON(msg{Type: msgHello, Name: "test"}); err != nil {
			t.Error(err)
		}
		if err := a.WriteBinary([]byte("hello tunnel")); err != nil {
			t.Error(err)
		}
	}()

	var got msg
	if err := b.ReadJSON(&got); err != nil {
		t.Fatal(err)
	}
	if got.Type != msgHello || got.Name != "test" {
		t.Fatalf("unexpected message: %+v", got)
	}

	buffer := make([]byte, 5)
	data := make([]byte, 0, 12)
	for len(data) < 12 {
		n, err := b.ReadBinary(buffer)
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, buffer[:n]...)
	}
	if string(data) != "hello tunnel" {
		t.Fatalf("unexpected binary: %q", data)
	}
}
