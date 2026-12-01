package main

import (
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Serve the embedded desktop app on loopback using an empty, isolated store.
func desktopFixture(t *testing.T) (*desktop, *httptest.Server) {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("STABBUR_CONFIG_DIR", cfg)
	dir := filepath.Join(t.TempDir(), "Storehouse")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	token, err := secureToken(32)
	if err != nil {
		t.Fatal(err)
	}
	s, err := newStore(dir, token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	sub, err := fs.Sub(web, "web")
	if err != nil {
		t.Fatal(err)
	}
	ui, err := newAssets(sub)
	if err != nil {
		t.Fatal(err)
	}
	d := &desktop{active: s, dir: dir, config: cfg, token: token, scheme: "http", hosts: map[string]bool{"127.0.0.1": true}, addresses: []string{"127.0.0.1"}, ui: ui, quit: func() {}}
	ts := httptest.NewUnstartedServer(withIdentity(d))
	_, port, err := net.SplitHostPort(ts.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	d.port, _ = strconv.Atoi(port)
	ts.Start()
	t.Cleanup(ts.Close)
	return d, ts
}

func TestReopenSameHost(t *testing.T) {
	d, ts := desktopFixture(t)
	req, _ := http.NewRequest("GET", ts.URL, nil)
	if !currentInstance(ts.Client(), req, []byte(d.token)) {
		t.Fatal("could not identify the running host")
	}
	req, _ = http.NewRequest("GET", ts.URL, nil)
	if currentInstance(ts.Client(), req, []byte("different launch")) {
		t.Fatal("accepted a different instance")
	}
}

func TestDownloadManagementAndStop(t *testing.T) {
	d, ts := desktopFixture(t)
	request := func(path string) int {
		t.Helper()
		r, _ := http.NewRequest("POST", ts.URL+path, nil)
		r.Header.Set("Authorization", "Bearer "+d.token)
		res, err := ts.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	d.mu.RLock()
	status := request("/api/local/quit")
	d.mu.RUnlock()
	if status != 409 {
		t.Fatalf("transfer should keep service active: %d", status)
	}
	if status := request("/api/local/quit"); status != 200 {
		t.Fatalf("idle stop: %d", status)
	}
}

func TestStaticAssetsRevalidateAndCompress(t *testing.T) {
	_, ts := desktopFixture(t)
	get := func(path string, header ...string) *http.Response {
		t.Helper()
		r, _ := http.NewRequest("GET", ts.URL+path, nil)
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		// Ask for gzip explicitly so the transport does not decode it for us.
		tr := &http.Transport{DisableCompression: true}
		res, err := (&http.Client{Transport: tr}).Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res
	}
	first := get("/app.js", "Accept-Encoding", "gzip")
	etag := first.Header.Get("ETag")
	if first.StatusCode != 200 || etag == "" || first.Header.Get("Content-Encoding") != "gzip" || first.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("app.js: %d %q %q %q", first.StatusCode, etag, first.Header.Get("Content-Encoding"), first.Header.Get("Cache-Control"))
	}
	if !strings.HasPrefix(first.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("content type %q", first.Header.Get("Content-Type"))
	}
	if again := get("/app.js", "If-None-Match", etag); again.StatusCode != 304 {
		t.Fatalf("revalidation: %d", again.StatusCode)
	}
	if font := get("/assets/geist.woff2", "Accept-Encoding", "gzip"); font.StatusCode != 200 || font.Header.Get("Content-Encoding") != "" {
		t.Fatalf("fonts are already compressed: %d %q", font.StatusCode, font.Header.Get("Content-Encoding"))
	}
	for _, path := range []string{"/index.html", "/assets/", "/web/app.js", "/../main.go", "/missing.js"} {
		if res := get(path); res.StatusCode != 404 {
			t.Fatalf("%s: %d", path, res.StatusCode)
		}
	}
	home := get("/")
	if home.StatusCode != 200 || home.Header.Get("Cross-Origin-Opener-Policy") != "same-origin" || !strings.Contains(home.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("security headers: %v", home.Header)
	}
}

func TestBrowserWorkflow(t *testing.T) {
	// Optional external runner drives the whole UI using synthetic test files.
	// It receives only a temporary loopback test instance and never user credentials.
	runner := os.Getenv("STABBUR_BROWSER_TEST")
	if runner == "" {
		t.Skip("set STABBUR_BROWSER_TEST to a Playwright runner")
	}
	d, ts := desktopFixture(t)
	downloads := t.TempDir()
	revealed := filepath.Join(t.TempDir(), "revealed-path.txt")
	d.downloadDirectory = func() (string, error) { return downloads, nil }
	d.revealFile = func(path string) error { return os.WriteFile(revealed, []byte(path), 0600) }
	link := ts.URL + "/#host=" + url.QueryEscape(d.token)
	cmd := exec.Command("node", runner)
	cmd.Env = append(os.Environ(),
		"STABBUR_TEST_HOME="+link, "STABBUR_TEST_STORE="+d.dir,
		"STABBUR_TEST_DOWNLOADS="+downloads, "STABBUR_TEST_REVEALED="+revealed,
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
