package main

import (
	"path/filepath"
	"strings"
	"sync"
)

const pipelineSize = 64

func safeRel(value string) bool {
	if value == "" || filepath.IsAbs(value) {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(value))
	return clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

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
	Passed bool   `json:"passed,omitempty"`
	Mtime  int64  `json:"mtime,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Ok     bool   `json:"ok,omitempty"`
	Hash   string `json:"hash,omitempty"`
}

const (
	msgCheck   = "check"
	msgChecked = "checked"
	msgInfo    = "info"
	msgDecide  = "decide"
	msgTouch   = "touch"
	msgFile    = "file"
	msgEnd     = "end"
	msgDone    = "done"
)
