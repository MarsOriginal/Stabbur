package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const deviceLifetime = 90 * 24 * time.Hour
const inviteLifetime = 5 * time.Minute
const deviceCookie = "stabbur_device"
const receiptLifetime = 24 * time.Hour
const maxReceipts = 4096

var transferIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,96}$`)

type storedFile struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func (file storedFile) matches(info fs.FileInfo) bool {
	return file.Size == info.Size() && file.Modified.Equal(info.ModTime())
}

type savedDevice struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
}

type uploadReceipt struct {
	requestName string
	digest      string
	file        storedFile
	savedAt     time.Time
}

type store struct {
	directory  string
	root       *os.Root
	adminToken string
	tlsKey     *sharedKeyGuard
	statePath  string
	partsIndex string
	ownerLock  *os.File
	uploads    uploadBudget
	mu         sync.Mutex
	devices    map[string]savedDevice // Indexed by a SHA-256 digest of the cookie.
	receipts   map[string]uploadReceipt
	invite     string
	expires    time.Time
	failures   int
}

func newStore(dir string, adminToken string) (*store, error) {
	if adminToken == "" {
		return nil, errors.New("host credential is missing")
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	directory, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	configDir := os.Getenv("STABBUR_CONFIG_DIR")
	if configDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		configDir = filepath.Join(base, "Stabbur")
	}
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return nil, err
	}
	key := sha256.Sum256([]byte(directory))
	s := &store{
		directory:  directory,
		adminToken: adminToken,
		statePath:  filepath.Join(configDir, fmt.Sprintf(".devices-%x.json", key[:16])),
		partsIndex: filepath.Join(configDir, fmt.Sprintf(".transfers-%x", key[:16])),
		devices:    make(map[string]savedDevice),
		receipts:   make(map[string]uploadReceipt),
	}
	// Serialize all readers/writers of one persistent permission table across
	// host processes. The OS releases the handle after a crash or a normal exit.
	lock, err := os.OpenFile(s.statePath+".lock", os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			_ = lock.Close()
		}
	}()
	if err := lockStoreFile(lock); err != nil {
		return nil, err
	}
	s.ownerLock = lock
	data, err := os.ReadFile(s.statePath)
	if err == nil {
		if err := json.Unmarshal(data, &s.devices); err != nil || s.devices == nil {
			return nil, errors.New("saved device permissions could not be read")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for k, d := range s.devices {
		if time.Since(d.Created) >= deviceLifetime {
			delete(s.devices, k)
		}
	}
	s.root, err = os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	s.recoverParts()
	s.uploads.available = func() (uint64, error) { return availableUploadBytes(s.root) }
	ready = true
	return s, nil
}

func (s *store) close() {
	_ = s.root.Close()
	_ = s.ownerLock.Close()
}

// Each active upload has an owner record outside the shared folder. Recovery
// never uses file name patterns in the user's folder as permission to delete.
type partialOwner struct {
	Host  string
	PID   int
	Birth string
}

func birthIdentity(info fs.FileInfo) string {
	meta := reflect.Indirect(reflect.ValueOf(info.Sys()))
	if meta.Kind() != reflect.Struct {
		return ""
	}
	if birth := meta.FieldByName("CreationTime"); birth.IsValid() && birth.CanInterface() {
		return fmt.Sprint(birth.Interface()) // Windows file creation time.
	}
	birth, dev, ino := meta.FieldByName("Birthtimespec"), meta.FieldByName("Dev"), meta.FieldByName("Ino")
	if birth.IsValid() && dev.IsValid() && ino.IsValid() {
		return fmt.Sprintf("%v-%v-%v", dev.Interface(), ino.Interface(), birth.Interface())
	}
	return "" // No stable birth identity on this platform: leave recovery to its owner.
}

func (s *store) recordPartial(nonce string, f *os.File) (string, error) {
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	host, err := os.Hostname()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.partsIndex, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(s.partsIndex, nonce)
	record, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	err = json.NewEncoder(record).Encode(partialOwner{host, os.Getpid(), birthIdentity(info)})
	closeErr := record.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func definitelyExited(pid int) bool {
	if pid <= 0 || pid == os.Getpid() {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		// OpenProcess returns ERROR_INVALID_PARAMETER for an unused Windows PID.
		// Permission errors and unavailable process information retain the file.
		return runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(87))
	}
	defer p.Release()
	if runtime.GOOS == "windows" {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH)
}

func (s *store) recoverParts() {
	index, err := os.Open(s.partsIndex)
	if err != nil {
		return
	}
	defer index.Close()
	host, err := os.Hostname()
	if err != nil || host == "" {
		return
	}
	entries, _ := index.ReadDir(64) // Bound work at launch, including after a hard shutdown.
	for _, entry := range entries {
		nonce := entry.Name()
		if len(nonce) != 24 || !transferIDPattern.MatchString(nonce) || !entry.Type().IsRegular() {
			continue
		}
		meta, err := entry.Info()
		if err != nil || meta.Size() > 1024 {
			continue
		}
		record := filepath.Join(s.partsIndex, nonce)
		data, err := os.ReadFile(record)
		var owner partialOwner
		if err != nil || json.Unmarshal(data, &owner) != nil || owner.Host != host || !definitelyExited(owner.PID) {
			continue
		}
		part := ".stabbur-part-" + nonce
		info, err := s.root.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			_ = os.Remove(record)
			continue
		}
		if err != nil || !info.Mode().IsRegular() || owner.Birth == "" || birthIdentity(info) != owner.Birth {
			continue
		}
		if s.root.Remove(part) == nil {
			_ = os.Remove(record)
		}
	}
}

// Publishing a new snapshot only after a successful rename keeps memory and disk in sync.
func (s *store) saveDevices(next map[string]savedDevice) error {
	tmp, err := os.CreateTemp(filepath.Dir(s.statePath), ".devices-tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = json.NewEncoder(tmp).Encode(next); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(tmp.Name(), s.statePath); err != nil {
		return err
	}
	s.devices = next
	return nil
}

func (s *store) deviceSnapshot() map[string]savedDevice {
	next := make(map[string]savedDevice, len(s.devices))
	for k, v := range s.devices {
		if time.Since(v.Created) < deviceLifetime {
			next[k] = v
		}
	}
	return next
}

func result(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func failure(w http.ResponseWriter, status int, msg string) {
	result(w, status, map[string]string{"error": msg})
}

func bodyJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		failure(w, http.StatusUnsupportedMediaType, "Expected a JSON request.")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		failure(w, http.StatusBadRequest, "Invalid request.")
		return false
	}
	return true
}

func secureToken(bytes int) (string, error) {
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func cookieKey(r *http.Request) string {
	c, err := r.Cookie(deviceCookie)
	if err != nil || len(c.Value) != 43 {
		return ""
	}
	key := sha256.Sum256([]byte(c.Value))
	return hex.EncodeToString(key[:])
}

func (s *store) host(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.adminToken)) == 1
}

// Caller holds s.mu.
func (s *store) identity(r *http.Request) (string, savedDevice) {
	if s.host(r) {
		return "host", savedDevice{}
	}
	d, ok := s.devices[cookieKey(r)]
	if ok && time.Since(d.Created) < deviceLifetime {
		return "device", d
	}
	return "guest", savedDevice{}
}

func (s *store) mayAccess(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	role, _ := s.identity(r)
	return role != "guest"
}

func sameSiteRequest(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return err == nil && parsed.Scheme == scheme && strings.EqualFold(parsed.Host, r.Host) &&
		parsed.User == nil && parsed.Path == "" && parsed.RawQuery == "" && parsed.Fragment == ""
}

func (s *store) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	method := http.MethodPost
	switch r.URL.Path {
	case "/api/state", "/api/download":
		method = http.MethodGet
	case "/api/invite", "/api/join", "/api/revoke", "/api/logout", "/api/upload":
	default:
		failure(w, 404, "Endpoint not found.")
		return
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		failure(w, 405, "Method not allowed.")
		return
	}
	if method == http.MethodPost && !sameSiteRequest(r) {
		failure(w, 403, "This request came from another site.")
		return
	}
	switch r.URL.Path {
	case "/api/state":
		s.state(w, r)
	case "/api/join":
		s.join(w, r)
	case "/api/invite", "/api/revoke":
		if !s.host(r) {
			failure(w, 403, "Only the host can do that.")
			return
		}
		if r.URL.Path == "/api/invite" {
			s.issueInvite(w)
		} else {
			s.revoke(w, r)
		}
	case "/api/logout":
		s.logout(w, r)
	case "/api/upload", "/api/download":
		if !s.mayAccess(r) {
			failure(w, 401, "Pair this device to access files.")
			return
		}
		if r.URL.Path == "/api/upload" {
			s.upload(w, r)
		} else {
			s.download(w, r)
		}
	}
}

func (s *store) state(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	role, device := s.identity(r)
	state := map[string]any{"role": role, "folder": "", "files": []storedFile{}}
	if role == "host" {
		state["hostOS"] = runtime.GOOS
		devices := make([]savedDevice, 0, len(s.devices))
		for _, d := range s.devices {
			if time.Since(d.Created) < deviceLifetime {
				devices = append(devices, d)
			}
		}
		sort.Slice(devices, func(i, j int) bool { return devices[i].Created.After(devices[j].Created) })
		state["devices"], state["folder"] = devices, s.directory
	} else if role == "device" {
		state["deviceName"], state["folder"] = device.Name, filepath.Base(s.directory)
	}
	s.mu.Unlock()
	if role != "guest" {
		state["downloadScope"] = s.downloadScope(role, device)
		entries, err := fs.ReadDir(s.root.FS(), ".")
		if err != nil {
			failure(w, 500, "The shared folder could not be read.")
			return
		}
		files := make([]storedFile, 0, len(entries))
		for _, e := range entries {
			if !allowedName(e.Name()) || !e.Type().IsRegular() {
				continue
			}
			info, err := e.Info()
			if err == nil && s.shareable(info) {
				files = append(files, storedFile{info.Name(), info.Size(), info.ModTime().UTC()})
			}
		}
		sort.Slice(files, func(i, j int) bool {
			if files[i].Modified.Equal(files[j].Modified) {
				return files[i].Name < files[j].Name
			}
			return files[i].Modified.After(files[j].Modified)
		})
		state["files"] = files
	}
	// Paired browsers poll every few seconds. When nothing changed, answer
	// with 304 so the phone skips the transfer, the JSON parse and the render.
	body, err := json.Marshal(state)
	if err != nil {
		failure(w, 500, "The shared folder could not be read.")
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	w.Header().Set("ETag", etag)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	_, _ = w.Write(append(body, '\n'))
}

func (s *store) issueInvite(w http.ResponseWriter) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000_000))
	if err != nil {
		failure(w, 500, "A pairing code could not be created.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invite = fmt.Sprintf("%09d", n.Int64())
	s.expires, s.failures = time.Now().UTC().Add(inviteLifetime), 0
	result(w, 200, map[string]any{"code": s.invite, "expiresAt": s.expires, "expiresIn": 300})
}

func (s *store) join(w http.ResponseWriter, r *http.Request) {
	var args struct{ Code, Name string }
	if !bodyJSON(w, r, &args) {
		return
	}
	args.Name = strings.TrimSpace(args.Name)
	if args.Name == "" || utf8.RuneCountInString(args.Name) > 64 || strings.IndexFunc(args.Name, unsafeChar) >= 0 {
		failure(w, 400, "Choose a device name of 1 to 64 characters.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.invite == "" || !time.Now().Before(s.expires) {
		failure(w, 403, "This code is invalid or has expired.")
		return
	}
	if s.failures >= 12 {
		failure(w, 429, "Too many attempts. Create a new code on the host.")
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(args.Code)), []byte(s.invite)) != 1 {
		s.failures++
		failure(w, 403, "This code is invalid or has expired.")
		return
	}
	token, err := secureToken(32)
	if err != nil {
		failure(w, 500, "The device could not be paired.")
		return
	}
	id, err := secureToken(12)
	if err != nil {
		failure(w, 500, "The device could not be paired.")
		return
	}
	created := time.Now().UTC()
	digest := sha256.Sum256([]byte(token))
	next := s.deviceSnapshot()
	delete(next, cookieKey(r))
	next[hex.EncodeToString(digest[:])] = savedDevice{id, args.Name, created}
	if err := s.saveDevices(next); err != nil {
		failure(w, 500, "Device permissions could not be saved.")
		return
	}
	s.invite = ""
	http.SetCookie(w, &http.Cookie{Name: deviceCookie, Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil,
		SameSite: http.SameSiteStrictMode, MaxAge: int(deviceLifetime.Seconds()), Expires: created.Add(deviceLifetime)})
	result(w, 200, map[string]any{"ok": true, "name": args.Name})
}

func (s *store) revoke(w http.ResponseWriter, r *http.Request) {
	var args struct{ ID string }
	if !bodyJSON(w, r, &args) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.deviceSnapshot()
	for k, d := range next {
		if d.ID == args.ID {
			delete(next, k)
			if err := s.saveDevices(next); err != nil {
				failure(w, 500, "Device permissions could not be saved.")
				return
			}
			result(w, 200, map[string]bool{"ok": true})
			return
		}
	}
	failure(w, 404, "Device not found.")
}

func (s *store) logout(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := cookieKey(r); k != "" {
		if _, ok := s.devices[k]; ok {
			next := s.deviceSnapshot()
			delete(next, k)
			if err := s.saveDevices(next); err != nil {
				failure(w, 500, "Device permissions could not be saved.")
				return
			}
		}
	}
	http.SetCookie(w, &http.Cookie{Name: deviceCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
	result(w, 200, map[string]bool{"ok": true})
}

func unsafeChar(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }

func (s *store) shareable(info fs.FileInfo) bool {
	return visibleRegularFile(info) && (s.tlsKey == nil || !os.SameFile(info, s.tlsKey.info))
}

func visibleRegularFile(info fs.FileInfo) bool {
	if !info.Mode().IsRegular() {
		return false
	}
	// os.FileInfo.Sys exposes Win32FileAttributeData on Windows and Stat_t
	// on macOS. Both native hidden flags exist independently of a leading dot.
	meta := reflect.Indirect(reflect.ValueOf(info.Sys()))
	if meta.Kind() == reflect.Struct {
		if attrs := meta.FieldByName("FileAttributes"); attrs.IsValid() && attrs.CanUint() {
			const hiddenOrSystemOrReparse = 0x2 | 0x4 | 0x400
			return attrs.Uint()&hiddenOrSystemOrReparse == 0
		}
		if flags := meta.FieldByName("Flags"); flags.IsValid() && flags.CanUint() {
			const userHidden = 0x8000
			return flags.Uint()&userHidden == 0
		}
	}
	return true
}

func allowedName(name string) bool {
	if name == "" || !utf8.ValidString(name) || len(name) > 255 || strings.HasPrefix(name, ".") ||
		strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || !filepath.IsLocal(name) ||
		strings.ContainsAny(name, "/\\:<>\"|?*") || strings.IndexFunc(name, unsafeChar) >= 0 {
		return false
	}
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	stem = strings.TrimRight(stem, " ")
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CLOCK$", "CONIN$", "CONOUT$":
		return false
	}
	for _, prefix := range []string{"COM", "LPT"} {
		if strings.HasPrefix(stem, prefix) {
			suffix := strings.TrimPrefix(stem, prefix)
			if len([]rune(suffix)) == 1 && strings.Contains("0123456789¹²³", suffix) {
				return false
			}
		}
	}
	return true
}

// Only an explicitly retried selection carries the same transfer ID. Selecting
// the same file again starts a new transfer and preserves both copies.
func (s *store) receiptKey(r *http.Request, transferID string) string {
	if transferID == "" {
		return ""
	}
	if s.host(r) {
		return "host:" + transferID
	}
	return cookieKey(r) + ":" + transferID
}

func (s *store) rememberUpload(key string, receipt uploadReceipt) {
	if key == "" {
		return
	}
	if len(s.receipts) >= maxReceipts {
		oldestKey := ""
		var oldest time.Time
		for k, v := range s.receipts {
			if time.Since(v.savedAt) >= receiptLifetime {
				delete(s.receipts, k)
			} else if oldestKey == "" || v.savedAt.Before(oldest) {
				oldestKey, oldest = k, v.savedAt
			}
		}
		if len(s.receipts) >= maxReceipts {
			delete(s.receipts, oldestKey)
		}
	}
	s.receipts[key] = receipt
}

func (s *store) replayUpload(w http.ResponseWriter, receipt uploadReceipt, name string, size int64, digest string) {
	if receipt.requestName != name || receipt.file.Size != size || receipt.digest != digest {
		failure(w, 409, "This transfer ID was already used for another file.")
		return
	}
	onDisk, err := s.root.Lstat(receipt.file.Name)
	if err != nil || !s.shareable(onDisk) || onDisk.Size() != size || !onDisk.ModTime().Equal(receipt.file.Modified) {
		failure(w, 409, "The previously saved file has changed. Select the file again.")
		return
	}
	result(w, 201, receipt.file)
}

// Keep suffixes, extensions and complete UTF-8 characters within the
// portable filename limit when saving a second copy of a file.
func collisionName(name string, version int) (string, bool) {
	if version == 0 {
		return name, true
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	suffix := fmt.Sprintf(" (%d)%s", version, ext)
	for len(stem)+len(suffix) > 255 && stem != "" {
		_, width := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-width]
	}
	return stem + suffix, stem != ""
}

func (s *store) upload(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if !allowedName(name) {
		failure(w, 400, "This file name is not supported.")
		return
	}
	size, err := strconv.ParseInt(r.Header.Get("X-File-Size"), 10, 64)
	if err != nil || size < 0 || size == 1<<63-1 || (r.ContentLength >= 0 && r.ContentLength != size) {
		failure(w, 400, "The file size could not be verified.")
		return
	}
	transferID := r.Header.Get("X-Transfer-Id")
	if transferID != "" && !transferIDPattern.MatchString(transferID) {
		failure(w, 400, "Invalid transfer ID.")
		return
	}
	key := s.receiptKey(r, transferID)
	s.mu.Lock()
	previous, known := s.receipts[key]
	s.mu.Unlock()
	replay := known && time.Since(previous.savedAt) < receiptLifetime
	reservation, admissionErr := s.uploads.begin(uint64(size), replay)
	if admissionErr != nil {
		if errors.Is(admissionErr, errUploadBusy) {
			failure(w, 429, admissionErr.Error())
		} else {
			failure(w, 507, admissionErr.Error())
		}
		return
	}
	defer reservation.release()
	body, err := uploadBodyWithDeadline(w, r.Body)
	if err != nil {
		failure(w, 503, "The transfer was interrupted. Retry this file.")
		return
	}
	digest := sha256.New()
	if replay {
		// A lost acknowledgement is common on mobile. Hash a repeat directly
		// from the socket so retrying a large, saved file needs no extra space.
		n, err := copyLarge(digest, io.LimitReader(body, size+1))
		if isUploadTimeout(err) {
			failure(w, 408, "The transfer was interrupted. Retry this file.")
			return
		}
		if err != nil || n != size || r.Context().Err() != nil {
			failure(w, 400, "The transfer was interrupted. Retry this file.")
			return
		}
		if !s.mayAccess(r) {
			failure(w, 401, "Pair this device to access files.")
			return
		}
		s.replayUpload(w, previous, name, size, hex.EncodeToString(digest.Sum(nil)))
		return
	}
	nonce, err := secureToken(18)
	if err != nil {
		failure(w, 500, "The file could not be saved.")
		return
	}
	tempName := ".stabbur-part-" + nonce
	f, err := s.root.OpenFile(tempName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		failure(w, 507, "The shared folder could not accept the file.")
		return
	}
	created, err := f.Stat()
	if err != nil {
		_ = f.Close()
		failure(w, 507, "The file could not be saved.")
		return
	}
	var record string
	defer func() {
		_ = f.Close()
		if sameStagedFile(s.root, tempName, created) && s.root.Remove(tempName) == nil && record != "" {
			_ = os.Remove(record)
		}
	}()
	record, err = s.recordPartial(nonce, f)
	if err != nil {
		failure(w, 507, "The shared folder could not accept the file.")
		return
	}
	var verify io.Writer
	if key != "" {
		verify = digest
	}
	n, copyErr := copyUploadBody(f, body, size, reservation, verify)
	var syncErr error
	if copyErr == nil {
		syncErr = f.Sync()
	}
	stat, statErr := f.Stat()
	closeErr := f.Close()
	if errors.Is(copyErr, errUploadWrite) || syncErr != nil || statErr != nil || closeErr != nil {
		failure(w, 507, "The file could not be saved.")
		return
	}
	if isUploadTimeout(copyErr) {
		failure(w, 408, "The transfer was interrupted. Retry this file.")
		return
	}
	if copyErr != nil || r.Context().Err() != nil {
		failure(w, 400, "The transfer was interrupted. Retry this file.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if role, _ := s.identity(r); role == "guest" {
		failure(w, 401, "Pair this device to access files.")
		return
	}
	checksum := hex.EncodeToString(digest.Sum(nil))
	if receipt, ok := s.receipts[key]; ok && time.Since(receipt.savedAt) < receiptLifetime {
		s.replayUpload(w, receipt, name, size, checksum)
		return
	}
	for version := 0; version < 10000; version++ {
		final, ok := collisionName(name, version)
		if !ok {
			failure(w, 409, "Choose a shorter or different file name.")
			return
		}
		// A single exclusive filesystem operation also protects against other programs
		// writing the same name. Only fully synced files become visible in the folder.
		if !sameStagedFile(s.root, tempName, created) {
			failure(w, 507, "The file could not be saved.")
			return
		}
		if err := s.root.Link(tempName, final); err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			failure(w, 507, "Could not finish saving. Check free space and use an NTFS, APFS, or other hard-link compatible folder.")
			return
		}
		file := storedFile{final, n, stat.ModTime().UTC()}
		// Windows can update modification time when the last write handle
		// closes. Use the published file's actual timestamp for replay checks.
		if info, err := s.root.Lstat(final); err == nil {
			file.Modified = info.ModTime().UTC()
		}
		s.rememberUpload(key, uploadReceipt{name, checksum, file, time.Now()})
		result(w, 201, file)
		return
	}
	failure(w, 409, "Too many files have this name. Choose another name.")
}

// The browser can remember download history without learning the shared path
// or reusing another pairing's history. A host restart keeps the same scope.
func (s *store) downloadScope(role string, device savedDevice) string {
	key := sha256.Sum256([]byte(s.directory + "\x00" + role + "\x00" + device.ID))
	return hex.EncodeToString(key[:16])
}

func (s *store) openStoredFile(name string) (*os.File, fs.FileInfo, error) {
	if !allowedName(name) {
		return nil, nil, fs.ErrInvalid
	}
	entry, err := s.root.Lstat(name)
	if err != nil || !s.shareable(entry) {
		return nil, nil, fs.ErrNotExist
	}
	f, err := s.root.Open(name)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || !s.shareable(info) || !os.SameFile(entry, info) {
		f.Close()
		return nil, nil, fs.ErrNotExist
	}
	return f, info, nil
}

func (s *store) download(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	name := query.Get("name")
	f, info, err := s.openStoredFile(name)
	if errors.Is(err, fs.ErrInvalid) {
		failure(w, 400, "This file name is not supported.")
		return
	}
	if err != nil {
		failure(w, 404, "File not found.")
		return
	}
	defer f.Close()
	if query.Has("scope") {
		s.mu.Lock()
		role, device := s.identity(r)
		s.mu.Unlock()
		if role == "guest" || query.Get("scope") != s.downloadScope(role, device) {
			failure(w, 409, "The file has changed. Refresh the list and try again.")
			return
		}
	}
	if query.Has("size") || query.Has("modified") {
		size, sizeErr := strconv.ParseInt(query.Get("size"), 10, 64)
		modified, timeErr := time.Parse(time.RFC3339Nano, query.Get("modified"))
		if sizeErr != nil || timeErr != nil || size < 0 {
			failure(w, 400, "Invalid request.")
			return
		}
		version := storedFile{Name: name, Size: size, Modified: modified}
		if !version.matches(info) {
			failure(w, 409, "The file has changed. Refresh the list and try again.")
			return
		}
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	// Even if a browser ignores the attachment disposition, the file cannot
	// run script or reach the app in this origin.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	http.ServeContent(w, r, name, info.ModTime(), f)
}
