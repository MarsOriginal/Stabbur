# Stabbur

English · [简体中文](README.zh-CN.md)

Save a video from your phone today and pick up the original from your laptop tomorrow. Stabbur shares a folder on one Mac or Windows PC with paired browsers on the same local network. The host keeps ordinary files on disk. iPhone, Android and other computers need only a browser.

![Stabbur on a Windows host. The file list shows one downloaded copy and its Show in File Explorer action. The side panel shows the shared folder and paired-device controls.](docs/images/desktop-en.png)

MossyWare’s paper background, moss-green controls and timber storehouse illustration carry through the desktop and phone layouts. Fraunces headings and Geist controls are bundled with the app. On the host, **Folder access** shows which folder is shared and whether the connection is encrypted. The app starts in English. Choose **中文** at the top right to switch this browser to Simplified Chinese.

## Install the host

Sign in to GitHub with access to this private repository to download the [v1.0.2 preview](https://github.com/MarsOriginal/Stabbur/releases/tag/v1.0.2).

| Computer that will store the files | Download and start |
| --- | --- |
| Windows 10 or later, x64 | Open [Stabbur-1.0.2-Windows-x64.exe](https://github.com/MarsOriginal/Stabbur/releases/download/v1.0.2/Stabbur-1.0.2-Windows-x64.exe). If Windows requests network access, allow the private network you intend to use. |
| macOS 13 or later, Intel or Apple silicon | Extract [Stabbur-1.0.2-macOS-Universal.zip](https://github.com/MarsOriginal/Stabbur/releases/download/v1.0.2/Stabbur-1.0.2-macOS-Universal.zip), move **Stabbur.app** to **Applications**, and open it. Allow local-network and folder access if prompted. |

These preview packages have no verified publisher identity. macOS may show a Gatekeeper notice for the locally signed app. If you are updating a running host, use **Paired devices → Stop sharing** before launching the new version.

## Share your first file

1. **Choose the folder.** The launcher opens the host controls in your default browser. The initial folder is `Stabbur Files` in your home directory. Use **Folder access → Choose folder** to select an existing dedicated folder. Each paired device can read and add files at the top level. Keep anything private outside that folder.
2. **Pair a browser.** On the host, select **Pair a device**. Scan the QR code on your phone, or open the invitation link on another computer. Confirm the device name and choose **Join storehouse**. The invitation works once and expires after five minutes. The browser remembers its pairing for up to 90 days.
3. **Store a file.** Select **Choose files** or drop files onto the desktop page. Keep the sending page open until **Transfers** says **Saved**. The host publishes each file after checking the byte count and flushing it to disk. If a name already exists, both copies are kept with distinct names.
4. **Retrieve it later.** Open **Stored files** in any paired browser while the host is awake. A saved file remains available after the sending device disconnects.

## Find a download

| Where you clicked **Download** | Where the copy goes |
| --- | --- |
| Host computer | Stabbur saves a separate copy in the system **Downloads** folder. **Show in Finder** or **Show in File Explorer** selects that exact copy, including its numbered name if necessary. **Download again** saves another copy. |
| Paired desktop browser | A supported secure browser can offer a save picker and mark the file **Downloaded** after the write completes. If the browser handles the download itself, check its Downloads list and select **Mark as downloaded** in Stabbur. |
| iPhone or Android | Open the browser’s Downloads list or the device’s Files app. Once you find the copy, tap **Mark as downloaded**. The phone layout shows the checkmark and **Download again**. |

Each browser keeps its own checkmarks for the current pairing, folder and file version. The mobile screenshot below shows the Chinese interface in an emulated iPhone browser. The desktop screenshots show the running Windows host with sample files and devices.

<a href="docs/images/mobile-zh.png"><img src="docs/images/mobile-zh.png" width="320" alt="Chinese phone layout with the file chooser and a download the user has marked complete."></a>

The desktop places permissions beside the file list. On a narrow screen, the filename and checkmark stay together, with **Download again** underneath.

## Manage access

Choose **Paired devices** on the host to inspect the device names and pairing times. **Remove access** revokes a browser’s access to that folder. Each shared folder keeps its own pairings. To organise or delete stored files, use the host’s normal file manager.

![The Paired devices dialog lists two browsers with individual Remove access buttons and the host’s Stop sharing control.](docs/images/devices-en.png)

Closing the browser leaves the host running. **Stop sharing** shuts it down. Relaunch the app to open its controls again.

## Connection and storage

- **Use a trusted LAN.** The default service listens on TCP port `45841`. Transfers and session cookies travel over unencrypted HTTP. For HTTPS, launch the host with `-cert certificate.pem -key key.pem`. Use a certificate the participating devices trust, valid for the host’s loopback address (`127.0.0.1`) and the LAN IP used in invitations.
- **Connect directly.** Use private IPv4 Wi-Fi or Ethernet where devices can reach one another. If the pairing window shows a VPN or virtual adapter, select the correct network address. After a host IP change, restart the app to refresh its addresses and issue a new invitation. Guest networks with client isolation can block connections.
- **Keep the host local.** The service checks the connection’s peer IP and the request’s Host header against its listener port and accepted host names or addresses. Host controls require a local loopback session. These checks assume direct LAN connections. Keep the service off public port forwards and reverse proxies.
- **Choose a compatible disk.** The shared folder and the host’s Downloads folder need a writable filesystem with hard-link support, such as NTFS or APFS. The picker rejects a drive root, your home directory and folders that overlap Stabbur’s private configuration. The file list includes supported regular files directly inside the shared folder. Subfolders, hidden files and symbolic links are excluded.
- **Recover an interrupted upload.** **Retry** sends the selected file again from the beginning. If the save succeeded but its acknowledgement was lost, retrying from the same page can reuse the original result after checking the bytes. The host retains up to 4,096 such receipts for up to 24 hours, until a restart. Check **Stored files** first if you already closed the page or restarted the host.

## Run from source

Install Go 1.27.4 or later and run this command from the repository root.

```sh
go run .
```

Run the host checks with `go test ./...` and `go vet ./...`. To build the Windows executable and universal macOS ZIP in `dist/`, install Python 3 and run `python packaging/build.py`. On Windows you can also run `.\build.ps1`. The optional Playwright browser tests use Chromium and WebKit. [Browser test runner](tests/workflow.cjs) · [Test setup](desktop_test.go)

Stabbur is made by MossyWare. [Studio](https://mossyware.com/) · [Illustration and original prompt](docs/illustration.md) · [Third-party notices](web/assets/licenses.txt)
