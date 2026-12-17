package main

type msg struct {
	Type   string `json:"type"`
	Path   string `json:"path,omitempty"`
	Exists bool   `json:"exists,omitempty"`
	Mtime  int64  `json:"mtime,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Ok     bool   `json:"ok,omitempty"`
	Hash   string `json:"hash,omitempty"`
}

const (
	msgCheck  = "check"
	msgInfo   = "info"
	msgDecide = "decide"
	msgTouch  = "touch"
	msgFile   = "file"
	msgDone   = "done"
)
