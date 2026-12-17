package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"acovia.net/sync-go/internal/record"
	"acovia.net/sync-go/internal/tunnel"
)

func runClient(app *App, now bool) error {
	interval, err := app.Config.duration()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(app.Dir, 0755); err != nil {
		return err
	}
	if !now {
		record.Info("first sync in", interval.String())
		time.Sleep(interval)
	}
	for {
		if err := syncOnce(app); err != nil {
			record.Warn(err)
		}
		time.Sleep(interval)
	}
}

func syncOnce(app *App) error {
	address := net.JoinHostPort(app.Config.Addr, strconv.Itoa(app.Config.Port))
	conn, err := net.Dial("tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := tunnel.SendHello(conn, app.Config.Name); err != nil {
		return err
	}
	channel, err := tunnel.Wrap(conn, app.Config.Token)
	if err != nil {
		return err
	}
	defer channel.Close()

	var manifest msg
	if err := channel.ReadJSON(&manifest); err != nil {
		return err
	}
	if manifest.Type != msgManifest {
		return fmt.Errorf("expected manifest")
	}
	serverFiles := map[string]fileInfo{}
	for _, file := range manifest.Files {
		serverFiles[file.Path] = file
	}

	local, err := scan(app.Dir, app.Config.Ignore)
	if err != nil {
		return err
	}

	pending := []string{}
	for path, remote := range serverFiles {
		current, ok := local[path]
		if !ok || current.Size() != remote.Size || current.ModTime().Unix() != remote.Mtime {
			pending = append(pending, path)
		}
	}
	sort.Strings(pending)

	items := make([]hashItem, 0, len(pending))
	for _, path := range pending {
		hash := ""
		if _, ok := local[path]; ok {
			hash, err = hashFile(filepath.Join(app.Dir, filepath.FromSlash(path)))
			if err != nil {
				return err
			}
		}
		items = append(items, hashItem{Path: path, Hash: hash})
	}
	if err := channel.WriteJSON(msg{Type: msgHashes, Items: items}); err != nil {
		return err
	}

	var response msg
	if err := channel.ReadJSON(&response); err != nil {
		return err
	}
	if response.Type != msgHashes {
		return fmt.Errorf("expected hashes")
	}
	serverHashes := map[string]string{}
	for _, item := range response.Items {
		serverHashes[item.Path] = item.Hash
	}

	requests := []string{}
	for _, item := range items {
		if serverHashes[item.Path] != item.Hash {
			requests = append(requests, item.Path)
		}
	}
	if err := channel.WriteJSON(msg{Type: msgRequest, Paths: requests}); err != nil {
		return err
	}

	for {
		var message msg
		if err := channel.ReadJSON(&message); err != nil {
			return err
		}
		switch message.Type {
		case msgFile:
			remote, ok := serverFiles[message.Path]
			if !ok {
				return fmt.Errorf("unexpected file: %s", message.Path)
			}
			if err := receiveFile(app, channel, message.Path, message.Size, remote.Mtime); err != nil {
				return err
			}

		case msgDone:
			if app.Config.Delete {
				for path := range local {
					if _, ok := serverFiles[path]; !ok {
						full := filepath.Join(app.Dir, filepath.FromSlash(path))
						if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
							return err
						}
					}
				}
			}
			return nil

		default:
			return fmt.Errorf("unexpected message: %s", message.Type)
		}
	}
}

func receiveFile(app *App, channel *tunnel.Conn, path string, size int64, mtime int64) error {
	full := filepath.Join(app.Dir, filepath.FromSlash(path))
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
