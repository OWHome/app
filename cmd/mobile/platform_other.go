//go:build !linux

package main

import "syscall"

func restrict() bool { return false }
func bind(string) func(string, string, syscall.RawConn) error {
	return func(string, string, syscall.RawConn) error { return syscall.EPERM }
}
