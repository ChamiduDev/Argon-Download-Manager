# Argon Download Manager

**Argon Download Manager** is a lightweight, native desktop download manager built with **Go**, **Wails v2**, and **SQLite**, featuring a modern Dark/Light UI with zero frontend build step. It supports multi-segment HTTP/HTTPS downloads, `.torrent` files and `magnet:` links, FDM-style packet/block inspection, Day/Night and per-task scheduling, drag-and-drop queue prioritization, and a Windows NSIS installer.

![Argon Download Manager — Dark Mode](IMG/darkmod.png)

---

## Features

### Download Engine & Protocols
- **Multi-Segment HTTP/HTTPS**: Splits supported downloads into `1–16` concurrent byte-range segments with `.fgpart` pre-allocation, `ETag` / `If-Range` resume validation, and automatic fallback to single-stream for servers without range support.
- **Presigned & Signed URL Support**: Automatically handles URLs containing spaces and presigned cloud URLs (Cloudflare R2, AWS S3, GCS) by probing with `GET` (`Range: bytes=0-0`) when `HEAD` is restricted.
- **BitTorrent & Magnet Links**: Inspect `.torrent` files or `magnet:?` links before starting, select specific files to download, enable sequential downloading, and configure DHT, PEX, and automatic seed-ratio stopping.
- **Batch Downloads & Range Expansion**: Queue multiple links at once with `[01-12]` and `[a-d]` pattern expansion (up to 500 links per batch).
- **Expired Link Recovery**: Detects HTTP `401` / `403` / `410` responses as expired links and lets you refresh the URL (`RefreshLink`) without losing downloaded data.
- **Checksum Verification**: Built-in streaming **SHA-256** and **MD5** file verification against an expected hash.

### Queue, Priority & Scheduling
- **Concurrent Queue**: Configurable max active downloads (`1–10`) with automatic promotion of queued tasks.
- **Priority Reordering**: Reorder tasks using **Move Up / Move Down** buttons or **Drag-and-Drop** directly in the list, persisted in SQLite.
- **Per-Download Scheduling**: Choose between immediate start, a specific start/stop date & time (`scheduleAt` / `scheduleStop`), or global **Day** / **Night** time windows (including midnight-crossing windows).
- **Bandwidth Control**: Global download and upload speed limits (`KB/s`) powered by a shared token-bucket rate limiter, plus live 60-second speed sparklines.
- **Auto-Shutdown**: Persistent auto-shutdown setting in Settings, plus a session-only **One-Time Auto-Shutdown** power toggle in the header (with a 30-second cancellable countdown).

### Inspector, Appearance & System Integration
- **FDM-Style Packets / Blocks Inspector**: Expanded task details display a live visual block map and compact table (`#`, `Seg`, `Offset`, `Size`, `Done`, `State`: `done` / `active` / `pending`) with click-to-highlight.

![Argon Download Manager — Packet / Block Inspector](IMG/packet%20detail.png)

- **Themes & System Accent Color**: Light and Dark themes with automatic Windows DWM accent color detection (`HKCU\Software\Microsoft\Windows\DWM`), custom color picker, and preset swatches.
- **File Organization & Duplicates**: Optional auto-categorization into subfolders (`Video`, `Music`, `Archives`, `Programs`, `Documents`, `Images`, `Other`) and configurable duplicate handling (`Rename`, `Overwrite`, `Ask`).
- **Clipboard & Extension Bridge**: Optional clipboard link detection toast and a localhost HTTP listener (`127.0.0.1:6800` by default) exposing `/health` and `POST /api/downloads`.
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

### Windows Installer (End Users)
1. Download `Argon Download Manager-amd64-installer.exe` from the [Releases](https://github.com/ChamiduDev/Argon-Download-Manager/releases) page (or build it from source).
2. Run the installer to install **Argon Download Manager** with Start Menu and Desktop shortcuts.
3. Launch the app and click **New Download** (`Ctrl+N`) to add an HTTP/HTTPS URL, magnet link, `.torrent` file, or batch list.

### Keyboard Shortcuts & Tips
- `Ctrl+N` / `Cmd+N`: Open the **New Download** dialog.
- Click any task row to expand its **Details** view (URL/info-hash, save path, speed sparkline, segment breakdown, FDM packet map/table, and checksum verifier).
- Drag and drop task cards (or use the `↑` / `↓` buttons) to change queue priority.
- Click the header **power icon** to arm a one-time auto-shutdown for the current session only.

---

## Development & Building from Source

### Prerequisites
- **Go** `1.27+`
- **Wails CLI** `v2.11+` (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- **WebView2 Runtime** (pre-installed on Windows 10/11)
- **NSIS** (optional, required only for `-nsis` installer builds; e.g. `winget install NSIS.NSIS`)

### Run in Development Mode
```powershell
wails dev
```

### Run Tests & Static Checks
```powershell
go vet ./...
go test -v ./...
```

### Build Executable & Windows Installer
```powershell
# Portable executable only:
wails build -nopackage

# Executable + Windows NSIS setup installer:
wails build -nsis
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
    ├── engine/                # Queue manager, HTTP segment worker, torrent worker, rate limiter, checksum
    ├── scheduler/             # Global & Day/Night time-window scheduler
    ├── storage/               # SQLite schema, migrations, downloads & settings repositories
    ├── system/                # URL/path/header validation, Windows accent reader, extension server, shutdown
    └── types/                 # Shared Go/JSON data models
```

---

## Contributing & Architecture Notes

- **Frontend–Backend Bridge**: `frontend/bridge.js` wraps `window.go.app.App` methods and `window.runtime.EventsOn` so the UI remains decoupled from Wails internals.
- **Persistence**: Application state is stored in `%AppData%\ArgonDownloadManager\argon.db` (SQLite WAL mode) and logs are written to `%AppData%\ArgonDownloadManager\argon.log`.
- **Crash Recovery**: On startup, any download left in `downloading` is automatically reset to `paused` (with `active` packets reset to `pending`) so transfers can resume cleanly.

---

## License

This project is licensed under the **MIT License**.
