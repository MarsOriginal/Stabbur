package main

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func lockStoreFile(file *os.File) error {
	err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return errStoreInUse
	}
	return err
}

func availableUploadBytes(root *os.Root) (uint64, error) {
	dir, err := windows.UTF16PtrFromString(root.Name())
	if err != nil {
		return 0, err
	}
	var available uint64
	err = windows.GetDiskFreeSpaceEx(dir, &available, nil, nil)
	return available, err
}
