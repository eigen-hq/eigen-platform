package world

import "syscall"

// detached lets a program outlive the one that started it.
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
