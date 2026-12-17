package main

import "sync"

const pipelineSize = 64

type stats struct {
	mu        sync.Mutex
	unchanged int
	touches   int
	downloads int
}

func (s *stats) ok() {
	s.mu.Lock()
	s.unchanged++
	s.mu.Unlock()
}

func (s *stats) touched() {
	s.mu.Lock()
	s.touches++
	s.mu.Unlock()
}

func (s *stats) downloaded() {
	s.mu.Lock()
	s.downloads++
	s.mu.Unlock()
}

func (s *stats) read() (int, int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unchanged, s.touches, s.downloads
}

type fileInfo struct {
	Path  string `json:"path"`
	Mtime int64  `json:"mtime"`
	Size  int64  `json:"size"`
}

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
