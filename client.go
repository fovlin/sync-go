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
	if err := tunnel.SendHello(conn, config.Name); err != nil {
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

	slots := make(chan struct{}, pipelineSize)
	for index := 0; index < pipelineSize; index++ {
		slots <- struct{}{}
	}
	sem := make(chan struct{}, pipelineSize)
	var wg sync.WaitGroup
	st := &stats{}
	deletes := 0

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := sendCommands(config, channel, slots, config.Delete); err != nil {
			fail(err)
		}
	}()

	for {
		var message msg
		if err := channel.ReadJSON(&message); err != nil {
			if workerErr := getErr(); workerErr != nil {
				return workerErr
			}
			return err
		}
		switch message.Type {
		case msgChecked:
			if err := applyChecked(config, message, slots, &deletes); err != nil {
				return err
			}
		case msgInfo:
			if err := enqueueDecide(config, channel, message, sem, &wg, st, fail); err != nil {
				return err
			}
		case msgTouch:
			if err := applyTouch(config, message, st); err != nil {
				return err
			}
		case msgFile:
			if err := receiveFile(config, channel, message.Path, message.Size, message.Mtime, st); err != nil {
				return err
			}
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

func sendCommands(config *Config, channel *tunnel.Conn, slots chan struct{}, deleteEnabled bool) error {
	sent := 0
	if deleteEnabled {
		err := walk(config.Dir, config.Ignore, func(path string, _ os.FileInfo) error {
			<-slots
			sent++
			return channel.WriteJSON(msg{Type: msgCheck, Path: path})
		})
		if err != nil {
			return err
		}
	}
	return channel.WriteJSON(msg{Type: msgEnd, Size: int64(sent)})
}

func applyChecked(config *Config, message msg, slots chan struct{}, deletes *int) error {
	if !safeRel(message.Path) {
		return fmt.Errorf("unsafe path: %s", message.Path)
	}
	if !message.Passed {
		full := filepath.Join(config.Dir, filepath.FromSlash(message.Path))
		if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
			return err
		}
		(*deletes)++
	}
	slots <- struct{}{}
	return nil
}

func enqueueDecide(config *Config, channel *tunnel.Conn, info msg, sem chan struct{}, wg *sync.WaitGroup, st *stats, fail func(error)) error {
	if !safeRel(info.Path) {
		return fmt.Errorf("unsafe path: %s", info.Path)
	}
	wg.Add(1)
	go func() {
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
	}()
	return nil
}

func applyTouch(config *Config, message msg, st *stats) error {
	if !safeRel(message.Path) {
		return fmt.Errorf("unsafe path: %s", message.Path)
	}
	full := filepath.Join(config.Dir, filepath.FromSlash(message.Path))
	stamp := time.Unix(message.Mtime, 0)
	if err := os.Chtimes(full, stamp, stamp); err != nil {
		return err
	}
	st.touched()
	return nil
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

func receiveFile(config *Config, channel *tunnel.Conn, path string, size int64, mtime int64, st *stats) error {
	if !safeRel(path) {
		return fmt.Errorf("unsafe path: %s", path)
	}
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
	if err := os.Chtimes(full, stamp, stamp); err != nil {
		return err
	}
	st.downloaded()
	return nil
}
