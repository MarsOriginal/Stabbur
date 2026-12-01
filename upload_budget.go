package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"sync"
)

const maxUploads = 4
const spareDiskBytes uint64 = 64 << 20

var errStoreInUse = errors.New("This folder is already open in another Stabbur host.")
var errUploadBusy = errors.New("Too many uploads are in progress. Try again in a moment.")
var errDiskFull = errors.New("There is not enough free space in the shared folder.")
var errDiskUnknown = errors.New("Available space in the shared folder could not be checked.")
var errUploadWrite = errors.New("writing the staged upload failed")

type uploadBudget struct {
	mu        sync.Mutex
	available func() (uint64, error)
	active    int
	pending   uint64 // bytes this host has promised, but has not written yet
}

type uploadReservation struct {
	budget    *uploadBudget
	remaining uint64
}

func (budget *uploadBudget) begin(size uint64, replay bool) (*uploadReservation, error) {
	budget.mu.Lock()
	defer budget.mu.Unlock()
	if budget.active >= maxUploads {
		return nil, errUploadBusy
	}
	if replay {
		// Receipt verification streams directly into a hash, without a disk copy.
		size = 0
	} else {
		free, err := budget.available()
		if err != nil {
			return nil, errDiskUnknown
		}
		if free < spareDiskBytes || budget.pending > free-spareDiskBytes || size > free-spareDiskBytes-budget.pending {
			return nil, errDiskFull
		}
	}
	budget.active++
	budget.pending += size
	return &uploadReservation{budget: budget, remaining: size}, nil
}

func (reservation *uploadReservation) release() {
	budget := reservation.budget
	budget.mu.Lock()
	defer budget.mu.Unlock()
	budget.active--
	budget.pending -= reservation.remaining
}

// Track writes separately from errors reading the request body. ENOSPC with
// a short write must be reported as a storage failure, not an interrupted send.
type uploadFileWriter struct {
	file        io.Writer
	reservation *uploadReservation
	err         error
}

func sameStagedFile(root *os.Root, name string, original fs.FileInfo) bool {
	now, err := root.Lstat(name)
	return err == nil && now.Mode().IsRegular() && os.SameFile(original, now)
}

func copyUploadBody(file io.Writer, body io.Reader, size int64, reservation *uploadReservation, digest io.Writer) (int64, error) {
	staged := &uploadFileWriter{file: file, reservation: reservation}
	var dest io.Writer = staged
	if digest != nil {
		dest = io.MultiWriter(staged, digest)
	}
	n, err := copyLarge(dest, io.LimitReader(body, size+1))
	if staged.err != nil {
		return n, errUploadWrite
	}
	if err != nil {
		return n, err
	}
	if n != size {
		return n, io.ErrUnexpectedEOF
	}
	return n, nil
}

func (w *uploadFileWriter) Write(p []byte) (int, error) {
	n, err := w.file.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	w.err = err
	reservation := w.reservation
	budget := reservation.budget
	budget.mu.Lock()
	consumed := min(uint64(n), reservation.remaining)
	reservation.remaining -= consumed
	budget.pending -= consumed
	budget.mu.Unlock()
	return n, err
}
