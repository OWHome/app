package main

import (
	"golang.org/x/sys/unix"
	"syscall"
)

func restrict() bool {
	if syscall.Chroot(root+"/empty") != nil || syscall.Chdir("/") != nil || syscall.Setgroups(nil) != nil || syscall.Setresgid(65534, 65534, 65534) != nil || syscall.Setresuid(65534, 65534, 65534) != nil {
		return false
	}
	return syscall.Geteuid() == 65534 && syscall.Getegid() == 65534 && unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) == nil
}
func bind(lan string) func(string, string, syscall.RawConn) error {
	return func(_, _ string, raw syscall.RawConn) error {
		var err error
		if e := raw.Control(func(fd uintptr) {
			err = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, lan)
		}); e != nil {
			return e
		}
		return err
	}
}
