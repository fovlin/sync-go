//go:build !windows

package main

import "syscall"

func signal(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}
