package system

import "testing"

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
