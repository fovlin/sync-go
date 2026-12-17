package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"acovia.net/sync-go/internal/record"
	"acovia.net/sync-go/internal/tunnel"
)

func runClient(config *Config, now bool) error {
	interval, err := config.duration()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(config.Dir, 0755); err != nil {
		return err
	}
	if !now {
		record.Info("first sync in", interval.String())
		time.Sleep(interval)
	}
	for {
		if err := syncOnce(config); err != nil {
			record.Warn("sync:", err)
		}
		time.Sleep(interval)
	}
}

func syncOnce(config *Config) error {
	address := net.JoinHostPort(config.Addr, strconv.Itoa(config.Port))
	conn, err := net.Dial("tcp", address)
	if err != nil {
		return err
	}
	if err := tunnel.SendHello(conn, config.Name, config.Delete); err != nil {
		conn.Close()
		return err
	}
	channel, err := tunnel.Wrap(conn, config.Token)
	if err != nil {
		conn.Close()
		return err
	}
	defer channel.Close()
	record.Info("syncing to", address, "as", config.Name)

	deletes := 0
	if config.Delete {
		deletes, err = checkDeletions(config, channel)
		if err != nil {
			return err
		}
	}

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

	sem := make(chan struct{}, pipelineSize)
	var wg sync.WaitGroup
	st := &stats{}

	for {
		var message msg
		if err := channel.ReadJSON(&message); err != nil {
			if workerErr := getErr(); workerErr != nil {
				return workerErr
			}
			return err
		}
		switch message.Type {
		case msgInfo:
			if !safeRel(message.Path) {
				return fmt.Errorf("unsafe path: %s", message.Path)
			}
			wg.Add(1)
			go func(info msg) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				ok, err := decide(config, channel, info)
				if err != nil {
					fail(err)
					return
				}
				if ok {
					st.ok()
				}
			}(message)

		case msgTouch:
			if !safeRel(message.Path) {
				return fmt.Errorf("unsafe path: %s", message.Path)
			}
			full := filepath.Join(config.Dir, filepath.FromSlash(message.Path))
			stamp := time.Unix(message.Mtime, 0)
			if err := os.Chtimes(full, stamp, stamp); err != nil {
				return err
			}
			st.touched()

		case msgFile:
			if !safeRel(message.Path) {
				return fmt.Errorf("unsafe path: %s", message.Path)
			}
			if err := receiveFile(config, channel, message.Path, message.Size, message.Mtime); err != nil {
				return err
			}
			st.downloaded()

		case msgDone:
			wg.Wait()
			if err := getErr(); err != nil {
				return err
			}
			unchanged, touches, downloads := st.read()
			record.Info("done", "downloaded:", downloads, "touched:", touches,
				"unchanged:", unchanged, "deleted:", deletes)
			return nil

		default:
			return fmt.Errorf("unexpected message: %s", message.Type)
		}
	}
}

func checkDeletions(config *Config, channel *tunnel.Conn) (int, error) {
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

	paths := make(chan string, pipelineSize)
	go func() {
		defer close(paths)
		fail(walk(config.Dir, config.Ignore, func(path string, _ os.FileInfo) error {
			paths <- path
			return nil
		}))
	}()

	pending := map[string]bool{}
	pathsDone := false
	deletes := 0

	for !(pathsDone && len(pending) == 0) {
		if len(pending) == 0 && !pathsDone {
			path, ok := <-paths
			if !ok {
				pathsDone = true
				continue
			}
			pending[path] = true
			if err := channel.WriteJSON(msg{Type: msgCheck, Path: path}); err != nil {
				return 0, err
			}
			continue
		}
		for !pathsDone && len(pending) < pipelineSize {
			select {
			case path, ok := <-paths:
				if !ok {
					pathsDone = true
					break
				}
				pending[path] = true
				if err := channel.WriteJSON(msg{Type: msgCheck, Path: path}); err != nil {
					return 0, err
				}
			default:
			}
		}
		if len(pending) == 0 {
			continue
		}

		var reply msg
		if err := channel.ReadJSON(&reply); err != nil {
			return 0, err
		}
		if reply.Type != msgCheck || !pending[reply.Path] {
			fail(fmt.Errorf("unexpected check reply for %s", reply.Path))
			continue
		}
		delete(pending, reply.Path)
		if !reply.Exists {
			if err := os.Remove(filepath.Join(config.Dir, filepath.FromSlash(reply.Path))); err != nil {
				return 0, err
			}
			deletes++
		}
	}

	if err := getErr(); err != nil {
		return 0, err
	}
	if err := channel.WriteJSON(msg{Type: msgCheck, Path: ""}); err != nil {
		return 0, err
	}
	return deletes, nil
}

func decide(config *Config, channel *tunnel.Conn, info msg) (bool, error) {
	full := filepath.Join(config.Dir, filepath.FromSlash(info.Path))
	current, err := os.Stat(full)
	if err == nil && current.Size() == info.Size && current.ModTime().Unix() == info.Mtime {
		return true, channel.WriteJSON(msg{Type: msgDecide, Path: info.Path, Ok: true})
	}
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}

	hash := ""
	if err == nil {
		hash, err = hashFile(full)
		if err != nil {
			return false, err
		}
	}
	return false, channel.WriteJSON(msg{Type: msgDecide, Path: info.Path, Hash: hash})
}

func receiveFile(config *Config, channel *tunnel.Conn, path string, size int64, mtime int64) error {
	full := filepath.Join(config.Dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		return err
	}
	tmp := full + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return err
	}

	buffer := make([]byte, chunkSize)
	remaining := size
	for remaining > 0 {
		want := int64(len(buffer))
		if want > remaining {
			want = remaining
		}
		read, err := channel.ReadBinary(buffer[:want])
		if read > 0 {
			if _, writeErr := file.Write(buffer[:read]); writeErr != nil {
				file.Close()
				os.Remove(tmp)
				return writeErr
			}
			remaining -= int64(read)
		}
		if err != nil {
			file.Close()
			os.Remove(tmp)
			return err
		}
	}
	if err := file.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, full); err != nil {
		return err
	}
	stamp := time.Unix(mtime, 0)
	return os.Chtimes(full, stamp, stamp)
}
