package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"acovia.net/sync-go/internal/record"
	"acovia.net/sync-go/internal/tunnel"
)

const (
	chunkSize        = 16 * 1024
	serverMaxWorkers = 64
)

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
			name, err := tunnel.ReceiveHello(conn)
			if err != nil {
				record.Warn(err)
				return
			}
			entry, ok := app.Servers[name]
			if !ok {
				record.Warn("client", name, fmt.Errorf("unknown client"))
				return
			}
			channel, err := tunnel.Wrap(conn, entry.Token)
			if err != nil {
				record.Warn("client", name, err)
				return
			}
			record.Info("client", name, "connected")
			if err := serve(entry, channel, limit); err != nil {
				record.Warn("client", name, err)
			}
		}()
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

	incoming := make(chan msg)
	go func() {
		defer close(incoming)
		for {
			var message msg
			if err := channel.ReadJSON(&message); err != nil {
				fail(err)
				return
			}
			incoming <- message
		}
	}()

	infos := make(chan fileInfo, pipelineSize)
	go func() {
		defer close(infos)
		fail(walk(entry.Dir, entry.Ignore, func(path string, info os.FileInfo) error {
			infos <- fileInfo{Path: path, Mtime: info.ModTime().Unix(), Size: info.Size()}
			return nil
		}))
	}()

	sem := make(chan struct{}, pipelineSize)
	var wg sync.WaitGroup
	st := &stats{}
	infoCount, decideCount, checks, endCount := 0, 0, 0, 0
	infoDone, commandsEnd := false, false

	for !(infoDone && decideCount == infoCount && commandsEnd) {
		select {
		case item, ok := <-infos:
			if !ok {
				infoDone = true
				continue
			}
			if err := sendInfo(channel, item); err != nil {
				return err
			}
			infoCount++

		case message, ok := <-incoming:
			if !ok {
				if err := getErr(); err != nil {
					return err
				}
				return fmt.Errorf("connection closed")
			}
			switch message.Type {
			case msgCheck:
				if err := enqueueCheck(entry, channel, message.Path, sem, limit, &wg, fail); err != nil {
					return err
				}
				checks++
			case msgDecide:
				if err := enqueueDecision(entry, channel, message, sem, limit, &wg, st, &decideCount, fail); err != nil {
					return err
				}
			case msgEnd:
				commandsEnd = true
				endCount = int(message.Size)
			default:
				fail(fmt.Errorf("unexpected message: %s", message.Type))
			}
		}
	}

	wg.Wait()
	if err := getErr(); err != nil {
		return err
	}
	if endCount != checks {
		return fmt.Errorf("check count mismatch: %d != %d", endCount, checks)
	}
	if err := channel.WriteJSON(msg{Type: msgDone}); err != nil {
		return err
	}
	unchanged, touches, downloads := st.read()
	record.Info(entry.Name, "downloaded:", downloads, "touched:", touches, "unchanged:", unchanged)
	return nil
}

func sendInfo(channel *tunnel.Conn, item fileInfo) error {
	return channel.WriteJSON(msg{Type: msgInfo, Path: item.Path, Mtime: item.Mtime, Size: item.Size})
}

func enqueueCheck(entry ServerEntry, channel *tunnel.Conn, path string, sem, limit chan struct{}, wg *sync.WaitGroup, fail func(error)) error {
	if !safeRel(path) {
		return fmt.Errorf("unsafe path: %s", path)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		sem <- struct{}{}
		defer func() { <-sem }()
		limit <- struct{}{}
		defer func() { <-limit }()
		if err := handleCheck(entry, channel, path); err != nil {
			fail(err)
		}
	}()
	return nil
}

func handleCheck(entry ServerEntry, channel *tunnel.Conn, path string) error {
	full := filepath.Join(entry.Dir, filepath.FromSlash(path))
	passed := false
	if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() {
		passed = true
	}
	return channel.WriteJSON(msg{Type: msgChecked, Path: path, Passed: passed})
}

func enqueueDecision(entry ServerEntry, channel *tunnel.Conn, decision msg, sem, limit chan struct{}, wg *sync.WaitGroup, st *stats, count *int, fail func(error)) error {
	if !safeRel(decision.Path) {
		return fmt.Errorf("unsafe path: %s", decision.Path)
	}
	(*count)++
	wg.Add(1)
	go func() {
		defer wg.Done()
		sem <- struct{}{}
		defer func() { <-sem }()
		limit <- struct{}{}
		defer func() { <-limit }()
		if err := sendDecision(entry, channel, decision, st); err != nil {
			fail(err)
		}
	}()
	return nil
}

func sendDecision(entry ServerEntry, channel *tunnel.Conn, decision msg, st *stats) error {
	if decision.Ok {
		st.ok()
		return nil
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
