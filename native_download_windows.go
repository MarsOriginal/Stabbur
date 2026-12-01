package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The shell's known-folder lookup follows Downloads when the user relocates it.
var downloadShell = windows.NewLazySystemDLL("shell32.dll")
var downloadCOM = windows.NewLazySystemDLL("ole32.dll")

func systemDownloads() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
}

// Pin the base file without FILE_SHARE_DELETE, so opening an ADS by its
// pathname cannot accidentally access a renamed or substituted file.
func pinForOriginStream(file *os.File) (*os.File, error) {
	pin, err := os.Open(file.Name())
	if err != nil {
		return nil, err
	}
	opened, err1 := file.Stat()
	pinned, err2 := pin.Stat()
	if err1 != nil || err2 != nil || !os.SameFile(opened, pinned) {
		pin.Close()
		return nil, errors.New("file changed during provenance copy")
	}
	return pin, nil
}

func preserveDownloadOrigin(source, target *os.File) error {
	sourcePin, err := pinForOriginStream(source)
	if err != nil {
		return err
	}
	defer sourcePin.Close()
	const zone = ":Zone.Identifier"
	input, err := os.Open(source.Name() + zone)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.ERROR_INVALID_NAME) {
		return nil
	}
	if err != nil {
		return err
	}
	defer input.Close()
	targetPin, err := pinForOriginStream(target)
	if err != nil {
		return err
	}
	defer targetPin.Close()
	output, err := os.OpenFile(target.Name()+zone, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(output, input)
	if err == nil {
		err = output.Sync()
	}
	closeErr := output.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// Pass the PIDL for the saved item itself and a zero child count. Explorer
// then opens its parent and selects that item, without executing its contents.
func systemReveal(path string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := downloadCOM.NewProc("CoInitializeEx").Call(0, 2) // COINIT_APARTMENTTHREADED
	if int32(hr) < 0 {
		return fmt.Errorf("COM initialization failed: %x", uint32(hr))
	}
	defer downloadCOM.NewProc("CoUninitialize").Call()
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var item uintptr
	hr, _, _ = downloadShell.NewProc("SHParseDisplayName").Call(uintptr(unsafe.Pointer(ptr)), 0, uintptr(unsafe.Pointer(&item)), 0, 0)
	if int32(hr) < 0 || item == 0 {
		return fmt.Errorf("shell item unavailable: %x", uint32(hr))
	}
	defer downloadCOM.NewProc("CoTaskMemFree").Call(item)
	hr, _, _ = downloadShell.NewProc("SHOpenFolderAndSelectItems").Call(item, 0, 0, 0)
	if int32(hr) < 0 {
		return fmt.Errorf("Explorer selection failed: %x", uint32(hr))
	}
	return nil
}

func nativeFileKey(f *os.File) (string, error) {
	var id syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &id); err != nil {
		return "", err
	}
	if id.FileIndexHigh == 0 && id.FileIndexLow == 0 {
		return "", errors.New("file identity unavailable")
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", id.VolumeSerialNumber, id.FileIndexHigh, id.FileIndexLow, id.CreationTime.HighDateTime, id.CreationTime.LowDateTime), nil
}

// Go's windows file handles do not support syncing a directory. The staged
// data and private receipt themselves are flushed before publication.
func syncDownloadDirectory(string) error { return nil }
