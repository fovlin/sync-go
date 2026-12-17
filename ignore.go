package main

import (
	"path"
	"strings"
)

func ignored(rel string, patterns []string) bool {
	for _, pattern := range patterns {
		pattern = strings.Trim(pattern, "/")
		if pattern == "" {
			continue
		}
		if !strings.Contains(pattern, "/") {
			ok, err := path.Match(pattern, path.Base(rel))
			if (err == nil && ok) || strings.HasPrefix(rel, pattern+"/") {
				return true
			}
			continue
		}
		if matchPath(rel, pattern) || strings.HasPrefix(rel, pattern+"/") {
			return true
		}
	}
	return false
}

func matchPath(rel, pattern string) bool {
	return matchSegments(strings.Split(rel, "/"), strings.Split(pattern, "/"))
}

func matchSegments(segments, parts []string) bool {
	if len(parts) == 0 {
		return len(segments) == 0
	}
	if parts[0] == "**" {
		for index := 0; index <= len(segments); index++ {
			if matchSegments(segments[index:], parts[1:]) {
				return true
			}
		}
		return false
	}
	if len(segments) == 0 {
		return false
	}
	ok, err := path.Match(parts[0], segments[0])
	if err != nil || !ok {
		return false
	}
	return matchSegments(segments[1:], parts[1:])
}
