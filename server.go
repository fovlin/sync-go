package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"acovia.net/sync-go/internal/record"
	"acovia.net/sync-go/internal/tunnel"
)

const chunkSize = 16 * 1024

func findEntry(entries ServerConfig, name string) (ServerEntry, error) {
	for _, entry := range entries {
		if entry.Name == name {
			return entry, nil
		}
	}
	return ServerEntry{}, fmt.Errorf("unknown client: %s", name)
}

func runServer(entries ServerConfig) error {
	address := net.JoinHostPort(defaultAddr, strconv.Itoa(defaultPort))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	record.Info("listening on", listener.Addr())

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
			entry, err := findEntry(entries, name)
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
			if err := serve(entry, channel); err != nil {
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

func serve(entry ServerEntry, channel *tunnel.Conn) error {
	unchanged, touches, downloads := 0, 0, 0
	err := walk(entry.Dir, entry.Ignore, func(path string, info os.FileInfo) error {
		mtime := info.ModTime().Unix()
		if err := channel.WriteJSON(msg{Type: msgInfo, Path: path, Mtime: mtime, Size: info.Size()}); err != nil {
			return err
		}

		var decision msg
		if err := channel.ReadJSON(&decision); err != nil {
			return err
		}
		if decision.Type != msgDecide || decision.Path != path {
			return fmt.Errorf("unexpected decision for %s", path)
		}
		if decision.Ok {
			unchanged++
			return nil
		}

		full := filepath.Join(entry.Dir, filepath.FromSlash(path))
		hash, err := hashFile(full)
		if err != nil {
			return err
		}
		if hash == decision.Hash {
			touches++
			return channel.WriteJSON(msg{Type: msgTouch, Path: path, Mtime: mtime})
		}

		if err := sendFile(channel, full, path, info.Size(), mtime); err != nil {
			return err
		}
		downloads++
		return nil
	})
	if err != nil {
		return err
	}
	if err := channel.WriteJSON(msg{Type: msgDone}); err != nil {
		return err
	}
	record.Info(entry.Name, "downloaded:", downloads, "touched:", touches, "unchanged:", unchanged)
	return nil
}

func sendFile(channel *tunnel.Conn, full, path string, size int64, mtime int64) error {
	file, err := os.Open(full)
	if err != nil {
		return err
	}
	defer file.Close()

	if err := channel.WriteJSON(msg{Type: msgFile, Path: path, Size: size, Mtime: mtime}); err != nil {
		return err
	}
	buffer := make([]byte, chunkSize)
	for {
		read, err := file.Read(buffer)
		if read > 0 {
			if writeErr := channel.WriteBinary(buffer[:read]); writeErr != nil {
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
}
