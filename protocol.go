package main

type hashItem struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

type msg struct {
	Type    string     `json:"type"`
	Name    string     `json:"name,omitempty"`
	Path    string     `json:"path,omitempty"`
	Paths   []string   `json:"paths,omitempty"`
	Deletes []string   `json:"deletes,omitempty"`
	Items   []hashItem `json:"items,omitempty"`
	Size    int64      `json:"size,omitempty"`
}

const (
	msgHello  = "hello"
	msgProbe  = "probe"
	msgHashes = "hashes"
	msgFile   = "file"
	msgDelete = "delete"
	msgDone   = "done"
)
