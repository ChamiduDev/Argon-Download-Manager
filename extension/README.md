# Argon Download Manager — Browser Extension (MV3)

Manifest V3 extension for Chrome and Microsoft Edge that forwards browser downloads, context-menu links, and optional detected page media to Argon Download Manager over its local HTTP bridge (`http://127.0.0.1:6800`).

---

## Installation

1. In Argon Download Manager, open **Settings → Browser & System** and click **Download Extension** (or locate the `extension/` folder).
2. Extract `Argon-Download-Manager-Extension.zip`.
3. Open `chrome://extensions` (Chrome) or `edge://extensions` (Edge) and enable **Developer mode**.
4. Click **Load unpacked** and select the extracted extension folder.
5. Copy the **Bridge secret token** from **Settings → Browser & System** in Argon, open the extension popup, paste it into **Bridge secret token**, and click **Save**.
   - *(Optional)* Restrict access to your specific extension ID by pasting it into **Allowed extension ID(s)** in Argon **Settings → Browser & System**.

---

## Local Bridge HTTP API (`127.0.0.1:<port>`, default `6800`)

### Security & Authentication
- **Origin Validation**: Requests with an `Origin` header must originate from an extension scheme (`chrome-extension://<id>`, `moz-extension://<id>`, or `extension://<id>`). When **Allowed extension ID(s)** is configured, any other `Origin` is rejected with `403 Forbidden`.
- **Shared Secret Token**: `POST /api/downloads` requires the `X-Argon-Token` header matching the secret stored in `ArgonDownloadManager/bridge.token` (missing token returns `401 Unauthorized`; mismatched token returns `403 Forbidden`).

---

### `GET /health` (alias `GET /api/status`)
Health check endpoint used by the extension badge and popup. Does not expose the secret token.

**Response (`200 OK`, `application/json`):**
```json
{
  "ok": true,
  "connected": true,
  "port": 6800,
  "app": "Argon Download Manager",
  "authRequired": true
}
```

---

### `POST /api/downloads`
Queues a new download in Argon Download Manager.

**Required Headers:**
- `Content-Type: application/json`
- `X-Argon-Token: <bridge-secret-token>`

**Request Body (`application/json`):**
```json
{
  "url": "https://example.com/archive.zip",
  "name": "archive.zip",
  "dir": "",
  "headers": "Referer: https://example.com\nUser-Agent: Mozilla/5.0...",
  "cookies": "session=abc123",
  "force": false
}
```
| Field | Type | Required | Description |
|---|---|---|---|
| `url` | `string` | Yes | `http://`, `https://`, or `magnet:?` URL |
| `name` | `string` | No | Optional suggested filename (sanitized by backend) |
| `dir` | `string` | No | Optional target directory override |
| `headers` | `string` | No | Newline-separated `Name: value` headers (applied only when cookie/header sync is enabled) |
| `cookies` | `string` | No | Cookie header string (applied only when cookie/header sync is enabled) |
| `force` | `boolean` | No | Bypass duplicate suppression for explicit user actions |

**Response (`200 OK`, `application/json`):**
```json
{
  "added": 1,
  "duplicates": [],
  "conflicts": []
}
```

**Error Responses:**
- `400 Bad Request`: Invalid JSON or invalid URL/request.
- `401 Unauthorized`: Missing `X-Argon-Token` header.
- `403 Forbidden`: Invalid `X-Argon-Token` or disallowed `Origin`.
- `405 Method Not Allowed`: Non-`POST` method.
