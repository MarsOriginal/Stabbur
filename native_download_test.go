package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

func nativeFixture(t *testing.T) (*desktop, string, saveFileRequest) {
	t.Helper()
	d, _ := desktopFixture(t)
	dest := t.TempDir()
	d.downloadDirectory = func() (string, error) { return dest, nil }
	const name = "原件 100% +, original.txt"
	if err := os.WriteFile(filepath.Join(d.dir, name), []byte("fixture document"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := d.active.root.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	return d, dest, saveFileRequest{storedFile{name, info.Size(), info.ModTime().UTC()}, d.active.downloadScope("host", savedDevice{})}
}

func nativePost(d *desktop, ctx context.Context, path string, body any, local bool) *httptest.ResponseRecorder {
	b, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	req := httptest.NewRequest("POST", "http://127.0.0.1:"+strconv.Itoa(d.port)+"/api/local/"+path, bytes.NewReader(b)).WithContext(ctx)
	req.RemoteAddr = "127.0.0.1:12345"
	if !local {
		req.RemoteAddr = "192.168.1.30:12345"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+d.token)
	res := httptest.NewRecorder()
	d.ServeHTTP(res, req)
	return res
}

func nativeSave(t *testing.T, d *desktop, req saveFileRequest) saveFileResult {
	t.Helper()
	r := nativePost(d, context.Background(), "download", req, true)
	checkStatus(t, r, 201)
	var res saveFileResult
	if err := json.Unmarshal(r.Body.Bytes(), &res); err != nil || !nativeReceiptID.MatchString(res.Receipt) || res.SavedName == "" {
		t.Fatalf("invalid native save response: %v %s", err, r.Body.String())
	}
	return res
}

func TestNativeCopySelectsActualSavedVersionAfterRestart(t *testing.T) {
	d, dest, req := nativeFixture(t)
	if err := os.WriteFile(filepath.Join(dest, req.Name), []byte("user original"), 0600); err != nil {
		t.Fatal(err)
	}
	res := nativeSave(t, d, req)
	if res.SavedName == req.Name {
		t.Fatal("overwrote existing download")
	}
	got, err := os.ReadFile(filepath.Join(dest, req.Name))
	if err != nil || string(got) != "user original" {
		t.Fatal("existing download changed")
	}
	path := filepath.Join(dest, res.SavedName)
	got, err = os.ReadFile(path)
	if err != nil || string(got) != "fixture document" {
		t.Fatalf("wrong saved copy: %v", err)
	}
	d.active.close()
	again, err := newStore(d.dir, "fresh-local-secret")
	if err != nil {
		t.Fatal(err)
	}
	defer again.close()
	var selected string
	restarted := &desktop{active: again, token: "fresh-local-secret", config: d.config, port: d.port, hosts: d.hosts, scheme: "http", downloadDirectory: d.downloadDirectory, revealFile: func(path string) error { selected = path; return nil }}
	show := map[string]string{"receipt": res.Receipt}
	checkStatus(t, nativePost(restarted, context.Background(), "reveal", show, true), 200)
	expected, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	if selected != expected {
		t.Fatalf("selected %q, want %q", selected, expected)
	}
	// A replacement with the same size, name, bytes, and timestamp is a different file.
	oldInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	selected = ""
	checkStatus(t, nativePost(restarted, context.Background(), "reveal", show, true), 410)
	if err = os.WriteFile(path, got, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(path, oldInfo.ModTime(), oldInfo.ModTime()); err != nil {
		t.Fatal(err)
	}
	checkStatus(t, nativePost(restarted, context.Background(), "reveal", show, true), 410)
	if selected != "" {
		t.Fatal("revealed replacement")
	}
}

func TestNativeConcurrentDownloadsKeepAllCopies(t *testing.T) {
	d, dest, req := nativeFixture(t)
	const total = 4
	responses := make(chan *httptest.ResponseRecorder, total)
	var group sync.WaitGroup
	for range total {
		group.Add(1)
		go func() { defer group.Done(); responses <- nativePost(d, context.Background(), "download", req, true) }()
	}
	group.Wait()
	close(responses)
	names := make(map[string]bool)
	for response := range responses {
		checkStatus(t, response, 201)
		var result saveFileResult
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || names[result.SavedName] {
			t.Fatalf("duplicate or invalid name %q", result.SavedName)
		}
		names[result.SavedName] = true
	}
	files, err := os.ReadDir(dest)
	if err != nil || len(files) != total {
		t.Fatalf("unexpected destination entries: %v, %v", files, err)
	}
	for _, f := range files {
		if !names[f.Name()] {
			t.Fatalf("unclaimed file %s", f.Name())
		}
	}
}

func TestNativeCancellationFailureAndStaleVersionLeaveDownloadsClean(t *testing.T) {
	d, dest, req := nativeFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	checkStatus(t, nativePost(d, ctx, "download", req, true), 409)
	old := req
	old.Modified = old.Modified.Add(-time.Second)
	checkStatus(t, nativePost(d, context.Background(), "download", old, true), 409)
	checkStatus(t, nativePost(d, context.Background(), "download", req, false), 403)
	// The private receipt cannot be persisted, so no saved copy may be reported.
	if err := os.WriteFile(filepath.Join(d.config, "downloads-"+req.Scope), []byte("blocking fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	checkStatus(t, nativePost(d, context.Background(), "download", req, true), 507)
	files, err := os.ReadDir(dest)
	if err != nil || len(files) != 0 {
		t.Fatalf("unfinished file remained: %v %v", files, err)
	}
}

func TestNativeReceiptAndSourceScope(t *testing.T) {
	d, _, req := nativeFixture(t)
	res := nativeSave(t, d, req)
	other, err := newStore(t.TempDir(), d.token)
	if err != nil {
		t.Fatal(err)
	}
	defer other.close()
	d.active = other
	d.revealFile = func(string) error { t.Fatal("file manager called for wrong scope"); return nil }
	checkStatus(t, nativePost(d, context.Background(), "download", req, true), 409)
	checkStatus(t, nativePost(d, context.Background(), "reveal", map[string]string{"receipt": res.Receipt}, true), 410)
	checkStatus(t, nativePost(d, context.Background(), "reveal", map[string]string{"receipt": "../../x"}, true), 410)
	checkStatus(t, nativePost(d, context.Background(), "reveal", map[string]string{"receipt": res.Receipt}, false), http.StatusForbidden)
}

func TestSystemDownloadsReturnsAnAbsoluteLocation(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skip("native host platforms only")
	}
	path, err := systemDownloads()
	if err != nil || !filepath.IsAbs(path) {
		t.Fatalf("known Downloads folder lookup failed: %v", err)
	}
}

func TestNativeCopyPreservesExistingOrigin(t *testing.T) {
	d, dest, req := nativeFixture(t)
	source := filepath.Join(d.dir, req.Name)
	var expected string
	switch runtime.GOOS {
	case "windows":
		expected = "[ZoneTransfer]\r\nZoneId=3\r\n"
		if err := os.WriteFile(source+":Zone.Identifier", []byte(expected), 0600); err != nil {
			t.Fatal(err)
		}
	case "darwin":
		expected = "0081;62000000;StabburFixture;"
		if out, err := exec.Command("/usr/bin/xattr", "-w", "com.apple.quarantine", expected, source).CombinedOutput(); err != nil {
			t.Fatalf("set quarantine: %s %v", out, err)
		}
	default:
		t.Skip("native host platforms only")
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	req.Modified = info.ModTime().UTC()
	saved := nativeSave(t, d, req)
	path := filepath.Join(dest, saved.SavedName)
	var got []byte
	if runtime.GOOS == "windows" {
		got, err = os.ReadFile(path + ":Zone.Identifier")
	} else {
		got, err = exec.Command("/usr/bin/xattr", "-p", "com.apple.quarantine", path).Output()
		got = bytes.TrimSuffix(got, []byte("\n"))
	}
	if err != nil || string(got) != expected {
		t.Fatalf("saved copy lost its original provenance, read err %v", err)
	}
}
