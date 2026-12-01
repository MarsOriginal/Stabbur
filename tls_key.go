package main

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Keep the identity of the file actually read by TLS. A hard link may have
// a different name on the same volume, including inside a shared folder.
type sharedKeyGuard struct {
	path string
	info fs.FileInfo
}

func loadHostCertificate(certPath, keyPath string) (tls.Certificate, *sharedKeyGuard, error) {
	var empty tls.Certificate
	absolute, err := filepath.Abs(keyPath)
	if err != nil {
		return empty, nil, err
	}
	path, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return empty, nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return empty, nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return empty, nil, errors.New("TLS requires a regular private key file")
	}
	keyPEM, err := io.ReadAll(file)
	if err != nil {
		return empty, nil, err
	}
	defer clear(keyPEM)
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return empty, nil, err
	}
	// A separate certificate file may be shared as public data. Reject a
	// combined PEM so that it cannot silently become an unguarded second key.
	if bytes.Contains(certPEM, []byte("PRIVATE KEY-----")) {
		return empty, nil, errors.New("use a certificate chain without a private key in the certificate file")
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return empty, nil, err
	}
	return cert, &sharedKeyGuard{path: path, info: info}, nil
}

func (key *sharedKeyGuard) checkFolder(dir string) error {
	if key == nil {
		return nil
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	folder, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(folder, key.path); err == nil && filepath.IsLocal(rel) {
		return errors.New("Keep the TLS private key outside the shared folder.")
	}
	return nil
}
