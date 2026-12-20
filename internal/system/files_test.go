package system

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flashget-go/internal/types"
)

func TestValidationAndSanitization(t *testing.T) {
	if err := ValidateURL("https://example.com/file.zip"); err != nil {
		t.Fatalf("expected valid https url, got %v", err)
	}
	if err := ValidateURL("magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"); err != nil {
		t.Fatalf("expected valid magnet url, got %v", err)
	}
	if err := ValidateURL("file:///etc/passwd"); err == nil {
		t.Fatalf("expected file:// scheme to be rejected")
	}
	if _, err := ParseHeaders("Referer: https://example.com\r\nEvil: injected"); err != nil {
		t.Fatalf("expected valid multiline headers, got %v", err)
	}
	if _, err := ParseHeaders("BadHeaderNoColon"); err == nil {
		t.Fatalf("expected invalid header to fail")
	}
	if got := SanitizeFilename("../../etc/passwd"); got != "passwd" {
		t.Fatalf("expected passwd, got %q", got)
	}
	if _, err := ValidateDir("relative/path"); err == nil {
		t.Fatalf("expected relative dir to fail")
	}
	if got := CategoryFor("movie.mkv"); got != "Video" {
		t.Fatalf("expected Video, got %q", got)
	}
	if c, err := GetAccentColor(); err != nil || len(c) != 7 || c[0] != '#' {
		t.Fatalf("expected #RRGGBB accent color, got %q err=%v", c, err)
	}
}

func TestResolveSafePathAndTraversalGuards(t *testing.T) {
	base := t.TempDir()
	outside := t.TempDir()

	p, err := ResolveSafePath(base, "Archives", "../../evil.zip")
	if err != nil {
		t.Fatalf("expected sanitized path inside base, got err=%v", err)
	}
	if !strings.HasPrefix(p, base) || strings.Contains(p, "..") {
		t.Fatalf("expected path inside %q without traversal, got %q", base, p)
	}

	// Symlink subdirectory inside base pointing outside base must be blocked if OS permits symlink creation.
	linkSub := filepath.Join(base, "EscapedSub")
	if err := os.Symlink(outside, linkSub); err == nil {
		if _, err := ResolveSafePath(base, "EscapedSub", "payload.exe"); err == nil {
			t.Fatalf("expected symlink escape to be rejected")
		}
	}
}

func TestExtensionServerLocalBridge(t *testing.T) {
	es := NewExtensionServer(func(reqs []types.Request) (types.AddResult, error) {
		return types.AddResult{Added: len(reqs)}, nil
	})

	srv := httptest.NewServer(es.Handler())
	defer srv.Close()

	// GET /health -> 200 OK
	hResp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health failed: %v", err)
	}
	_ = hResp.Body.Close()
	if hResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /health, got %d", hResp.StatusCode)
	}

	// OPTIONS /api/downloads -> 204 No Content with basic CORS headers
	optReq, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/downloads", nil)
	optReq.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	optResp, err := http.DefaultClient.Do(optReq)
	if err != nil {
		t.Fatalf("OPTIONS preflight failed: %v", err)
	}
	_ = optResp.Body.Close()
	if optResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 for OPTIONS preflight, got %d", optResp.StatusCode)
	}
	if optResp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected ACAO=*, got %q", optResp.Header.Get("Access-Control-Allow-Origin"))
	}

	// POST /api/downloads -> 200 OK
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/downloads", strings.NewReader(`{"url":"https://example.com/a.zip"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/downloads failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/downloads, got %d", resp.StatusCode)
	}
}
