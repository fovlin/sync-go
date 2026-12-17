package main

type fileInfo struct {
	Path  string `json:"path"`
	Mtime int64  `json:"mtime"`
	Size  int64  `json:"size"`
}

type hashItem struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
}

type msg struct {
	Type  string     `json:"type"`
	Files []fileInfo `json:"files,omitempty"`
	Items []hashItem `json:"items,omitempty"`
	Paths []string   `json:"paths,omitempty"`
	Path  string     `json:"path,omitempty"`
	Size  int64      `json:"size,omitempty"`
}

const (
	msgManifest = "manifest"
	msgHashes   = "hashes"
	msgRequest  = "request"
	msgFile     = "file"
	msgDone     = "done"
)
