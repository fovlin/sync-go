package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"

	"acovia.net/sync-go/internal/record"
	"acovia.net/sync-go/internal/tunnel"
)

const chunkSize = 16 * 1024

func runServer(app *App) error {
	listener, err := net.Listen("tcp", listenAddr)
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
			name, err := tunnel.ReceiveHello(conn)
			if err != nil {
				record.Warn(err)
				return
			}
			entry, err := app.serverEntry(name)
			if err != nil {
				record.Warn(err)
				return
			}
			channel, err := tunnel.Wrap(conn, entry.Token)
			if err != nil {
				record.Warn(err)
				return
			}
			if err := serve(entry, channel); err != nil {
				record.Warn(err)
			}
		}()
	}
}

func serve(entry ServerEntry, channel *tunnel.Conn) error {
	files, err := scan(entry.Dir, entry.Ignore)
	if err != nil {
		return err
	}

	manifest := make([]fileInfo, 0, len(files))
	for _, path := range sortedFiles(files) {
		info := files[path]
		manifest = append(manifest, fileInfo{
			Path:  path,
			Mtime: info.ModTime().Unix(),
			Size:  info.Size(),
		})
	}
	if err := channel.WriteJSON(msg{Type: msgManifest, Files: manifest}); err != nil {
		return err
	}

	var hashes msg
	if err := channel.ReadJSON(&hashes); err != nil {
		return err
	}
	if hashes.Type != msgHashes {
		return fmt.Errorf("expected hashes")
	}
	items := make([]hashItem, 0, len(hashes.Items))
	for _, item := range hashes.Items {
		hash := ""
		if _, ok := files[item.Path]; ok {
			hash, err = hashFile(filepath.Join(entry.Dir, filepath.FromSlash(item.Path)))
			if err != nil {
				return err
			}
		}
		items = append(items, hashItem{Path: item.Path, Hash: hash})
	}
	if err := channel.WriteJSON(msg{Type: msgHashes, Items: items}); err != nil {
		return err
	}

	var request msg
	if err := channel.ReadJSON(&request); err != nil {
		return err
	}
	if request.Type != msgRequest {
		return fmt.Errorf("expected request")
	}
	for _, path := range request.Paths {
		info, ok := files[path]
		if !ok {
			continue
		}
		full := filepath.Join(entry.Dir, filepath.FromSlash(path))
		file, err := os.Open(full)
		if err != nil {
			return err
		}
		err = channel.WriteJSON(msg{Type: msgFile, Path: path, Size: info.Size()})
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

	if err := channel.WriteJSON(msg{Type: msgDone}); err != nil {
		return err
	}
	record.Info(entry.Name, "files:", len(request.Paths))
	return nil
}
