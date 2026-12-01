package main

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// Read and write the actual opened files. Other extended attributes may
// describe Finder display preferences and do not belong to the new copy.
func preserveDownloadOrigin(source, target *os.File) error {
	const attr = "com.apple.quarantine"
	n, err := unix.Fgetxattr(int(source.Fd()), attr, nil)
	if errors.Is(err, unix.ENOATTR) || errors.Is(err, unix.ENOTSUP) {
		return nil
	}
	if err != nil {
		return err
	}
	if n > 1024*1024 {
		return errors.New("quarantine attribute is too large")
	}
	data := make([]byte, n)
	if n > 0 {
		n, err = unix.Fgetxattr(int(source.Fd()), attr, data)
		if err != nil {
			return err
		}
	}
	return unix.Fsetxattr(int(target.Fd()), attr, data[:n], 0)
}
