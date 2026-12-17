package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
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
			record.Warn("sync:", err)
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
	if err := tunnel.SendHello(conn, app.Config.Name, app.Config.Delete); err != nil {
		return err
	}
	channel, err := tunnel.Wrap(conn, app.Config.Token)
	if err != nil {
		return err
	}
	defer channel.Close()
	record.Info("syncing to", address, "as", app.Config.Name)

	deletes := 0
	if app.Config.Delete {
		var err error
		deletes, err = checkDeletions(app, channel)
		if err != nil {
			return err
		}
	}

	unchanged, touches, downloads := 0, 0, 0
	for {
		var message msg
		if err := channel.ReadJSON(&message); err != nil {
			return err
		}
		switch message.Type {
		case msgInfo:
			ok, err := decide(app, channel, message)
			if err != nil {
				return err
			}
			if ok {
				unchanged++
			}
		case msgTouch:
			full := filepath.Join(app.Dir, filepath.FromSlash(message.Path))
			stamp := time.Unix(message.Mtime, 0)
			if err := os.Chtimes(full, stamp, stamp); err != nil {
				return err
			}
			touches++
		case msgFile:
			if err := receiveFile(app, channel, message.Path, message.Size, message.Mtime); err != nil {
				return err
			}
			downloads++
		case msgDone:
			record.Info("done", "downloaded:", downloads, "touched:", touches,
				"unchanged:", unchanged, "deleted:", deletes)
			return nil
		default:
			return fmt.Errorf("unexpected message: %s", message.Type)
		}
	}
}

func checkDeletions(app *App, channel *tunnel.Conn) (int, error) {
	deletes := 0
	err := walk(app.Dir, app.Config.Ignore, func(path string, _ os.FileInfo) error {
		if err := channel.WriteJSON(msg{Type: msgCheck, Path: path}); err != nil {
			return err
		}
		var reply msg
		if err := channel.ReadJSON(&reply); err != nil {
			return err
		}
		if reply.Type != msgCheck || reply.Path != path {
			return fmt.Errorf("unexpected check reply for %s", path)
		}
		if !reply.Exists {
			if err := os.Remove(filepath.Join(app.Dir, filepath.FromSlash(path))); err != nil {
				return err
			}
			deletes++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if err := channel.WriteJSON(msg{Type: msgCheck, Path: ""}); err != nil {
		return 0, err
	}
	return deletes, nil
}

func decide(app *App, channel *tunnel.Conn, info msg) (bool, error) {
	full := filepath.Join(app.Dir, filepath.FromSlash(info.Path))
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
