package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"acovia.net/sync-go/internal/record"
	"acovia.net/sync-go/internal/tunnel"
)

const chunkSize = 16 * 1024

func runServer(app *App) error {
	address := net.JoinHostPort(app.Addr, strconv.Itoa(app.Port))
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
			channel, err := tunnel.Wrap(conn, app.Token)
			if err != nil {
				conn.Close()
				record.Warn(err)
				return
			}
			defer channel.Close()
			if err := serve(app, channel); err != nil {
				record.Warn(err)
			}
		}()
	}
}

func serve(app *App, channel *tunnel.Conn) error {
	var hello msg
	if err := channel.ReadJSON(&hello); err != nil {
		return err
	}
	if hello.Type != msgHello || !safeName(hello.Name) {
		return fmt.Errorf("invalid hello from client")
	}

	indexPath, err := serverIndexPath(hello.Name)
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

	suspects := []string{}
	for _, path := range sortedFiles(files) {
		if index[path] != files[path].ModTime().UnixNano() {
			suspects = append(suspects, path)
		}
	}
	deletes := []string{}
	for path := range index {
		if _, ok := files[path]; !ok {
			deletes = append(deletes, path)
		}
	}
	sort.Strings(deletes)
	if !app.Delete {
		deletes = nil
	}

	if err := channel.WriteJSON(msg{Type: msgProbe, Paths: suspects, Deletes: deletes}); err != nil {
		return err
	}

	var response msg
	if err := channel.ReadJSON(&response); err != nil {
		return err
	}
	if response.Type != msgHashes {
		return fmt.Errorf("expected hashes from client")
	}

	transfers := []hashItem{}
	for _, item := range response.Items {
		info, ok := files[item.Path]
		if !ok {
			continue
		}
		index[item.Path] = info.ModTime().UnixNano()

		full := filepath.Join(app.Dir, filepath.FromSlash(item.Path))
		hash, err := hashFile(full)
		if err != nil {
			return err
		}
		if hash != item.Hash {
			transfers = append(transfers, item)
		}
	}

	for _, item := range transfers {
		full := filepath.Join(app.Dir, filepath.FromSlash(item.Path))
		file, err := os.Open(full)
		if err != nil {
			return err
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			return err
		}
		err = channel.WriteJSON(msg{Type: msgFile, Path: item.Path, Size: info.Size()})
		if err != nil {
			file.Close()
			return err
		}

		buffer := make([]byte, chunkSize)
		for {
			read, err := file.Read(buffer)
			if read > 0 {
				if writeErr := channel.WriteBinary(buffer[:read]); writeErr != nil {
					file.Close()
					return writeErr
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				file.Close()
				return err
			}
		}
		file.Close()
	}

	if len(deletes) > 0 {
		if err := channel.WriteJSON(msg{Type: msgDelete, Paths: deletes}); err != nil {
			return err
		}
	}

	if err := channel.WriteJSON(msg{Type: msgDone}); err != nil {
		return err
	}
	if err := saveIndex(indexPath, index); err != nil {
		return err
	}

	record.Info("synced", hello.Name, "files:", len(transfers))
	return nil
}
