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

func TestExtensionServerOriginAndTokenAuth(t *testing.T) {
	es := NewExtensionServer(func(reqs []types.Request) (types.AddResult, error) {
		return types.AddResult{Added: len(reqs)}, nil
	})
	es.SetToken("secret-token-123")
	es.SetAllowedOrigins("chrome-extension://abcdefghijklmnop")

	srv := httptest.NewServer(es.Handler())
	defer srv.Close()

	post := func(origin, token string) int {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/downloads", strings.NewReader(`{"url":"https://example.com/a.zip"}`))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if token != "" {
			req.Header.Set("X-Argon-Token", token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	// Disallowed web origin -> 403
	if code := post("https://evil.example.com", "secret-token-123"); code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed web origin, got %d", code)
	}
	// Mismatched extension origin -> 403
	if code := post("chrome-extension://wrongid", "secret-token-123"); code != http.StatusForbidden {
		t.Fatalf("expected 403 for mismatched extension origin, got %d", code)
	}
	// Missing token -> 401
	if code := post("chrome-extension://abcdefghijklmnop", ""); code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing token, got %d", code)
	}
	// Wrong token -> 403
	if code := post("chrome-extension://abcdefghijklmnop", "bad-token"); code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong token, got %d", code)
	}
	// Valid origin + valid token -> 200
	if code := post("chrome-extension://abcdefghijklmnop", "secret-token-123"); code != http.StatusOK {
		t.Fatalf("expected 200 for valid origin and token, got %d", code)
	}
}
