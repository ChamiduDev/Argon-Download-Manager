# Argon Download Manager

**Argon Download Manager** is a lightweight, native desktop download manager built with **Go**, **Wails v2**, and **SQLite**, featuring a modern Dark/Light UI with zero frontend build step. It supports multi-segment HTTP/HTTPS downloads, `.torrent` files and `magnet:` links, FDM-style packet/block inspection, Day/Night and per-task scheduling, drag-and-drop queue prioritization, and a Windows NSIS installer.

---

## Screenshots & Demo

### Live Demo
![Argon Download Manager — Live Demo](IMG/example.gif)

| Dark Mode | Light Mode |
|---|---|
| ![Argon Download Manager — Dark Mode](IMG/darkmod.png) | ![Argon Download Manager — Light Mode](IMG/lightmod.png) |

| New Download Modal | Packet / Block Inspector |
|---|---|
| ![Argon Download Manager — New Download](IMG/new-download.png) | ![Argon Download Manager — Packet / Block Inspector](IMG/packet%20detail.png) |

| Browser Extension Popup |
|---|
| ![Argon Download Manager — Browser Extension Popup](IMG/extension-popup.png) |

---

## Features

### Download Engine & Protocols
- **Multi-Segment HTTP/HTTPS & Boost Speed Mode**: Splits supported downloads into `1–16` concurrent byte-range segments with `.fgpart` pre-allocation and `ETag` / `If-Range` resume validation. Toggle **Boost Speed** for adaptive segment scaling and IDM-style work-stealing chunk splits with automatic fallback to normal mode.
- **Mirror / Multi-Source Failover**: Attach optional `MirrorURLs` per download; on repeated `429`/`503` responses or stall timeouts, workers probe the next mirror for matching `Content-Length` and `Accept-Ranges` before switching seamlessly into the same `.fgpart`.
- **Presigned & Signed URL Support**: Automatically handles URLs containing spaces and presigned cloud URLs (Cloudflare R2, AWS S3, GCS) by probing with `GET` (`Range: bytes=0-0`) when `HEAD` is restricted.
- **BitTorrent & Magnet Links**: Inspect `.torrent` files or `magnet:?` links before starting, select specific files to download, enable sequential downloading, and configure DHT, PEX, and automatic seed-ratio stopping.
- **Batch Downloads & Range Expansion**: Queue multiple links at once with `[01-12]` and `[a-d]` pattern expansion (up to 500 links per batch).
- **Expired Link Refresh (`RefreshTaskURL` / `RefreshLink`)**: Detects HTTP `401` / `403` / `410` responses, probes replacement URLs for matching size and range support while preserving auth headers/cookies, and resets stale `.fgpart` data cleanly if the server `ETag` changed.
- **Checksum Verification**: Built-in streaming **SHA-256** and **MD5** file verification against an expected hash.

### Queue, Priority & Scheduling
- **Concurrent Queue**: Configurable max active downloads (`1–10`) with automatic promotion of queued tasks.
- **Priority Reordering**: Reorder tasks using **Move Up / Move Down** buttons or **Drag-and-Drop** directly in the list, persisted in SQLite.
- **Per-Download Scheduling**: Choose between immediate start, a specific start/stop date & time (`scheduleAt` / `scheduleStop`), or global **Day** / **Night** time windows (including midnight-crossing windows).
- **Bandwidth Control & Usage Analytics**: Global download and upload speed limits (`KB/s`), **Smart Network Auto-Throttle** during calls/fullscreen apps, and a daily/monthly **Bandwidth Analytics** chart with configurable data-cap warnings (`80%` / `100%`).
- **Search, Multi-Select & Duplicate Prompts**: Instant filename search bar, multi-select bulk delete (with optional disk file removal), and a **Rename / Replace** prompt for duplicate URLs or filenames.
- **Auto-Shutdown**: Persistent auto-shutdown setting in Settings, plus a session-only **One-Time Auto-Shutdown** power toggle in the header (with a 30-second cancellable countdown).

### Inspector, Appearance & System Integration
- **FDM-Style Packets / Blocks Inspector**: Expanded task details display a live visual block map and compact table (`#`, `Seg`, `Offset`, `Size`, `Done`, `State`: `done` / `active` / `pending`) with click-to-highlight.
- **Themes & System Accent Color**: Light and Dark themes with automatic Windows DWM accent color detection (`HKCU\Software\Microsoft\Windows\DWM`), custom color picker, and preset swatches.
- **File Organization & Duplicates**: Optional auto-categorization into subfolders (`Video`, `Music`, `Archives`, `Programs`, `Documents`, `Images`, `Other`) and configurable duplicate handling (`Rename`, `Overwrite`, `Ask`).
- **Drag & Drop & Protocol Handling**: Drop URLs, `magnet:?` links, or `.torrent` files onto the window (`#dropOverlay`), register Argon as a Windows `magnet:` / `.torrent` handler (or Linux `xdg-mime`), and forward subsequent CLI launches to the running instance.
- **System Tray Mini-HUD**: Minimize to tray with live active-download count and aggregate transfer speed in the tray tooltip/menu, plus **Pause All**, **Resume All**, **Open**, and **Quit** actions.
- **LAN Phone Companion**: Opt-in local-network web dashboard (`0.0.0.0:6890`, disabled by default) accessible from your phone via a pure-Go offline QR code (no mobile app required). Supports live SSE task synchronization, remote Add/Pause/Resume/Delete, synced desktop theme & accent color, bidirectional **Shutdown PC when all finish** toggle, optional 6-digit PIN lock (`HttpOnly` cookie + per-IP rate limiting), and two-way LAN file transfers (**Phone → Desktop** uploads into `CompanionUploads/` with in-app management, and **Desktop → Phone** file sharing + completed downloads with HTTP `Range` resume).
- **Browser Extension**: Localhost HTTP bridge (`127.0.0.1:6800`) exposing `/health`, `/api/status`, and `POST /api/downloads` with CORS preflight support. See [extension/README.md](extension/README.md) for setup and API schemas.
- **Auto-Updater**: Checks GitHub Releases dynamically by tag version (`v1.6.4` baseline), selects OS-appropriate assets (`_windows-setup.exe` / `_linux-portable.tar.gz`), verifies SHA-256 against `win-sha256.txt` / `linux-sha256.txt`, and renders Markdown release notes.
- **Logging & About**: Appends runtime logs to `argon.log` in the app data directory, accessible directly from **Settings → About → Open Log File**.

---

## Tech Stack

| Layer | Technology |
|---|---|
| Desktop Runtime | [Wails v2](https://wails.io/) (`github.com/wailsapp/wails/v2`) |
| Backend Language | Go `1.27.4` |
| Database | Pure-Go SQLite (`modernc.org/sqlite`, WAL mode) |
| BitTorrent Engine | `github.com/anacrolix/torrent` |
| Rate Limiting | `golang.org/x/time/rate` |
| OS Integration | `golang.org/x/sys/windows/registry` (Windows accent color) |
| Frontend | Vanilla HTML5, CSS3, ES6+ JavaScript (embedded via `//go:embed all:frontend`, no bundler) |
| Windows Packaging | NSIS (`wails build -nsis`) |

---

## Installation & Usage

### Windows & Linux Releases (End Users)
1. Download the release package for your platform from the [Releases](https://github.com/ChamiduDev/Argon-Download-Manager/releases) page:
   - **Windows**: `argon-download-manager_<version>_windows-setup.exe` (NSIS installer with Start Menu/Desktop shortcuts and `magnet:` / `.torrent` associations) or `argon-download-manager_<version>_windows-portable.exe`.
   - **Linux (`amd64`)**: `argon-download-manager_<version>_amd64-linux-setup.deb` or `argon-download-manager_<version>_linux-portable.tar.gz`.
   - **Browser Extension**: `argon-extension.zip` (or click **Download Extension** inside **Settings → Browser & System**).
2. For browser integration (Chrome / Edge / Firefox unpacked load), follow [extension/README.md](extension/README.md) after clicking **Download Extension** in **Settings → Browser & System**.

### Verifying Releases (Authenticode & Checksums)
- Release binaries are signed via [SignPath](https://signpath.io/) with RFC 3161 timestamps, and `win-sha256.txt` / `linux-sha256.txt` are generated from the final signed artifacts.
- Verify the Windows Authenticode signature in PowerShell:
  ```powershell
  Get-AuthenticodeSignature .\argon-download-manager_*_windows-setup.exe
  ```
- **SmartScreen note**: Newly issued certificates or first-time releases may still trigger a Windows Defender SmartScreen warning until download reputation builds; you can confirm authenticity by checking `Status : Valid` and matching the SHA-256 hash against `win-sha256.txt`.

### Keyboard Shortcuts & Tips
- `Ctrl+N` / `Cmd+N`: Open the **New Download** dialog.
- Click any task row to expand its **Details** view (URL/info-hash, save path, speed sparkline, segment breakdown, FDM packet map/table, and checksum verifier).
- Drag and drop task cards (or use the `↑` / `↓` buttons) to change queue priority.
- Click the header **power icon** to arm a one-time auto-shutdown for the current session only.

---

## Development & Building from Source

### Prerequisites
- **Go** `1.27.4` (matching `go.mod`)
- **Wails CLI** `v2.11+` (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- **Windows**: WebView2 Runtime (pre-installed on Windows 10/11), `CGO_ENABLED=0` for static builds, and **NSIS** (optional, required only for `-nsis` installer builds; e.g. `winget install NSIS.NSIS`)
- **Linux**: `libgtk-3-dev`, `libwebkit2gtk-4.1-dev`, and `pkg-config` (build with `-tags webkit2_41`)

### Run in Development Mode
```powershell
wails dev
```

### Run Tests & Static Checks
```powershell
go vet ./...
go test -v ./...
```

### Build Executable & Installers
```powershell
# Windows portable executable (pure Go, no MinGW DLL dependencies):
$env:CGO_ENABLED="0"; wails build -nopackage

# Windows executable + NSIS setup installer:
$env:CGO_ENABLED="0"; wails build -nsis
```
```bash
# Linux amd64 binary:
wails build -platform linux/amd64 -tags webkit2_41
```
Outputs are written to `build/bin/`:
- `build/bin/argon-download-manager.exe`
- `build/bin/Argon Download Manager-amd64-installer.exe`

---

## Project Structure

```text
├── main.go                    # Wails v2 entrypoint & embedded frontend assets
├── wails.json                 # Wails & Windows metadata configuration
├── frontend/                  # Embedded UI (index.html, styles.css, app.js, bridge.js, icon.png)
├── IMG/                       # README screenshots
├── build/                     # App icon (appicon.png), NSIS templates, and compiled binaries
└── internal/
    ├── app/                   # Wails-bound App struct, lifecycle, logging, clipboard watcher
    ├── companion/             # Opt-in LAN Phone Companion HTTP/SSE server, QR SVG, mobile UI
    ├── engine/                # Queue manager, HTTP segment worker, torrent worker, rate limiter, checksum
    ├── scheduler/             # Global & Day/Night time-window scheduler
    ├── storage/               # SQLite schema, migrations, downloads & settings repositories
    ├── system/                # URL/path/header validation, Windows accent reader, extension server, shutdown
    └── types/                 # Shared Go/JSON data models
```

---

## Contributing & Architecture Notes

- **Frontend–Backend Bridge**: `frontend/bridge.js` wraps `window.go.app.App` methods and `window.runtime.EventsOn` so the UI remains decoupled from Wails internals.
- **Security & Path Guards**: `ResolveSafePath` and `ResolveSafeFile` validate download, upload, and LAN file-pull paths against `..` traversal and symlink escapes outside the configured save folder. The local extension bridge binds strictly to `127.0.0.1:6800`, Phone Companion supports an optional 6-digit PIN (`HttpOnly` session cookie + brute-force rate limiting), and single-instance CLI forwarding uses a per-instance authenticated loopback endpoint (`instance.port`).
- **Persistence & Crash Recovery**: Application state is stored in `%AppData%\ArgonDownloadManager\argon.db` (SQLite WAL mode) and logs are written to `argon.log`. On reopen after an unclean exit, `RecoverInterrupted` resets `downloading`/`reconnecting` tasks to `paused` and `active` packets to `pending`, and `ResumeDownload` reconciles segment progress against the `.fgpart` size on disk.

---

## License

This project is licensed under the **MIT License**.
