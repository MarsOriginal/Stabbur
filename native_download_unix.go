//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
)

func systemDownloads() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("desktop download not supported on this platform")
	}
	out, err := exec.Command("/usr/bin/osascript", "-e", "POSIX path of (path to downloads folder from user domain)").Output()
	return strings.TrimSuffix(string(out), "\n"), err
}

func systemReveal(path string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("desktop reveal not supported on this platform")
	}
	return exec.Command("/usr/bin/open", "-R", path).Run()
}

func nativeFileKey(f *os.File) (string, error) {
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Ino == 0 {
		return "", errors.New("file identity unavailable")
	}
	return fmt.Sprintf("%x-%x-%s", stat.Dev, stat.Ino, birthIdentity(info)), nil
}

func syncDownloadDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
