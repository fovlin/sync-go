//go:build !windows

package main

import "syscall"

func daemonSys() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
