package main

import (
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed web
var web embed.FS

type desktop struct {
	mu                         sync.RWMutex
	picking                    atomic.Bool
	stopping                   atomic.Bool
	active                     *store
	dir, token, config, scheme string
	port                       int
	hosts                      map[string]bool
	addresses                  []string
	ui                         http.Handler
	quit                       func()
	downloadDirectory          func() (string, error)
	revealFile                 func(string) error
	downloadRecovery           sync.Once
	tlsKey                     *sharedKeyGuard
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func reply(w http.ResponseWriter, status int, val any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(val)
}
func problem(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}

func localPeer(s string) net.IP {
	h, _, err := net.SplitHostPort(s)
	if err != nil {
		return nil
	}
	return net.ParseIP(h)
}

func (d *desktop) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ip := localPeer(r.RemoteAddr)
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || !d.hosts[host] || port != strconv.Itoa(d.port) || !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		http.Error(w, "Local network access only.", http.StatusForbidden)
		return
	}
	h := w.Header()
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'")
	// Isolate the window from other origins and keep responses out of their pages.
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), serial=(), bluetooth=(), interest-cohort=()")
	h.Set("X-Permitted-Cross-Domain-Policies", "none")
	origin := r.Header.Get("Origin")
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" && strings.HasPrefix(r.URL.Path, "/api/") || origin != "" && origin != d.scheme+"://"+r.Host {
		problem(w, 403, "Open Stabbur directly to continue.")
		return
	}
	isLocal := ip.IsLoopback() && (host == "127.0.0.1" || host == "::1" || host == "localhost")
	if !isLocal {
		r.Header.Del("Authorization")
	}
	owner := isLocal && equal(r.Header.Get("Authorization"), "Bearer "+d.token)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w = progressingResponse{w}
	}
	if strings.HasPrefix(r.URL.Path, "/api/local/") {
		if !owner {
			problem(w, 403, "Open the host app on this computer.")
			return
		}
		d.manage(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		d.mu.RLock()
		defer d.mu.RUnlock()
		if d.stopping.Load() {
			problem(w, http.StatusServiceUnavailable, "Sharing stopped")
			return
		}
		d.active.api(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(405)
		return
	}
	// Only files embedded in the binary are served; there is no directory listing.
	d.ui.ServeHTTP(w, r)
}

func (d *desktop) manage(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	switch r.URL.Path {
	case "/api/local/download", "/api/local/reveal":
		d.nativeDownload(w, r)
	case "/api/local/signin":
		// Older previews stored the launch secret in a cookie shared across ports.
		http.SetCookie(w, &http.Cookie{Name: "stabbur_host", Path: "/api/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: d.scheme == "https"})
		reply(w, 200, map[string]bool{"ok": true})
	case "/api/local/qr":
		var req struct {
			Code    string
			Address string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil || len(req.Code) < 8 || len(req.Code) > 12 || strings.Trim(req.Code, "0123456789") != "" {
			problem(w, 400, "Use a current pairing code.")
			return
		}
		if len(d.addresses) == 0 {
			problem(w, 409, "Connect this computer to a private Wi-Fi or Ethernet network.")
			return
		}
		addr := d.addresses[0]
		for _, a := range d.addresses {
			if req.Address == a {
				addr = a
				break
			}
		}
		link := d.scheme + "://" + net.JoinHostPort(addr, strconv.Itoa(d.port)) + "/#join=" + url.QueryEscape(req.Code)
		image, err := qrcode.Encode(link, qrcode.Medium, 256)
		if err != nil {
			problem(w, 500, "Could not create the QR code.")
			return
		}
		reply(w, 200, map[string]any{"url": link, "image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(image), "addresses": d.addresses, "address": addr})
	case "/api/local/folder":
		if !d.picking.CompareAndSwap(false, true) {
			problem(w, 409, "A folder picker is already open on the host.")
			return
		}
		defer d.picking.Store(false)
		dir, err := pickFolder()
		if err != nil {
			problem(w, 500, "The folder picker could not open. Start Stabbur with -folder to choose a folder.")
			return
		}
		if dir == "" {
			reply(w, 200, map[string]bool{"changed": false})
			return
		}
		if !d.mu.TryLock() {
			problem(w, 409, "A transfer is active. Try changing the folder again in a moment.")
			return
		}
		defer d.mu.Unlock()
		if filepath.Clean(dir) == filepath.Clean(d.dir) {
			reply(w, 200, map[string]bool{"changed": false})
			return
		}
		if err := safeFolder(dir, d.config); err != nil {
			problem(w, 400, err.Error())
			return
		}
		if err := d.tlsKey.checkFolder(dir); err != nil {
			problem(w, 400, err.Error())
			return
		}
		next, err := newStore(dir, d.token)
		if err != nil {
			if errors.Is(err, errStoreInUse) {
				problem(w, 409, "This folder is already shared by another Stabbur host.")
			} else {
				problem(w, 400, "Choose a writable folder.")
			}
			return
		}
		next.tlsKey = d.tlsKey
		if err := writePrivate(filepath.Join(d.config, "folder"), []byte(dir)); err != nil {
			next.close()
			problem(w, 500, "Could not save the folder setting.")
			return
		}
		d.active.close()
		d.active = next
		d.dir = dir
		reply(w, 200, map[string]bool{"changed": true})
	case "/api/local/quit":
		if d.picking.Load() || !d.mu.TryLock() {
			problem(w, 409, "A transfer is active. Wait for it to finish before stopping sharing.")
			return
		}
		d.stopping.Store(true)
		d.mu.Unlock()
		reply(w, 200, map[string]bool{"ok": true})
		go func() { time.Sleep(150 * time.Millisecond); d.quit() }()
	default:
		http.NotFound(w, r)
	}
}

func safeFolder(dir, cfg string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return errors.New("Choose a dedicated folder for shared files.")
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return errors.New("Choose an existing folder.")
	}
	cfgReal, err := filepath.EvalSymlinks(cfg)
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	rel, err := filepath.Rel(real, cfgReal)
	withinCfg, _ := filepath.Rel(cfgReal, real)
	if filepath.Dir(real) == real || strings.EqualFold(real, home) || err == nil && (filepath.IsLocal(rel) || filepath.IsLocal(withinCfg)) {
		return errors.New("Choose a dedicated folder for shared files.")
	}
	return nil
}

func writePrivate(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".setting-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func pickFolder() (string, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("powershell.exe", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", "[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false); Add-Type -AssemblyName System.Windows.Forms; $d=New-Object System.Windows.Forms.FolderBrowserDialog; $d.Description='Choose the folder to share with paired devices'; $f=New-Object System.Windows.Forms.Form; $f.TopMost=$true; if ($d.ShowDialog($f) -eq 'OK') { [Console]::Write($d.SelectedPath) }; $f.Dispose(); $d.Dispose()")
	case "darwin":
		cmd = exec.Command("osascript", "-e", "try", "-e", "activate", "-e", "return POSIX path of (choose folder with prompt \"Choose the folder to share with paired devices\")", "-e", "on error number -128", "-e", "return \"\"", "-e", "end try")
	default:
		cmd = exec.Command("zenity", "--file-selection", "--directory", "--title=Choose a folder")
	}
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func openWindow(link string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", link)
	case "darwin":
		cmd = exec.Command("open", link)
	default:
		cmd = exec.Command("xdg-open", link)
	}
	return cmd.Run()
}

func networkAddresses() []string {
	type address struct {
		ip       string
		priority int
	}
	var list []address
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		n := strings.ToLower(iface.Name)
		priority := 1
		if strings.Contains(n, "wi-fi") || strings.Contains(n, "ethernet") || n == "en0" {
			priority = 0
		}
		if strings.Contains(n, "virtual") || strings.Contains(n, "vethernet") || strings.Contains(n, "docker") || strings.Contains(n, "vpn") || strings.Contains(n, "wsl") {
			priority = 2
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ip, _, _ := net.ParseCIDR(a.String())
			if ip.To4() != nil && ip.IsPrivate() {
				list = append(list, address{ip.String(), priority})
			}
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].priority < list[j].priority })
	result := []string{}
	for _, x := range list {
		result = append(result, x.ip)
	}
	return result
}

func run() error {
	port := flag.Int("port", 45841, "local service port")
	folder := flag.String("folder", "", "shared folder; defaults to ~/Stabbur Files")
	noBrowser := flag.Bool("no-browser", false, "run without opening the desktop browser")
	bind := flag.String("bind", "0.0.0.0", "IPv4 listen address")
	cert := flag.String("cert", "", "optional trusted TLS certificate")
	key := flag.String("key", "", "TLS certificate key")
	flag.Parse()
	if (*cert == "") != (*key == "") {
		return errors.New("supply both -cert and -key")
	}
	cfg := os.Getenv("STABBUR_CONFIG_DIR")
	if cfg == "" {
		u, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		cfg = filepath.Join(u, "Stabbur")
	}
	if err := os.MkdirAll(cfg, 0700); err != nil {
		return err
	}
	scheme := "http"
	if *cert != "" {
		scheme = "https"
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(*bind, strconv.Itoa(*port)))
	sessionPath := filepath.Join(cfg, fmt.Sprintf(".host-%d", *port))
	if err != nil {
		if !*noBrowser {
			// Verify both process identity and token before handing it to a browser.
			if secret, e := os.ReadFile(sessionPath); e == nil && len(secret) == 43 {
				link := scheme + "://127.0.0.1:" + strconv.Itoa(*port) + "/"
				req, _ := http.NewRequest("GET", link+"api/state", nil)
				// Never send the owner's token to a different program occupying a stale port.
				c := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				// An active instance proves possession via HMAC without receiving the secret.
				if currentInstance(&c, req, secret) {
					return openWindow(link + "#host=" + string(secret))
				}
			}
		}
		return fmt.Errorf("cannot start Stabbur on port %d; close any previous instance or use -port", *port)
	}
	defer listener.Close()
	*port = listener.Addr().(*net.TCPAddr).Port
	sessionPath = filepath.Join(cfg, fmt.Sprintf(".host-%d", *port))
	dir := *folder
	if dir == "" {
		if saved, e := os.ReadFile(filepath.Join(cfg, "folder")); e == nil {
			dir = string(saved)
		}
	}
	if dir == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			return e
		}
		dir = filepath.Join(home, "Stabbur Files")
		if e = os.MkdirAll(dir, 0700); e != nil {
			return e
		}
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err = safeFolder(dir, cfg); err != nil {
		if *noBrowser || *folder != "" {
			return err
		}
		replacement, pickErr := pickFolder()
		if pickErr != nil {
			return pickErr
		}
		if replacement == "" {
			return nil
		}
		if err = safeFolder(replacement, cfg); err != nil {
			return err
		}
		dir = replacement
		if err = writePrivate(filepath.Join(cfg, "folder"), []byte(dir)); err != nil {
			return err
		}
	}
	var keyGuard *sharedKeyGuard
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if *cert != "" {
		certificate, guard, err := loadHostCertificate(*cert, *key)
		if err != nil {
			return err
		}
		if err := guard.checkFolder(dir); err != nil {
			return err
		}
		tlsConfig.Certificates = []tls.Certificate{certificate}
		keyGuard = guard
	}
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	s, err := newStore(dir, token)
	if err != nil {
		return err
	}
	s.tlsKey = keyGuard
	sub, _ := fs.Sub(web, "web")
	ui, err := newAssets(sub)
	if err != nil {
		s.close()
		return err
	}
	d := &desktop{active: s, dir: dir, config: cfg, scheme: scheme, token: token, port: *port, hosts: map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}, ui: ui, tlsKey: keyGuard}
	defer func() { d.active.close() }()
	d.addresses = networkAddresses()
	for _, a := range d.addresses {
		d.hosts[a] = true
	}
	if *bind == "127.0.0.1" {
		d.addresses = nil
	}
	srv := &http.Server{Handler: withIdentity(d), ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 2 * time.Minute, IdleTimeout: 75 * time.Second, MaxHeaderBytes: 16 << 10,
		TLSConfig: tlsConfig}
	d.quit = func() { _ = srv.Close() }
	if err = writePrivate(sessionPath, []byte(token)); err != nil {
		return err
	}
	defer os.Remove(sessionPath)
	base := scheme + "://127.0.0.1:" + strconv.Itoa(*port) + "/"
	if !*noBrowser {
		go func() { _ = openWindow(base + "#host=" + token) }()
	}
	fmt.Println("Stabbur is running at", base)
	if *cert != "" {
		err = srv.ServeTLS(listener, "", "")
	} else {
		err = srv.Serve(listener)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		interactive := true
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "no-browser" {
				interactive = false
			}
		})
		if interactive {
			showLaunchError(err.Error())
		}
		os.Exit(1)
	}
}

// Read a small opaque response, never echo a token or a URL containing one.
func limitedBody(r io.Reader) string { b, _ := io.ReadAll(io.LimitReader(r, 128)); return string(b) }

func showLaunchError(message string) {
	if runtime.GOOS == "windows" {
		cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", "Add-Type -AssemblyName System.Windows.Forms; [void][System.Windows.Forms.MessageBox]::Show($env:STABBUR_LAUNCH_ERROR,'Stabbur')")
		cmd.Env = append(os.Environ(), "STABBUR_LAUNCH_ERROR="+message)
		_ = cmd.Run()
	} else if runtime.GOOS == "darwin" {
		_ = exec.Command("osascript", "-e", "on run argv", "-e", "display alert \"Stabbur\" message (item 1 of argv)", "-e", "end run", message).Run()
	}
}
