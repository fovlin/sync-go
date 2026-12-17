package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"acovia.net/sync-go/internal/record"
	"acovia.net/sync-go/internal/tunnel"
)

const (
	chunkSize        = 16 * 1024
	serverMaxWorkers = 64
)

func findEntry(entries ServerConfig, name string) (ServerEntry, error) {
	for _, entry := range entries {
		if entry.Name == name {
			return entry, nil
		}
	}
	return ServerEntry{}, fmt.Errorf("unknown client: %s", name)
}

func safeRel(value string) bool {
	if value == "" || filepath.IsAbs(value) {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(value))
	return clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

func runServer(app *App) error {
	address := net.JoinHostPort(app.Addr, strconv.Itoa(app.Port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	record.Info("listening on", listener.Addr())

	limit := make(chan struct{}, serverMaxWorkers)
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		go func() {
			defer conn.Close()
			name, check, err := tunnel.ReceiveHello(conn)
			if err != nil {
				record.Warn(err)
				return
			}
			entry, err := findEntry(app.Servers, name)
			if err != nil {
				record.Warn("client", name, err)
				return
			}
			channel, err := tunnel.Wrap(conn, entry.Token)
			if err != nil {
				record.Warn("client", name, err)
				return
			}
			record.Info("client", name, "connected")
			if check {
				if err := handleChecks(entry, channel); err != nil {
					record.Warn("client", name, err)
					return
				}
			}
			if err := serve(entry, channel, limit); err != nil {
				record.Warn("client", name, err)
			}
		}()
	}
}

func handleChecks(entry ServerEntry, channel *tunnel.Conn) error {
	for {
		var request msg
		if err := channel.ReadJSON(&request); err != nil {
			return err
		}
		if request.Type != msgCheck {
			return fmt.Errorf("expected check")
		}
		if request.Path == "" {
			return nil
		}
		full := filepath.Join(entry.Dir, filepath.FromSlash(request.Path))
		exists := false
		if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() {
			exists = true
		}
		if err := channel.WriteJSON(msg{Type: msgCheck, Path: request.Path, Exists: exists}); err != nil {
			return err
		}
	}
}

func serve(entry ServerEntry, channel *tunnel.Conn, limit chan struct{}) error {
	var (
		mu       sync.Mutex
		firstErr error
	)
	fail := func(err error) {
		if err == nil {
			return
		}
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
	}
	getErr := func() error {
		mu.Lock()
		defer mu.Unlock()
		return firstErr
	}

	infos := make(chan fileInfo, pipelineSize)
	go func() {
		defer close(infos)
		fail(walk(entry.Dir, entry.Ignore, func(path string, info os.FileInfo) error {
			infos <- fileInfo{Path: path, Mtime: info.ModTime().Unix(), Size: info.Size()}
			return nil
		}))
	}()

	decides := make(chan msg)
	go func() {
		defer close(decides)
		for {
			var decision msg
			if err := channel.ReadJSON(&decision); err != nil {
				fail(err)
				return
			}
			decides <- decision
		}
	}()

	sem := make(chan struct{}, pipelineSize)
	var wg sync.WaitGroup
	st := &stats{}
	infoCount, decideCount := 0, 0
	infoDone := false

	for !(infoDone && decideCount == infoCount) {
		select {
		case item, ok := <-infos:
			if !ok {
				infoDone = true
				continue
			}
			if err := channel.WriteJSON(msg{Type: msgInfo, Path: item.Path, Mtime: item.Mtime, Size: item.Size}); err != nil {
				return err
			}
			infoCount++
		case decision, ok := <-decides:
			if !ok {
				if err := getErr(); err != nil {
					return err
				}
				return fmt.Errorf("client closed connection")
			}
			if decision.Type != msgDecide || !safeRel(decision.Path) {
				fail(fmt.Errorf("unexpected decide"))
				continue
			}
			decideCount++
			wg.Add(1)
			go func(decision msg) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				limit <- struct{}{}
				defer func() { <-limit }()
				if err := sendDecision(entry, channel, decision, st); err != nil {
					fail(err)
				}
			}(decision)
		}
	}

	wg.Wait()
	if err := getErr(); err != nil {
		return err
	}
	if err := channel.WriteJSON(msg{Type: msgDone}); err != nil {
		return err
	}
	unchanged, touches, downloads := st.read()
	record.Info(entry.Name, "downloaded:", downloads, "touched:", touches, "unchanged:", unchanged)
	return nil
}

func sendDecision(entry ServerEntry, channel *tunnel.Conn, decision msg, st *stats) error {
	if decision.Ok {
		st.ok()
		return nil
	}
	if !safeRel(decision.Path) {
		return fmt.Errorf("unsafe path: %s", decision.Path)
	}
	full := filepath.Join(entry.Dir, filepath.FromSlash(decision.Path))
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}

	hash, err := hashFile(full)
	if err != nil {
		return err
	}
	if hash == decision.Hash {
		st.touched()
		return channel.WriteJSON(msg{Type: msgTouch, Path: decision.Path, Mtime: info.ModTime().Unix()})
	}

	st.downloaded()
	return sendFile(channel, full, decision.Path, info.Size(), info.ModTime().Unix())
}

func sendFile(channel *tunnel.Conn, full, path string, size int64, mtime int64) error {
	file, err := os.Open(full)
	if err != nil {
		return err
	}
	defer file.Close()

	return channel.Hold(func(writer tunnel.Writer) error {
		if err := writer.WriteJSON(msg{Type: msgFile, Path: path, Size: size, Mtime: mtime}); err != nil {
			return err
		}
		buffer := make([]byte, chunkSize)
		for {
			read, err := file.Read(buffer)
			if read > 0 {
				if writeErr := writer.WriteBinary(buffer[:read]); writeErr != nil {
					return writeErr
				}
			}
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
		}
	})
}
