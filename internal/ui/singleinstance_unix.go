//go:build !windows

package ui

import (
	"os"
	"path/filepath"
	"syscall"
)

var instanceLockFile *os.File

func instanceLockPath() string {
	return filepath.Join(filepath.Dir(runtimeFilePath()), "compensa.lock")
}

func tryAcquireInstanceLock() bool {
	path := instanceLockPath()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return false
	}
	instanceLockFile = f
	return true
}

func releaseInstanceLock() {
	if instanceLockFile != nil {
		_ = syscall.Flock(int(instanceLockFile.Fd()), syscall.LOCK_UN)
		_ = instanceLockFile.Close()
		instanceLockFile = nil
	}
}
