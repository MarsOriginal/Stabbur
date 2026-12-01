package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

// staticAsset is one embedded UI file prepared once at startup.
type staticAsset struct {
	body, gzipped []byte
	etag, kind    string
}

// assets serves the embedded interface from memory. Each response carries a
// content hash so browsers revalidate with a 304 instead of downloading the
// fonts, illustration and scripts again on every visit. Text files are
// compressed once instead of on every request.
type assets map[string]staticAsset

var compressible = map[string]bool{".html": true, ".js": true, ".css": true, ".txt": true, ".ico": true, ".svg": true}

func newAssets(fsys fs.FS) (assets, error) {
	out := assets{}
	err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		ext := path.Ext(name)
		kind := mime.TypeByExtension(ext)
		switch ext {
		case ".js":
			kind = "text/javascript; charset=utf-8"
		case ".woff2":
			kind = "font/woff2"
		case ".webp":
			kind = "image/webp"
		case ".ico":
			kind = "image/x-icon"
		}
		if kind == "" {
			kind = "application/octet-stream"
		}
		a := staticAsset{body: body, etag: `"` + hex.EncodeToString(sum[:12]) + `"`, kind: kind}
		if compressible[ext] {
			var buf bytes.Buffer
			z, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			_, _ = z.Write(body)
			_ = z.Close()
			if buf.Len() < len(body)*9/10 {
				a.gzipped = buf.Bytes()
			}
		}
		out["/"+name] = a
		return nil
	})
	return out, err
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			return strings.ReplaceAll(params, " ", "") != "q=0"
		}
	}
	return false
}

func etagMatches(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == etag || candidate == "*" {
			return true
		}
	}
	return false
}

func (a assets) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Path
	if name == "/" {
		name = "/index.html"
	} else if name == "/index.html" {
		http.NotFound(w, r)
		return
	}
	asset, ok := a[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", asset.kind)
	h.Set("ETag", asset.etag)
	h.Set("Vary", "Accept-Encoding")
	// Revalidate every time: a new release must never run old scripts, and
	// a 304 on the local network costs a few hundred bytes.
	h.Set("Cache-Control", "no-cache")
	if etagMatches(r.Header.Get("If-None-Match"), asset.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := asset.body
	if asset.gzipped != nil && acceptsGzip(r) {
		body = asset.gzipped
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// Large transfers spend most of their time in copy loops. A 1 MiB buffer
// cuts system calls by 32x compared with io.Copy's default on Windows and
// macOS, where *os.File has no zero-copy path for network sources.
var copyBuffers = sync.Pool{New: func() any { b := make([]byte, 1<<20); return &b }}

func copyLarge(dst io.Writer, src io.Reader) (int64, error) {
	buf := copyBuffers.Get().(*[]byte)
	defer copyBuffers.Put(buf)
	// Hide ReaderFrom/WriterTo so CopyBuffer really uses the pooled buffer.
	return io.CopyBuffer(struct{ io.Writer }{dst}, struct{ io.Reader }{src}, *buf)
}
