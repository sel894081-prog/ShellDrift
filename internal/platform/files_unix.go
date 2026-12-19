//go:build !windows

// Package platform isolates filesystem identity and access checks.
package platform

import (
	"fmt"
	"os"
	"syscall"
)

func OpenRegular(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

func Identity(_ string, info os.FileInfo) (string, error) {
	stat := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino), nil
}

func MakePrivateDir(path string) error { return os.MkdirAll(path, 0700) }

func Private(_ string, info os.FileInfo) bool {
	return info.Mode().Perm()&0077 == 0 && int(info.Sys().(*syscall.Stat_t).Uid) == os.Geteuid()
}

func RetryReplace(error) bool { return false }
