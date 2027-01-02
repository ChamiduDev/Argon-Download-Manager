package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestGetMediaToolStatusDetection(t *testing.T) {
	t.Setenv("PATH", "")
	toolsDir := t.TempDir()

	st := GetMediaToolStatus(context.Background(), toolsDir)
	if st.YtdlpInstalled {
		t.Fatalf("expected YtdlpInstalled=false in empty toolsDir, got %+v", st)
	}
	if st.ToolsDir != toolsDir {
		t.Fatalf("expected ToolsDir=%q, got %q", toolsDir, st.ToolsDir)
	}

	binPath := filepath.Join(toolsDir, ytdlpBinaryName())
	if err := os.WriteFile(binPath, []byte("dummy"), 0o755); err != nil {
		t.Fatalf("write dummy binary: %v", err)
	}

	st2 := GetMediaToolStatus(context.Background(), toolsDir)
	if !st2.YtdlpInstalled {
		t.Fatalf("expected YtdlpInstalled=true when binary exists in toolsDir")
	}
}

func TestInstallYtdlpSuccessAndTempCleanupOnFailure(t *testing.T) {
	payload := []byte("yt-dlp-test-binary-payload")
	sum := sha256.Sum256(payload)
	goodHex := hex.EncodeToString(sum[:])

	asset := ytdlpReleaseAssetName()

	// 1. Successful install with valid SHA2-256SUMS
	srvOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/SHA2-256SUMS":
			_, _ = w.Write([]byte(goodHex + "  " + asset + "\n"))
		case "/" + asset:
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvOK.Close()

	toolsDir := filepath.Join(t.TempDir(), "tools")
	if err := installYtdlpFromURLs(context.Background(), toolsDir, srvOK.URL+"/"+asset, srvOK.URL+"/SHA2-256SUMS", asset, false, nil); err != nil {
		t.Fatalf("installYtdlpFromURLs failed: %v", err)
	}
	gotBytes, err := os.ReadFile(filepath.Join(toolsDir, ytdlpBinaryName()))
	if err != nil || string(gotBytes) != string(payload) {
		t.Fatalf("installed binary mismatch: err=%v len=%d", err, len(gotBytes))
	}

	// Verify GetMediaToolStatus immediately detects the installed binary with normalized paths.
	t.Setenv("PATH", "")
	st := GetMediaToolStatus(context.Background(), toolsDir+string(filepath.Separator)+".."+string(filepath.Separator)+"tools")
	wantDir, _ := filepath.Abs(filepath.Clean(toolsDir))
	wantBin := filepath.Join(wantDir, ytdlpBinaryName())
	if !st.YtdlpInstalled || st.ToolsDir != wantDir || st.YtdlpPath != wantBin {
		t.Fatalf("install-then-detect mismatch: got %+v, want dir=%q bin=%q", st, wantDir, wantBin)
	}

	// 2. Checksum mismatch must fail and clean up temp staging directory
	srvBad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/SHA2-256SUMS":
			_, _ = w.Write([]byte("0000000000000000000000000000000000000000000000000000000000000000  " + asset + "\n"))
		case "/" + asset:
			_, _ = w.Write(payload)
		}
	}))
	defer srvBad.Close()

	before, _ := filepath.Glob(filepath.Join(os.TempDir(), "argon-ytdlp-*"))
	badDir := filepath.Join(t.TempDir(), "tools-bad")
	if err := installYtdlpFromURLs(context.Background(), badDir, srvBad.URL+"/"+asset, srvBad.URL+"/SHA2-256SUMS", asset, false, nil); err == nil {
		t.Fatalf("expected checksum mismatch error")
	}
	after, _ := filepath.Glob(filepath.Join(os.TempDir(), "argon-ytdlp-*"))
	if len(after) > len(before) {
		t.Fatalf("expected temp staging dir cleanup on failure: before=%d after=%d", len(before), len(after))
	}
	if _, err := os.Stat(filepath.Join(badDir, ytdlpBinaryName())); err == nil {
		t.Fatalf("expected no binary installed on checksum failure")
	}

	// 3. When verifyExec=true and downloaded file cannot execute, surface clear AV/permission error.
	execFailDir := filepath.Join(t.TempDir(), "tools-execfail")
	if err := installYtdlpFromURLs(context.Background(), execFailDir, srvOK.URL+"/"+asset, srvOK.URL+"/SHA2-256SUMS", asset, true, nil); err == nil {
		t.Fatalf("expected execution verification error on dummy non-executable payload")
	}
}
