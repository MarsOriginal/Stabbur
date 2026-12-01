package main

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestHostCredentialsRequireExplicitHeader(t *testing.T) {
	d, ts := desktopFixture(t)
	for _, tc := range []struct {
		name   string
		header bool
		status int
	}{
		{"legacy cookie", false, http.StatusForbidden},
		{"launch header", true, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, ts.URL+"/api/local/signin", nil)
			req.RemoteAddr = "127.0.0.1:12345"
			req.AddCookie(&http.Cookie{Name: "stabbur_host", Value: d.token})
			if tc.header {
				req.Header.Set("Authorization", "Bearer "+d.token)
			}
			response := httptest.NewRecorder()
			d.ServeHTTP(response, req)
			checkStatus(t, response, tc.status)
			for _, cookie := range response.Result().Cookies() {
				if cookie.Name == "stabbur_host" && (cookie.Value != "" || cookie.MaxAge >= 0) {
					t.Fatal("host credential persisted as a cookie")
				}
			}
		})
	}
}

func TestActiveTLSKeyStaysPrivate(t *testing.T) {
	folder := testFolder(t)
	private := t.TempDir()
	certPath, keyPath := filepath.Join(private, "cert.pem"), filepath.Join(private, "server.key")
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	pair := server.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	for path, block := range map[string]*pem.Block{
		certPath: {Type: "CERTIFICATE", Bytes: pair.Certificate[0]},
		keyPath:  {Type: "PRIVATE KEY", Bytes: key},
	} {
		if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
	}
	_, guard, err := loadHostCertificate(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if guard.checkFolder(private) == nil || guard.checkFolder(folder) != nil {
		t.Fatal("incorrect TLS key placement decision")
	}
	s := openTestStore(t, folder)
	defer s.close()
	s.tlsKey = guard
	if err := os.Link(keyPath, filepath.Join(folder, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "notes.txt"), []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	caller := testCaller{store: s, admin: true}
	listed := caller.state(t).Files
	if len(listed) != 1 || listed[0].Name != "notes.txt" {
		t.Fatal("only the ordinary file should be listed")
	}
	checkStatus(t, caller.download("alias.txt"), http.StatusNotFound)
	checkStatus(t, caller.download("notes.txt"), http.StatusOK)
	combined, err := os.OpenFile(certPath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	err = pem.Encode(combined, &pem.Block{Type: "PRIVATE KEY", Bytes: key})
	if closeErr := combined.Close(); err != nil || closeErr != nil {
		t.Fatal("could not write test PEM")
	}
	if _, _, err := loadHostCertificate(certPath, keyPath); err == nil {
		t.Fatal("accepted a separate certificate file containing key material")
	}
}

func TestPairedDeviceUsesOnlySharedFileActions(t *testing.T) {
	d, ts := desktopFixture(t)
	host := testCaller{store: d.active}
	// The fixture uses a fresh launch secret, just like the desktop launcher.
	r := httptest.NewRequest(http.MethodPost, ts.URL+"/api/invite", nil)
	r.RemoteAddr = "127.0.0.1:12345"
	r.Header.Set("Authorization", "Bearer "+d.token)
	issued := httptest.NewRecorder()
	d.ServeHTTP(issued, r)
	checkStatus(t, issued, http.StatusOK)
	paired := host.join(t, d.active.invite, "Test tablet")
	for _, path := range []string{"folder", "quit", "qr", "download", "reveal", "signin"} {
		r := httptest.NewRequest(http.MethodPost, ts.URL+"/api/local/"+path, nil)
		r.RemoteAddr = "192.168.1.10:54321"
		r.AddCookie(paired.cookie)
		got := httptest.NewRecorder()
		d.ServeHTTP(got, r)
		checkStatus(t, got, http.StatusForbidden)
	}
	if d.stopping.Load() {
		t.Fatal("device interrupted sharing")
	}
}

func TestPairingGrantsOnlyTopLevelFiles(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	phone := (testCaller{store: s}).join(t, host.invite(t), "Test phone")
	if err := os.Mkdir(filepath.Join(folder, "personal"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "personal", "note.txt")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if len(phone.state(t).Files) != 0 {
		t.Fatal("nested file was listed")
	}
	checkStatus(t, phone.download("personal/note.txt"), http.StatusBadRequest)
	checkStatus(t, phone.upload("personal/note.txt", strings.NewReader("other"), 5), http.StatusBadRequest)
	if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
		t.Fatal("nested file changed")
	}
	t.Run("link to private file", func(t *testing.T) {
		outside := filepath.Join(t.TempDir(), "private.txt")
		if err := os.WriteFile(outside, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(folder, "link.txt")); err != nil {
			if runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(1314)) { // ERROR_PRIVILEGE_NOT_HELD
				t.Skip("creating symlinks needs Windows permission")
			}
			t.Fatal(err)
		}
		checkStatus(t, phone.download("link.txt"), http.StatusNotFound)
		if len(phone.state(t).Files) != 0 {
			t.Fatal("symlink was listed")
		}
	})
}
