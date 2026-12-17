package main

import (
	"net"
	"os"
	"path/filepath"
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

func TestHelloAndTunnel(t *testing.T) {
	left, right := net.Pipe()
	go func() {
		if err := tunnel.SendHello(left, "test-client", false); err != nil {
			t.Error(err)
		}
	}()
	name, check, err := tunnel.ReceiveHello(right)
	if err != nil {
		t.Fatal(err)
	}
	if name != "test-client" || check {
		t.Fatalf("unexpected hello: %q %v", name, check)
	}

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
		if err := a.WriteJSON(map[string]string{"type": "hello"}); err != nil {
			t.Error(err)
		}
		if err := a.WriteBinary([]byte("hello tunnel")); err != nil {
			t.Error(err)
		}
	}()

	var got map[string]string
	if err := b.ReadJSON(&got); err != nil {
		t.Fatal(err)
	}
	if got["type"] != "hello" {
		t.Fatalf("unexpected message: %v", got)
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

func TestLoadApp(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config"), 0755); err != nil {
		t.Fatal(err)
	}
	client := `{"name":"c1","token":"secret","interval":"5m"}`
	if err := os.WriteFile(filepath.Join(root, "config", "sync.json"), []byte(client), 0644); err != nil {
		t.Fatal(err)
	}
	app, err := LoadApp(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if app.IsServer || app.Config.Name != "c1" || app.Config.Interval != "5m" {
		t.Fatalf("unexpected client app: %+v", app)
	}
	if app.Dir != filepath.Join(root, "data") {
		t.Fatalf("unexpected dir: %s", app.Dir)
	}

	servers := `[{"name":"c1","dir":"shared","token":"secret"}]`
	if err := os.WriteFile(filepath.Join(root, "config", "sync.json"), []byte(servers), 0644); err != nil {
		t.Fatal(err)
	}
	app, err = LoadApp(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if !app.IsServer || len(app.Servers) != 1 || app.Servers[0].Dir != filepath.Join(root, "shared") {
		t.Fatalf("unexpected server app: %+v", app)
	}
}
