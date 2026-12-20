package system

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var categoryPatterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"Video", regexp.MustCompile(`(?i)\.(mp4|mkv|mov|avi|webm)$`)},
	{"Music", regexp.MustCompile(`(?i)\.(mp3|flac|wav|aac)$`)},
	{"Archives", regexp.MustCompile(`(?i)\.(zip|rar|7z|gz|xz|tar|zst)$`)},
	{"Programs", regexp.MustCompile(`(?i)\.(exe|msi|dmg|apk|deb|appimage|iso)$`)},
	{"Documents", regexp.MustCompile(`(?i)\.(pdf|docx?|xlsx?|epub|txt)$`)},
	{"Images", regexp.MustCompile(`(?i)\.(jpe?g|png|gif|webp)$`)},
}

func CategoryFor(name string) string {
	for _, c := range categoryPatterns {
		if c.re.MatchString(name) {
			return c.name
		}
	}
	return "Other"
}

// ValidateURL ensures only http, https, or magnet links are accepted.
func ValidateURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("empty URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return errors.New("URL missing host")
		}
		return nil
	case "magnet":
		if !strings.Contains(raw, "xt=urn:btih:") {
			return errors.New("invalid magnet link")
		}
		return nil
	default:
		return fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}
}

// SanitizeFilename strips directory components and illegal characters.
func SanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	if name == "." || name == "/" || name == "" {
		return "download"
	}
	var b strings.Builder
	for _, r := range name {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" || out == "." || out == ".." {
		return "download"
	}
	return out
}

func resolveDeepestExisting(p string) (string, error) {
	cur := filepath.Clean(p)
	var tail []string
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cur, nil
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// ResolveSafePath resolves a target file path inside baseDir, blocking "..",
// path traversal, and symlink escapes outside baseDir.
func ResolveSafePath(baseDir, subDir, filename string) (string, error) {
	if strings.TrimSpace(baseDir) == "" {
		return "", errors.New("empty base directory")
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", fmt.Errorf("resolve base directory: %w", err)
	}
	resolvedBase, err := resolveDeepestExisting(absBase)
	if err != nil {
		return "", fmt.Errorf("resolve base symlinks: %w", err)
	}

	safeName := SanitizeFilename(filename)
	target := filepath.Join(absBase, safeName)
	if subDir != "" {
		safeSub := SanitizeFilename(subDir)
		target = filepath.Join(absBase, safeSub, safeName)
	}

	rel, err := filepath.Rel(absBase, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("path escapes download directory")
	}

	resolvedTarget, err := resolveDeepestExisting(target)
	if err != nil {
		return "", fmt.Errorf("resolve target symlinks: %w", err)
	}
	relResolved, err := filepath.Rel(resolvedBase, resolvedTarget)
	if err != nil || relResolved == ".." || strings.HasPrefix(relResolved, ".."+string(filepath.Separator)) || filepath.IsAbs(relResolved) {
		return "", errors.New("symlink escapes download directory")
	}
	return target, nil
}

// NameFromURL derives a safe filename from an HTTP URL or magnet link.
func NameFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "download"
	}
	if strings.EqualFold(u.Scheme, "magnet") {
		if dn := u.Query().Get("dn"); dn != "" {
			return SanitizeFilename(dn)
		}
		return "magnet-download"
	}
	seg := filepath.Base(u.Path)
	if seg == "" || seg == "." || seg == "/" {
		return "index.html"
	}
	if dec, err := url.PathUnescape(seg); err == nil && dec != "" {
		seg = dec
	}
	return SanitizeFilename(seg)
}

// ValidateDir verifies the target save directory is clean and absolute (or resolves to one).
func ValidateDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", errors.New("save directory cannot be empty")
	}
	clean := filepath.Clean(dir)
	if !filepath.IsAbs(clean) {
		return "", fmt.Errorf("save directory must be an absolute path: %s", dir)
	}
	return clean, nil
}

// ParseHeaders validates custom headers and rejects CRLF injection.
func ParseHeaders(raw string) (map[string]string, error) {
	out := make(map[string]string)
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.ContainsAny(line, "\r\n") {
			return nil, errors.New("invalid newline in header")
		}
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			return nil, fmt.Errorf("invalid header line %q", line)
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		if strings.ContainsAny(k, " \t\r\n") || strings.ContainsAny(v, "\r\n") {
			return nil, fmt.Errorf("invalid header %q", k)
		}
		out[k] = v
	}
	return out, nil
}

// ValidateCookies rejects CRLF injection in the Cookie header value.
func ValidateCookies(cookies string) (string, error) {
	if strings.ContainsAny(cookies, "\r\n") {
		return "", errors.New("invalid newline in cookies")
	}
	return strings.TrimSpace(cookies), nil
}

// UniqueName generates "stem (1).ext", "stem (2).ext", etc. avoiding existing names.
func UniqueName(name string, exists func(string) bool) string {
	if !exists(name) {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem = name
		ext = ""
	}
	for i := 1; ; i++ {
		cand := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if !exists(cand) {
			return cand
		}
	}
}

// OpenFolder reveals targetPath in the OS file explorer.
func OpenFolder(targetPath string) error {
	if targetPath == "" {
		return errors.New("empty path")
	}
	_, statErr := os.Stat(targetPath)
	dir := filepath.Dir(targetPath)
	switch runtime.GOOS {
	case "windows":
		if statErr == nil {
			return exec.Command("explorer", "/select,", targetPath).Start()
		}
		return exec.Command("explorer", dir).Start()
	case "darwin":
		if statErr == nil {
			return exec.Command("open", "-R", targetPath).Start()
		}
		return exec.Command("open", dir).Start()
	default:
		return exec.Command("xdg-open", dir).Start()
	}
}

// OpenFile opens targetPath using the OS default application (falling back to OpenFolder if missing).
func OpenFile(targetPath string) error {
	if targetPath == "" {
		return errors.New("empty path")
	}
	if _, err := os.Stat(targetPath); err != nil {
		return OpenFolder(targetPath)
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", targetPath).Start()
	case "darwin":
		return exec.Command("open", targetPath).Start()
	default:
		return exec.Command("xdg-open", targetPath).Start()
	}
}

// ShutdownPC initiates an immediate OS shutdown.
func ShutdownPC() error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("shutdown", "/s", "/t", "0").Start()
	case "darwin":
		return exec.Command("osascript", "-e", `tell app "System Events" to shut down`).Start()
	default:
		return exec.Command("systemctl", "poweroff").Start()
	}
}
