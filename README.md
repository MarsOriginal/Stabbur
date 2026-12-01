# Stabbur

English · [简体中文](README.zh-CN.md)

**A private storehouse for your local network.** Save a video from your phone today and pick up the original on your laptop tomorrow. Stabbur shares one folder on a Mac or Windows PC with paired browsers on the same Wi-Fi or Ethernet. Files stay on the host as ordinary files. Phones and other computers need only a browser, with no app or account.

![English Windows host showing the file filter, stored files, download status and folder access controls.](docs/images/desktop-en.png)

## Highlights

- **No cloud and no account.** Files go straight from one device to the host's disk over your own network.
- **Originals, not copies.** Uploads are checked byte for byte and flushed to disk before they appear. Name clashes keep both files.
- **Pairing in one scan.** Each QR code works once and expires after five minutes. Each paired device can be removed at any time.
- **Works on phones.** The layout adapts to iPhone and Android, and the interface switches between English and Simplified Chinese.
- **Fast to use.** Drop files anywhere on the page or paste them with Ctrl+V / ⌘V. Uploads show live byte progress, and **Filter files** appears once the list grows.

## Install the host

Choose the newest preview from [GitHub Releases](https://github.com/MarsOriginal/Stabbur/releases). The older v1.0.2 packages predate the security fixes. To try a reviewed source revision directly, see [Run from source](#run-from-source).

| Computer that stores the files | Download and start |
| --- | --- |
| Windows 10 or later, x64 | Open the Windows x64 EXE. If Windows asks about network access, allow the private network you intend to use. |
| macOS 13 or later, Intel or Apple silicon | Extract the macOS Universal ZIP, move **Stabbur.app** to **Applications**, and open it. Allow local-network and folder access if prompted. |

These preview packages have no verified publisher identity, so macOS may show a Gatekeeper notice. Before updating a running host, choose **Paired devices → Stop sharing**.

## Share your first file

1. **Choose the folder.** The launcher opens the host controls in your default browser. The initial folder is `Stabbur Files` in your home directory. Use **Folder access → Choose folder** to pick another dedicated folder. Paired devices can read and add files at its top level, so keep anything private elsewhere.
2. **Pair a browser.** On the host, choose **Pair a device**. Scan the QR code with your phone, or open the invitation link on another computer. Confirm the device name and choose **Join storehouse**. A browser stays paired for up to 90 days.
3. **Store a file.** Choose **Choose files**, drop files onto the page, or paste them. Keep the page open until **Transfers** shows **Saved**.
4. **Retrieve it later.** Open **Stored files** in any paired browser while the host is awake. A saved file remains available after the sending device goes offline.

![English Pair a device dialog with a QR code and a single-use invitation link.](docs/images/pair-en.png)

The pictured invitation came from an isolated test session and has been invalidated. To pair your device, scan the code on your own host.

## Find a download

| Where you chose **Download** | Where the copy goes |
| --- | --- |
| Host computer | Stabbur saves a separate copy in the system **Downloads** folder. **Show in Finder** or **Show in File Explorer** selects that exact copy, even if it was renamed to avoid a clash. **Download again** saves another copy. |
| Paired desktop browser | Browsers that support a save dialog let you pick the location, and the file is marked **Downloaded** when the write finishes. Otherwise check the browser's Downloads list, then choose **Mark as downloaded**. |
| iPhone or Android | Look in the browser's Downloads list or the Files app. Once you find the copy, tap **Mark as downloaded**. |

Each browser keeps its own checkmarks for the current pairing, folder and file version.

<a href="docs/images/mobile-en.png"><img src="docs/images/mobile-en.png" width="320" alt="English Android browser view, captured in emulation. Cabin guide.pdf has a Downloaded checkmark and a Download again button."></a>

## Manage access

Choose **Paired devices** on the host to see each device and when it was paired. **Remove access** blocks the next file request and prevents an unfinished upload from being published. A download already streaming can finish. Pairings belong to the shared folder path. Remove its devices before reusing that path for different files. To organise or delete files, use the host's file manager.

![English Paired devices dialog showing the individual Remove access buttons and the host’s Stop sharing control.](docs/images/devices-en.png)

Closing the browser leaves the host running. **Stop sharing** shuts it down. Relaunch the app to open its controls again.

## Security model

Stabbur is built for a trusted home or office LAN. Trust the host and the other web services on its hostname. Browsers send paired-device cookies to matching paths across ports. [Security policy and private reporting](SECURITY.md)

- **Local only.** The service accepts connections only from loopback, private and link-local addresses. It also checks the `Host` header against its own addresses and port, which blocks DNS-rebinding attacks. Do not expose it through port forwarding or a reverse proxy.
- **Pairing.** Each pairing code is single-use, expires after five minutes, and locks after 12 wrong attempts. A paired device gets a random 256-bit `HttpOnly`, `SameSite=Strict` cookie. The host stores only its SHA-256 digest.
- **Host controls.** Folder changes, downloads to the host and **Stop sharing** require a session from the same computer that holds the launch secret.
- **Browser hardening.** Every response sends a strict Content Security Policy (`default-src 'none'`, no inline script), `frame-ancestors 'none'`, `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy`, a restrictive `Permissions-Policy`, `nosniff` and `no-referrer`. Cross-site writes are refused. Downloads are served as sandboxed attachments.
- **File-system safety.** All file access goes through an `os.Root` scoped to the shared folder. Uploads are written to a private temporary file and published with an exclusive hard link, so a partial file never appears and nothing is overwritten. Unsafe names, hidden files, symbolic links and Windows reserved names are rejected.
- **Encryption.** Default HTTP sends files and device session credentials in clear text. For HTTPS, start the host with `-cert certificate.pem -key key.pem` (TLS 1.2 or later). Use a certificate the devices trust that covers `127.0.0.1` and the LAN IP used in invitations. Keep the key outside the shared folder.

## Performance

- The interface is embedded in the binary and served from memory. Responses carry content hashes (ETags) and text files are pre-compressed with gzip, so repeat visits mostly receive `304 Not Modified`.
- Paired browsers check for changes every four seconds with a conditional request. If nothing changed, the host returns an empty `304` and the browser does no further work.
- Transfers copy through pooled 1 MiB buffers. Upload progress redraws at most once per frame, and long file lists use `content-visibility` so off-screen rows cost nothing to draw.
- The storehouse illustration is a 68 KB WebP, down from a 280 KB PNG. Fonts are preloaded.

## Connection and storage

- **Network.** The default port is TCP `45841`. Use private IPv4 Wi-Fi or Ethernet where devices can reach one another. If the pairing dialog offers a VPN or virtual adapter, select the right address. After the host's IP changes, restart the app and create a new invitation. Guest networks with client isolation can block connections.
- **Disk.** The shared folder and the host's Downloads folder need a writable filesystem with hard-link support, such as NTFS or APFS. The folder picker rejects a drive root, your home directory and folders that overlap Stabbur's private configuration.
- **Upload capacity.** One host accepts four simultaneous uploads. Before writing, it reserves space for the unfinished bytes of accepted uploads and leaves 64 MiB free. If the drive fills, the transfer fails and existing files are preserved.
- **Interrupted uploads.** **Retry** sends the file again from the beginning. If the save succeeded but the confirmation was lost, retrying from the same page reuses the original result after checking the bytes. The host keeps up to 4,096 such receipts for 24 hours, until it restarts.

## Run from source

Install Go 1.27.4 or later, then run this from the repository root.

```sh
go run .
```

| Task | Command |
| --- | --- |
| Unit and integration tests | `go test ./...` |
| Static checks | `go vet ./...` |
| End-to-end browser test (Playwright, Chromium and WebKit) | set `STABBUR_BROWSER_TEST` to the absolute path of [tests/workflow.cjs](tests/workflow.cjs), then run `go test -run TestBrowserWorkflow .` |
| Windows executable and universal macOS ZIP in `dist/` | `python packaging/build.py`, or `.\build.ps1` on Windows |

Useful flags are `-folder <path>`, `-port <n>`, `-bind 127.0.0.1` (this computer only), `-no-browser`, and `-cert`/`-key`.

---

Stabbur is made by MossyWare. The project's own code is available under the [MIT License](LICENSE). Bundled third-party components keep their [original licenses](web/assets/licenses.txt). [Verify a release](docs/release.md#build-the-distribution-copy) · [Studio](https://mossyware.com/) · [Illustration and original prompt](docs/illustration.md)
