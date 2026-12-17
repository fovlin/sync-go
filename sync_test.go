package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"acovia.net/sync-go/internal/tunnel"
)

func TestDaemonArgs(t *testing.T) {
	got := daemonArgs("/bin/sync-go", "x.json", true)
	want := []string{"/bin/sync-go", "run", "-c", "x.json", "--now"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestLockAndRunning(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	path, port, err := workspaceLock()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "lock.pid" || port < lockPortBase || port >= lockPortBase+lockPortRange {
		t.Fatalf("unexpected lock: %s %d", path, port)
	}

	lock, err := acquire()
	if err != nil {
		t.Fatal(err)
	}
	pid, running, err := isRunning()
	if err != nil || !running || pid != os.Getpid() {
		t.Fatalf("unexpected lock state: %d %v %v", pid, running, err)
	}
	if _, err := acquire(); !errors.Is(err, errLocked) {
		t.Fatalf("expected errLocked, got %v", err)
	}
	if err := lock.release(); err != nil {
		t.Fatal(err)
	}
	if _, running, err := isRunning(); err != nil || running {
		t.Fatalf("lock still held: %v %v", running, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("pid file not removed: %v", err)
	}
}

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
	path := filepath.Join(root, "config", "sync.json")

	client := `{"role":"client","items":[{"name":"c1","token":"secret","interval":"5m"},` +
		`{"name":"c2","token":"secret","interval":"5m"}]}`
	if err := os.WriteFile(path, []byte(client), 0644); err != nil {
		t.Fatal(err)
	}
	app, err := LoadApp(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if app.Role != "client" || len(app.Clients) != 2 || len(app.Servers) != 0 || app.Clients[0].Name != "c1" {
		t.Fatalf("unexpected client app: %+v", app)
	}
	if app.Clients[0].Dir != filepath.Join(root, "data") {
		t.Fatalf("unexpected dir: %s", app.Clients[0].Dir)
	}

	server := `{"role":"server","addr":"0.0.0.0","port":12080,"items":[{"name":"c1","dir":"shared","token":"secret"}]}`
	if err := os.WriteFile(path, []byte(server), 0644); err != nil {
		t.Fatal(err)
	}
	app, err = LoadApp(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if app.Role != "server" || app.Addr != "0.0.0.0" || app.Port != 12080 ||
		len(app.Clients) != 0 || len(app.Servers) != 1 || app.Servers[0].Dir != filepath.Join(root, "shared") {
		t.Fatalf("unexpected server app: %+v", app)
	}
}
