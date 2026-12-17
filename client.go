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
	interval, err := app.duration()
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
	address := net.JoinHostPort(app.Addr, strconv.Itoa(app.Port))
	channel, err := tunnel.Dial(address, app.Token)
	if err != nil {
		return err
	}
	defer channel.Close()

	if err := channel.WriteJSON(msg{Type: msgHello, Name: app.Name}); err != nil {
		return err
	}
	var probe msg
	if err := channel.ReadJSON(&probe); err != nil {
		return err
	}
	if probe.Type != msgProbe {
		return fmt.Errorf("expected probe from server")
	}

	indexPath, err := clientIndexPath()
	if err != nil {
		return err
	}
	index, err := loadIndex(indexPath)
	if err != nil {
		return err
	}
	files, err := scan(app.Dir, app.Ignore)
	if err != nil {
		return err
	}

	pending := map[string]bool{}
	for _, path := range probe.Paths {
		pending[path] = true
	}
	for path, info := range files {
		if index[path] != info.ModTime().UnixNano() {
			pending[path] = true
		}
	}
	for path := range index {
		if _, ok := files[path]; !ok {
			pending[path] = true
		}
	}

	paths := make([]string, 0, len(pending))
	for path := range pending {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	items := make([]hashItem, 0, len(paths))
	for _, path := range paths {
		full := filepath.Join(app.Dir, filepath.FromSlash(path))
		info, err := os.Stat(full)
		if err != nil {
			if os.IsNotExist(err) {
				items = append(items, hashItem{Path: path})
				continue
			}
			return err
		}
		hash, err := hashFile(full)
		if err != nil {
			return err
		}
		items = append(items, hashItem{Path: path, Hash: hash, Size: info.Size()})
	}
	if err := channel.WriteJSON(msg{Type: msgHashes, Items: items}); err != nil {
		return err
	}

	for {
		var message msg
		if err := channel.ReadJSON(&message); err != nil {
			return err
		}
		switch message.Type {
		case msgFile:
			if err := receiveFile(app, channel, message.Path, message.Size); err != nil {
				return err
			}
			full := filepath.Join(app.Dir, filepath.FromSlash(message.Path))
			info, err := os.Stat(full)
			if err != nil {
				return err
			}
			index[message.Path] = info.ModTime().UnixNano()

		case msgDelete:
			if app.Delete {
				for _, path := range message.Paths {
					full := filepath.Join(app.Dir, filepath.FromSlash(path))
					if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
						return err
					}
					delete(index, path)
				}
			}

		case msgDone:
			for _, item := range items {
				full := filepath.Join(app.Dir, filepath.FromSlash(item.Path))
				info, err := os.Stat(full)
				if err != nil {
					if os.IsNotExist(err) {
						delete(index, item.Path)
						continue
					}
					return err
				}
				index[item.Path] = info.ModTime().UnixNano()
			}
			return saveIndex(indexPath, index)

		default:
			return fmt.Errorf("unexpected message: %s", message.Type)
		}
	}
}

func receiveFile(app *App, channel *tunnel.Conn, path string, size int64) error {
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
	return os.Rename(tmp, full)
}
