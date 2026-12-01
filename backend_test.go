package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

const testAdminToken = "local-test-admin-credential"

type testDevice struct {
	ID   string
	Name string
}

type testState struct {
	Role          string
	Files         []struct{ Name string }
	Devices       []testDevice
	DownloadScope string
	HostOS        string
}

type testCaller struct {
	store  *store
	admin  bool
	cookie *http.Cookie
	remote string
}

func testFolder(t *testing.T) string {
	t.Helper()
	t.Setenv("STABBUR_CONFIG_DIR", t.TempDir())
	return t.TempDir()
}

func openTestStore(t *testing.T, folder string) *store {
	t.Helper()
	s, err := newStore(folder, testAdminToken)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (c testCaller) do(method, path string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://localhost"+path, body)
	req.RemoteAddr = "127.0.0.1:12345"
	if c.remote != "" {
		req.RemoteAddr = c.remote
	}
	if c.admin {
		req.Header.Set("Authorization", "Bearer "+testAdminToken)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	res := httptest.NewRecorder()
	c.store.api(res, req)
	return res
}

func (c testCaller) postJSON(t *testing.T, path string, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return c.do(http.MethodPost, path, bytes.NewReader(body), map[string]string{"Content-Type": "application/json"})
}

func (c testCaller) upload(name string, data io.Reader, size int) *httptest.ResponseRecorder {
	return c.do(http.MethodPost, "/api/upload?name="+url.QueryEscape(name), data, map[string]string{
		"Content-Type": "application/octet-stream",
		"X-File-Size":  strconv.Itoa(size),
	})
}

func (c testCaller) download(name string) *httptest.ResponseRecorder {
	return c.do(http.MethodGet, "/api/download?name="+url.QueryEscape(name), nil, nil)
}

func checkStatus(t *testing.T, res *httptest.ResponseRecorder, want int) {
	t.Helper()
	if res.Code != want {
		t.Fatalf("got HTTP %d, want %d: %s", res.Code, want, res.Body.String())
	}
}

func (c testCaller) state(t *testing.T) testState {
	t.Helper()
	res := c.do(http.MethodGet, "/api/state", nil, nil)
	checkStatus(t, res, http.StatusOK)
	var state testState
	if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func (c testCaller) invite(t *testing.T) string {
	t.Helper()
	res := c.postJSON(t, "/api/invite", map[string]string{})
	checkStatus(t, res, http.StatusOK)
	var invite struct{ Code string }
	if err := json.Unmarshal(res.Body.Bytes(), &invite); err != nil || invite.Code == "" {
		t.Fatalf("missing invitation code, parse error: %v", err)
	}
	return invite.Code
}

func (c testCaller) join(t *testing.T, code, name string) testCaller {
	t.Helper()
	res := c.postJSON(t, "/api/join", map[string]string{"name": name, "code": code})
	checkStatus(t, res, http.StatusOK)
	cookies := res.Result().Cookies()
	for _, cookie := range cookies {
		if cookie.HttpOnly && cookie.Value != "" {
			c.cookie = cookie
			return c
		}
	}
	t.Fatal("no HTTP-only session cookie returned")
	return c
}

func TestPairPersistAndRevoke(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer func() { s.close() }()
	host := testCaller{store: s, admin: true}
	guest := testCaller{store: s, remote: "192.0.2.10:4321"}
	const name, data = "hello.txt", "a file from the phone"
	checkStatus(t, guest.upload(name, strings.NewReader(data), len(data)), http.StatusUnauthorized)
	checkStatus(t, guest.postJSON(t, "/api/invite", nil), http.StatusForbidden)

	code := host.invite(t)
	phone := guest.join(t, code, "Test phone")
	checkStatus(t, guest.postJSON(t, "/api/join", map[string]string{"name": "Another phone", "code": code}), http.StatusForbidden)
	checkStatus(t, phone.upload(name, strings.NewReader(data), len(data)), http.StatusCreated)
	checkStatus(t, phone.postJSON(t, "/api/invite", nil), http.StatusForbidden)
	checkStatus(t, guest.download(name), http.StatusUnauthorized)
	if state := guest.state(t); len(state.Files) != 0 || len(state.Devices) != 0 {
		t.Fatal("guest state exposed stored files or paired devices")
	}
	state := host.state(t)
	if len(state.Devices) != 1 || state.Devices[0].Name != "Test phone" || state.Devices[0].ID == "" {
		t.Fatalf("unexpected host device list: %+v", state.Devices)
	}
	deviceID := state.Devices[0].ID
	secondDevice := guest.join(t, host.invite(t), "Test desktop")
	s.close()
	s = openTestStore(t, folder)
	host.store, phone.store, secondDevice.store = s, s, s
	res := phone.download(name)
	checkStatus(t, res, http.StatusOK)
	if res.Body.String() != data {
		t.Fatalf("download after restart = %q", res.Body.String())
	}
	checkStatus(t, host.postJSON(t, "/api/revoke", map[string]string{"id": deviceID}), http.StatusOK)
	checkStatus(t, phone.download(name), http.StatusUnauthorized)
	checkStatus(t, phone.upload("another.txt", strings.NewReader(data), len(data)), http.StatusUnauthorized)
	s.close()
	s = openTestStore(t, folder)
	phone.store, secondDevice.store = s, s
	checkStatus(t, phone.download(name), http.StatusUnauthorized)
	checkStatus(t, secondDevice.download(name), http.StatusOK)
}

func TestDownloadScopeAndVersion(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	guest := testCaller{store: s}
	if state := guest.state(t); state.DownloadScope != "" || state.HostOS != "" {
		t.Fatal("guest received host metadata")
	}
	phone := guest.join(t, host.invite(t), "Phone")
	hostState, phoneState := host.state(t), phone.state(t)
	if hostState.DownloadScope == "" || phoneState.DownloadScope == "" || hostState.DownloadScope == phoneState.DownloadScope || hostState.HostOS != runtime.GOOS || phoneState.HostOS != "" {
		t.Fatal("unexpected download scope or host OS")
	}
	s.close()
	host2 := openTestStore(t, folder)
	defer host2.close()
	host.store, phone.store = host2, host2
	if (testCaller{store: host2, admin: true}).state(t).DownloadScope != hostState.DownloadScope {
		t.Fatal("scope changed on restart")
	}
	var file storedFile
	response := phone.upload("receipt.txt", strings.NewReader("test"), 4)
	checkStatus(t, response, 201)
	if err := json.Unmarshal(response.Body.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	q := url.Values{"name": {file.Name}, "size": {strconv.FormatInt(file.Size, 10)}, "modified": {file.Modified.Format(time.RFC3339Nano)}, "scope": {phoneState.DownloadScope}}
	get := func(c testCaller) *httptest.ResponseRecorder {
		return c.do("GET", "/api/download?"+q.Encode(), nil, nil)
	}
	checkStatus(t, get(phone), 200)
	checkStatus(t, get(host), 409)
	if err := os.WriteFile(filepath.Join(folder, file.Name), []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	checkStatus(t, get(phone), 409)
	q.Del("modified")
	checkStatus(t, get(phone), 400)
	checkStatus(t, phone.download(file.Name), 200)
}

func TestConcurrentUploadsPreserveEveryFile(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	name := "笔记 100% +.txt"
	payloads := []string{"first version", "another version", "a third version"}
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, len(payloads))
	for _, data := range payloads {
		go func(data string) {
			<-start
			results <- host.upload(name, strings.NewReader(data), len(data))
		}(data)
	}
	close(start)
	for range payloads {
		checkStatus(t, <-results, http.StatusCreated)
	}
	files := host.state(t).Files
	if len(files) != len(payloads) {
		t.Fatalf("got %d visible files, want %d", len(files), len(payloads))
	}
	remaining := make(map[string]bool)
	for _, data := range payloads {
		remaining[data] = true
	}
	for _, file := range files {
		res := host.download(file.Name)
		checkStatus(t, res, http.StatusOK)
		data := res.Body.String()
		if !remaining[data] {
			t.Fatalf("unexpected or duplicate file content %q", data)
		}
		delete(remaining, data)
		onDisk, err := os.ReadFile(filepath.Join(folder, file.Name))
		if err != nil || string(onDisk) != data {
			t.Fatalf("local file %q differs from its download, read error: %v", file.Name, err)
		}
	}
}

func TestFileAppearsOnlyAfterUploadFinishes(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	reader, writer := io.Pipe()
	defer reader.Close()
	uploaded := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		defer reader.Close()
		uploaded <- host.upload("scan.pdf", reader, 4)
	}()
	defer writer.Close()
	if _, err := writer.Write([]byte("12")); err != nil {
		t.Fatal(err)
	}
	// Keep the writer open so another device checks while the upload is pending.
	listed := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		listed <- host.do(http.MethodGet, "/api/state", nil, nil)
	}()
	select {
	case res := <-listed:
		checkStatus(t, res, http.StatusOK)
		var state testState
		if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil || len(state.Files) != 0 {
			t.Fatalf("file list during transfer: %+v, parse error: %v", state.Files, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("listing blocked behind an unfinished transfer")
	}
	if _, err := os.Stat(filepath.Join(folder, "scan.pdf")); !os.IsNotExist(err) {
		t.Fatalf("destination visible before upload finished, stat error: %v", err)
	}
	if _, err := writer.Write([]byte("34")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	checkStatus(t, <-uploaded, http.StatusCreated)
	res := host.download("scan.pdf")
	checkStatus(t, res, http.StatusOK)
	if res.Body.String() != "1234" {
		t.Fatalf("completed upload = %q", res.Body.String())
	}
}

func TestHostAdministrationRequiresLocalConnection(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	remote := host
	remote.remote = "192.0.2.10:12345"
	checkStatus(t, remote.postJSON(t, "/api/invite", nil), http.StatusForbidden)
	res := host.do(http.MethodPost, "/api/invite", strings.NewReader("{}"), map[string]string{
		"Content-Type": "application/json",
		"Origin":       "http://other.example",
	})
	checkStatus(t, res, http.StatusForbidden)
}

func TestIncompleteUploadKeepsOriginal(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	const name, original = "record.txt", "already saved"
	checkStatus(t, host.upload(name, strings.NewReader(original), len(original)), http.StatusCreated)
	for _, tc := range []struct {
		name string
		body io.Reader
		size int
	}{
		{"short body", strings.NewReader("123"), 5},
		{"extra bytes", strings.NewReader("12345"), 3},
		{"interrupted connection", io.MultiReader(strings.NewReader("1"), iotest.ErrReader(io.ErrUnexpectedEOF)), 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := host.upload(name, tc.body, tc.size)
			if res.Code < 400 {
				t.Fatalf("incomplete upload returned HTTP %d", res.Code)
			}
			state := host.state(t)
			if len(state.Files) != 1 || state.Files[0].Name != name {
				t.Fatalf("unexpected files after interruption: %+v", state.Files)
			}
			res = host.download(name)
			checkStatus(t, res, http.StatusOK)
			if res.Body.String() != original {
				t.Fatal("original file changed after a failed transfer")
			}
			entries, err := os.ReadDir(folder)
			if err != nil || len(entries) != 1 || entries[0].Name() != name {
				t.Fatalf("transfer left unexpected files on disk: %v, error: %v", entries, err)
			}
		})
	}
}

func TestFilesAddedByHostAreAvailableImmediately(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	phone := (testCaller{store: s}).join(t, host.invite(t), "Test phone")
	const name, data = "桌面笔记.txt", "placed directly in shared folder"
	if err := os.WriteFile(filepath.Join(folder, name), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	files := phone.state(t).Files
	if len(files) != 1 || files[0].Name != name {
		t.Fatalf("unexpected files after host added a file: %+v", files)
	}
	res := phone.download(name)
	checkStatus(t, res, http.StatusOK)
	if res.Body.String() != data {
		t.Fatal("download differs from local file")
	}
}

func TestRetryCommitsOncePerDevice(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	host := testCaller{store: s, admin: true}
	guest := testCaller{store: s}
	phone := guest.join(t, host.invite(t), "Phone")
	mac := guest.join(t, host.invite(t), "Mac")
	const id = "synthetic-transfer-0001"
	send := func(client testCaller, name, data, transferID string) *httptest.ResponseRecorder {
		return client.do(http.MethodPost, "/api/upload?name="+url.QueryEscape(name), strings.NewReader(data), map[string]string{
			"Content-Type":  "application/octet-stream",
			"X-File-Size":   strconv.Itoa(len(data)),
			"X-Transfer-Id": transferID,
		})
	}
	const name, data = "retry.txt", "original"
	results := make(chan *httptest.ResponseRecorder, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			results <- send(phone, name, data, id)
		}()
	}
	close(start)
	for i := 0; i < 2; i++ {
		res := <-results
		checkStatus(t, res, http.StatusCreated)
		var file struct{ Name string }
		if err := json.Unmarshal(res.Body.Bytes(), &file); err != nil || file.Name != name {
			t.Fatalf("expected successful receipt for %q: %s", name, res.Body.String())
		}
	}
	checkStatus(t, send(phone, name, "modified", id), http.StatusConflict)
	checkStatus(t, send(phone, name, "short", id), http.StatusConflict)
	checkStatus(t, send(phone, "different.txt", data, id), http.StatusConflict)
	checkStatus(t, send(phone, name, data, "x"), http.StatusBadRequest)
	if files := host.state(t).Files; len(files) != 1 {
		t.Fatalf("retry committed %d files", len(files))
	}
	checkStatus(t, send(mac, name, data, id), http.StatusCreated)
	if files := host.state(t).Files; len(files) != 2 {
		t.Fatalf("independent device commit did not preserve both files: %+v", files)
	}
}
