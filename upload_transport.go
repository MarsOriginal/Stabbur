package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

const uploadIdleTimeout = 2 * time.Minute

// Start the write deadline when bytes are ready, even if the upload or disk
// operation that produced the response took hours. Renew it between chunks.
type progressingResponse struct{ http.ResponseWriter }

func (w progressingResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w progressingResponse) Write(p []byte) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	return w.ResponseWriter.Write(p)
}

type activeUploadBody struct {
	source      io.Reader
	setDeadline func(time.Time) error
	refreshAt   time.Time
}

func uploadBodyWithDeadline(w http.ResponseWriter, source io.Reader) (io.Reader, error) {
	reader := &activeUploadBody{source: source, setDeadline: http.NewResponseController(w).SetReadDeadline}
	err := reader.renew(time.Now())
	if errors.Is(err, http.ErrNotSupported) {
		return source, nil
	} // in-memory HTTP handlers
	return reader, err
}

func (r *activeUploadBody) renew(now time.Time) error {
	if now.Before(r.refreshAt) {
		return nil
	}
	r.refreshAt = now.Add(time.Second)
	return r.setDeadline(now.Add(uploadIdleTimeout))
}

func (r *activeUploadBody) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	if n > 0 && err == nil {
		// Throttle timer updates on a fast connection, but renew for the
		// entire lifetime of a large upload as long as data keeps arriving.
		err = r.renew(time.Now())
	}
	return n, err
}

func isUploadTimeout(err error) bool {
	var timeout net.Error
	return errors.As(err, &timeout) && timeout.Timeout()
}
