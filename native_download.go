package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const refreshDownload = "Refresh the file list and try downloading again."
const unavailableDownloads = "The Downloads folder is unavailable."
const saveDownloadFailed = "The copy could not be saved to Downloads."
const staleDownload = "The saved copy was moved or changed. Download it again."
const revealDownloadFailed = "The file manager could not show the saved copy."

var nativeReceiptID = regexp.MustCompile(`^[A-Za-z0-9_-]{32}$`)
var errSharedFileChanged = errors.New("shared file changed during copy")

type nativeReceipt struct {
	Directory string
	Name      string
	Identity  string
	Bytes     int64
	Modified  time.Time
}

type saveFileRequest struct {
	storedFile
	Scope string `json:"scope"`
}

type saveFileResult struct {
	Receipt   string `json:"receipt"`
	SavedName string `json:"savedName"`
}

// The caller must authenticate the local host before reaching either operation.
func (d *desktop) nativeDownload(w http.ResponseWriter, r *http.Request) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.stopping.Load() {
		problem(w, 503, "Sharing stopped")
		return
	}
	s := d.active
	scope := s.downloadScope("host", savedDevice{})
	ledger := filepath.Join(d.config, "downloads-"+scope)
	if r.URL.Path == "/api/local/reveal" {
		var request struct{ Receipt string }
		if !bodyJSON(w, r, &request) {
			return
		}
		d.showSavedCopy(w, ledger, request.Receipt)
		return
	}
	request := saveFileRequest{storedFile: storedFile{Size: -1}}
	if !bodyJSON(w, r, &request) {
		return
	}
	if !allowedName(request.Name) || request.Size < 0 || request.Modified.IsZero() {
		problem(w, 400, refreshDownload)
		return
	}
	if request.Scope != scope {
		problem(w, 409, refreshDownload)
		return
	}
	input, initial, err := s.openStoredFile(request.Name)
	if err != nil {
		problem(w, 409, refreshDownload)
		return
	}
	defer input.Close()
	if !request.matches(initial) {
		problem(w, 409, refreshDownload)
		return
	}
	downloads, err := d.openDownloads()
	if err != nil {
		problem(w, 507, unavailableDownloads)
		return
	}
	defer downloads.Close()
	res, err := d.copyToDownloads(r.Context(), downloads, ledger, request, input, initial)
	switch {
	case errors.Is(err, context.Canceled):
		problem(w, 409, "The download was cancelled.")
	case errors.Is(err, errSharedFileChanged):
		problem(w, 409, refreshDownload)
	case err != nil:
		problem(w, 507, saveDownloadFailed)
	default:
		reply(w, 201, res)
	}
}

func (d *desktop) openDownloads() (*os.Root, error) {
	resolve := d.downloadDirectory
	if resolve == nil {
		resolve = systemDownloads
	}
	path, err := resolve()
	if err != nil || !filepath.IsAbs(path) {
		return nil, errors.New("invalid downloads directory")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	return os.OpenRoot(real)
}

type cancelReader struct {
	ctx    context.Context
	reader io.Reader
}

func (c cancelReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.reader.Read(p)
}

func (d *desktop) copyToDownloads(ctx context.Context, dest *os.Root, ledger string, request saveFileRequest, input *os.File, initial fs.FileInfo) (saveFileResult, error) {
	var empty saveFileResult
	nonce, err := secureToken(18)
	if err != nil {
		return empty, err
	}
	// Reuse upload recovery's exact ownership records for abandoned download
	// parts. The private journal is keyed to the destination on this computer.
	key := sha256.Sum256([]byte(dest.Name()))
	parts := &store{root: dest, partsIndex: filepath.Join(d.config, fmt.Sprintf(".download-parts-%x", key[:16]))}
	d.downloadRecovery.Do(parts.recoverParts)
	tempName := ".stabbur-part-" + nonce
	tmp, err := dest.OpenFile(tempName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return empty, err
	}
	owned, err := tmp.Stat()
	if err != nil {
		_ = tmp.Close()
		return empty, err
	}
	var journal string
	defer func() {
		_ = tmp.Close()
		if info, e := dest.Lstat(tempName); e == nil && info.Mode().IsRegular() && os.SameFile(owned, info) {
			if dest.Remove(tempName) == nil && journal != "" {
				_ = os.Remove(journal)
			}
		}
	}()
	journal, err = parts.recordPartial(nonce, tmp)
	if err != nil {
		return empty, err
	}
	// The limit prevents a changing source from turning a finite download into
	// an unbounded copy. The final stat also catches replacement or truncation.
	n, err := copyLarge(tmp, cancelReader{ctx, io.LimitReader(input, request.Size)})
	if err != nil {
		return empty, err
	}
	current, pathErr := d.active.root.Lstat(request.Name)
	after, statErr := input.Stat()
	if pathErr != nil || statErr != nil || !visibleRegularFile(current) || !os.SameFile(initial, current) || !request.matches(current) || !request.matches(after) || n != request.Size {
		return empty, errSharedFileChanged
	}
	if err := preserveDownloadOrigin(input, tmp); err != nil {
		return empty, err
	}
	if err := tmp.Sync(); err != nil {
		return empty, err
	}
	id, err := nativeFileKey(tmp)
	if err != nil {
		return empty, err
	}
	if err := tmp.Close(); err != nil {
		return empty, err
	}
	written, err := dest.Lstat(tempName)
	if err != nil || !os.SameFile(owned, written) {
		return empty, errors.New("staged copy changed")
	}
	receipt, err := secureToken(24)
	if err != nil {
		return empty, err
	}
	if err := os.MkdirAll(ledger, 0700); err != nil {
		return empty, err
	}
	recordPath := filepath.Join(ledger, receipt)
	record := nativeReceipt{Directory: dest.Name(), Identity: id, Bytes: n, Modified: written.ModTime().UTC()}
	published := false
	defer func() {
		if !published {
			_ = os.Remove(recordPath)
		}
	}()
	for version := 0; version < 10000; version++ {
		name, ok := collisionName(request.Name, version)
		if !ok {
			break
		}
		if _, err := dest.Lstat(name); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return empty, err
		}
		record.Name = name
		data, err := json.Marshal(record)
		if err != nil {
			return empty, err
		}
		// Persist the private receipt first. A crash can leave a receipt pointing
		// nowhere, but a successful response always refers to a finished copy.
		if err := writePrivate(recordPath, data); err != nil {
			return empty, err
		}
		if err := syncDownloadDirectory(ledger); err != nil {
			return empty, err
		}
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		if err := dest.Link(tempName, name); err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return empty, err
		}
		published = true
		if err := syncDownloadDirectory(dest.Name()); err != nil {
			return empty, err
		}
		return saveFileResult{receipt, name}, nil
	}
	return empty, errors.New("no available download name")
}

func (d *desktop) showSavedCopy(w http.ResponseWriter, ledger, id string) {
	if !nativeReceiptID.MatchString(id) {
		problem(w, 410, staleDownload)
		return
	}
	record, err := os.Open(filepath.Join(ledger, id))
	if err != nil {
		problem(w, 410, staleDownload)
		return
	}
	defer record.Close()
	var saved nativeReceipt
	if json.NewDecoder(io.LimitReader(record, 8192)).Decode(&saved) != nil || !allowedName(saved.Name) {
		problem(w, 410, staleDownload)
		return
	}
	dest, err := d.openDownloads()
	if err != nil {
		problem(w, 500, unavailableDownloads)
		return
	}
	defer dest.Close()
	if dest.Name() != saved.Directory {
		problem(w, 410, staleDownload)
		return
	}
	info, err := dest.Lstat(saved.Name)
	if err != nil || !visibleRegularFile(info) || info.Size() != saved.Bytes || !info.ModTime().Equal(saved.Modified) {
		problem(w, 410, staleDownload)
		return
	}
	f, err := dest.Open(saved.Name)
	if err != nil {
		problem(w, 410, staleDownload)
		return
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(opened, info) {
		problem(w, 410, staleDownload)
		return
	}
	key, err := nativeFileKey(f)
	if err != nil || saved.Identity != key {
		problem(w, 410, staleDownload)
		return
	}
	current, err := dest.Lstat(saved.Name)
	if err != nil || !visibleRegularFile(current) || !os.SameFile(opened, current) || !current.ModTime().Equal(saved.Modified) {
		problem(w, 410, staleDownload)
		return
	}
	reveal := d.revealFile
	if reveal == nil {
		reveal = systemReveal
	}
	if reveal(filepath.Join(dest.Name(), saved.Name)) != nil {
		problem(w, 500, revealDownloadFailed)
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
