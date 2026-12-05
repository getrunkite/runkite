//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package vaultverification_test

import (
	"os"
	"syscall"
)

func publicSidecarOwnership(info os.FileInfo) (bool, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return true, ok && stat.Uid == uint32(os.Getuid())
}
