//go:build windows

package ui

import "golang.org/x/sys/windows"

const instanceMutexName = "Global\\CompensaSingleInstance_v1"

var instanceMutex windows.Handle

func tryAcquireInstanceLock() bool {
	name, err := windows.UTF16PtrFromString(instanceMutexName)
	if err != nil {
		return false
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		return false
	}
	if windows.GetLastError() == windows.ERROR_ALREADY_EXISTS {
		windows.CloseHandle(h)
		return false
	}
	instanceMutex = h
	return true
}

func releaseInstanceLock() {
	if instanceMutex != 0 {
		windows.CloseHandle(instanceMutex)
		instanceMutex = 0
	}
}
