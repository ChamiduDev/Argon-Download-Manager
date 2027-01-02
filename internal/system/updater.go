package system

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const GitHubLatestReleaseURL = "https://api.github.com/repos/ChamiduDev/Argon-Download-Manager/releases/latest"

// CurrentVersion is the running application version.
// It defaults to v1.1.1 and is automatically synced from wails.json at startup (or via -ldflags).
var CurrentVersion = "v1.1.1"

func SetCurrentVersion(v string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return
	}
	if !strings.HasPrefix(strings.ToLower(v), "v") {
		v = "v" + v
	}
	CurrentVersion = v
}

func SetCurrentVersionFromWailsJSON(raw []byte) {
	var doc struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	if err := json.Unmarshal(raw, &doc); err == nil && doc.Info.ProductVersion != "" {
		SetCurrentVersion(doc.Info.ProductVersion)
	}
}

type UpdateComponent struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	AssetName      string `json:"assetName"`
	AssetURL       string `json:"assetURL"`
	ExpectedSHA256 string `json:"expectedSha256,omitempty"`
	IsInstaller    bool   `json:"isInstaller"`
}

type UpdateInfo struct {
	Available      bool              `json:"available"`
	CurrentVersion string            `json:"currentVersion"`
	LatestVersion  string            `json:"latestVersion"`
	ReleaseNotes   string            `json:"releaseNotes"`
	AssetName      string            `json:"assetName"`
	AssetURL       string            `json:"assetURL"`
	ExpectedSHA256 string            `json:"expectedSha256,omitempty"`
	IsInstaller    bool              `json:"isInstaller"`
	ReleaseURL     string            `json:"releaseURL"`
	Components     []UpdateComponent `json:"components,omitempty"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Body    string        `json:"body"`
	HTMLURL string        `json:"html_url"`
	Assets  []githubAsset `json:"assets"`
}

var (
	checksumCacheMu sync.Mutex
	checksumCache   = make(map[string]string)
)

// CompareSemver compares two semantic version strings (e.g. "v1.0.5" vs "v1.1.0").
// Returns 1 if a > b, -1 if a < b, 0 if equal.
func CompareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa.nums[i] > pb.nums[i] {
			return 1
		}
		if pa.nums[i] < pb.nums[i] {
			return -1
		}
	}
	if pa.pre == "" && pb.pre != "" {
		return 1
	}
	if pa.pre != "" && pb.pre == "" {
		return -1
	}
	if pa.pre > pb.pre {
		return 1
	}
	if pa.pre < pb.pre {
		return -1
	}
	return 0
}

type semverParts struct {
	nums [3]int
	pre  string
}

func parseSemver(v string) semverParts {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.ToLower(v), "v")
	if idx := strings.IndexByte(v, '+'); idx >= 0 {
		v = v[:idx]
	}
	var pre string
	if idx := strings.IndexByte(v, '-'); idx >= 0 {
		pre = v[idx+1:]
		v = v[:idx]
	}
	segs := strings.Split(v, ".")
	var nums [3]int
	for i := 0; i < 3 && i < len(segs); i++ {
		n, _ := strconv.Atoi(segs[i])
		nums[i] = n
	}
	return semverParts{nums: nums, pre: pre}
}

func CheckForUpdates(ctx context.Context, endpoint string) (UpdateInfo, error) {
	if endpoint == "" {
		endpoint = GitHubLatestReleaseURL
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return UpdateInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Argon-Download-Manager/"+strings.TrimPrefix(CurrentVersion, "v"))

	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return UpdateInfo{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("update check returned HTTP %d", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return UpdateInfo{}, fmt.Errorf("decode release: %w", err)
	}

	preferPortable := runtime.GOOS == "windows" && IsPortableInstall(ResolveInstallDir())
	bestName, bestURL, isInstaller, checksumURL := selectUpdateAssetForInstall(runtime.GOOS, rel.TagName, rel.Assets, preferPortable)
	var expectedSHA string
	if bestURL != "" && checksumURL != "" {
		expectedSHA = fetchExpectedSHA256(ctx, checksumURL, bestName)
		if expectedSHA != "" {
			checksumCacheMu.Lock()
			checksumCache[bestURL] = expectedSHA
			checksumCacheMu.Unlock()
		}
	}

	var components []UpdateComponent
	if bestURL != "" {
		components = append(components, UpdateComponent{
			ID:             "app",
			Name:           "Argon Download Manager",
			AssetName:      bestName,
			AssetURL:       bestURL,
			ExpectedSHA256: expectedSHA,
			IsInstaller:    isInstaller,
		})
		for _, a := range rel.Assets {
			if strings.EqualFold(a.Name, "argon-extension.zip") && a.BrowserDownloadURL != "" {
				var extSHA string
				if checksumURL != "" {
					extSHA = fetchExpectedSHA256(ctx, checksumURL, a.Name)
					if extSHA != "" {
						checksumCacheMu.Lock()
						checksumCache[a.BrowserDownloadURL] = extSHA
						checksumCacheMu.Unlock()
					}
				}
				components = append(components, UpdateComponent{
					ID:             "extension",
					Name:           "Browser Extension",
					AssetName:      a.Name,
					AssetURL:       a.BrowserDownloadURL,
					ExpectedSHA256: extSHA,
					IsInstaller:    false,
				})
				break
			}
		}
	}

	available := rel.TagName != "" && CompareSemver(rel.TagName, CurrentVersion) > 0 && bestURL != ""
	return UpdateInfo{
		Available:      available,
		CurrentVersion: CurrentVersion,
		LatestVersion:  rel.TagName,
		ReleaseNotes:   rel.Body,
		AssetName:      bestName,
		AssetURL:       bestURL,
		ExpectedSHA256: expectedSHA,
		IsInstaller:    isInstaller,
		ReleaseURL:     rel.HTMLURL,
		Components:     components,
	}, nil
}

func selectUpdateAsset(goos, version string, assets []githubAsset) (bestName, bestURL string, isInstaller bool, checksumURL string) {
	return selectUpdateAssetForInstall(goos, version, assets, false)
}

func selectUpdateAssetForInstall(goos, version string, assets []githubAsset, preferPortable bool) (bestName, bestURL string, isInstaller bool, checksumURL string) {
	ver := strings.TrimPrefix(strings.TrimSpace(strings.ToLower(version)), "v")

	wantChecksum := "win-sha256.txt"
	if goos == "linux" {
		wantChecksum = "linux-sha256.txt"
	}
	for _, a := range assets {
		if strings.EqualFold(a.Name, wantChecksum) {
			checksumURL = a.BrowserDownloadURL
			break
		}
	}

	switch goos {
	case "windows":
		if ver != "" {
			wantSetup := fmt.Sprintf("argon-download-manager_%s_windows-setup.exe", ver)
			wantPortable := fmt.Sprintf("argon-download-manager_%s_windows-portable.exe", ver)
			if preferPortable {
				for _, a := range assets {
					if strings.EqualFold(a.Name, wantPortable) {
						return a.Name, a.BrowserDownloadURL, false, checksumURL
					}
				}
			}
			for _, a := range assets {
				if strings.EqualFold(a.Name, wantSetup) {
					return a.Name, a.BrowserDownloadURL, true, checksumURL
				}
			}
			for _, a := range assets {
				if strings.EqualFold(a.Name, wantPortable) {
					return a.Name, a.BrowserDownloadURL, false, checksumURL
				}
			}
		}
		for _, a := range assets {
			lower := strings.ToLower(a.Name)
			if !strings.HasSuffix(lower, ".exe") {
				continue
			}
			if preferPortable && strings.Contains(lower, "portable") {
				return a.Name, a.BrowserDownloadURL, false, checksumURL
			}
		}
		for _, a := range assets {
			lower := strings.ToLower(a.Name)
			if !strings.HasSuffix(lower, ".exe") {
				continue
			}
			if strings.HasSuffix(lower, "_windows-setup.exe") || strings.Contains(lower, "installer") || strings.Contains(lower, "setup") {
				return a.Name, a.BrowserDownloadURL, true, checksumURL
			}
			if bestURL == "" {
				bestName = a.Name
				bestURL = a.BrowserDownloadURL
			}
		}
	case "linux":
		if ver != "" {
			wantPortable := fmt.Sprintf("argon-download-manager_%s_linux-portable.tar.gz", ver)
			for _, a := range assets {
				if strings.EqualFold(a.Name, wantPortable) {
					return a.Name, a.BrowserDownloadURL, false, checksumURL
				}
			}
			wantDeb := fmt.Sprintf("argon-download-manager_%s_amd64-linux-setup.deb", ver)
			for _, a := range assets {
				if strings.EqualFold(a.Name, wantDeb) {
					bestName = a.Name
					bestURL = a.BrowserDownloadURL
					isInstaller = true
					break
				}
			}
		}
		// Fallback: prefer any *_linux-portable.tar.gz, then .deb; never select .exe.
		for _, a := range assets {
			lower := strings.ToLower(a.Name)
			if strings.HasSuffix(lower, ".exe") {
				continue
			}
			if strings.HasSuffix(lower, "_linux-portable.tar.gz") || (strings.HasSuffix(lower, ".tar.gz") && (strings.Contains(lower, "linux") || strings.Contains(lower, "portable"))) {
				return a.Name, a.BrowserDownloadURL, false, checksumURL
			}
			if strings.HasSuffix(lower, ".deb") && bestURL == "" {
				bestName = a.Name
				bestURL = a.BrowserDownloadURL
				isInstaller = true
			}
		}
	}
	return bestName, bestURL, isInstaller, checksumURL
}

func fetchExpectedSHA256(ctx context.Context, checksumURL, assetName string) string {
	if checksumURL == "" || assetName == "" {
		return ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return ""
	}
	resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	return parseSHA256Manifest(io.LimitReader(resp.Body, 256*1024), assetName)
}

func parseSHA256Manifest(r io.Reader, assetName string) string {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(fields[0]))
		name := strings.TrimPrefix(strings.Join(fields[1:], " "), "*")
		if strings.EqualFold(filepath.Base(name), assetName) && len(hash) == 64 {
			return hash
		}
	}
	return ""
}

func DownloadAndInstallUpdate(ctx context.Context, assetURL string, onProgress func(downloaded, total int64), onQuit func()) error {
	info := UpdateInfo{
		AssetURL: assetURL,
	}
	return DownloadAndInstallBundledUpdate(ctx, info, func(_ string, downloaded, total int64) {
		if onProgress != nil {
			onProgress(downloaded, total)
		}
	}, onQuit)
}

// DownloadAndInstallBundledUpdate downloads all release components to a staging directory,
// verifies SHA-256 checksums, rolls back/cleans up if any download fails, applies extension
// updates if present, and installs/restarts the main application in one flow.
func DownloadAndInstallBundledUpdate(ctx context.Context, info UpdateInfo, onProgress func(stage string, downloaded, total int64), onQuit func()) error {
	components := info.Components
	if len(components) == 0 && strings.TrimSpace(info.AssetURL) != "" {
		components = []UpdateComponent{{
			ID:             "app",
			Name:           "Argon Download Manager",
			AssetName:      info.AssetName,
			AssetURL:       info.AssetURL,
			ExpectedSHA256: info.ExpectedSHA256,
			IsInstaller:    info.IsInstaller,
		}}
	}
	if len(components) == 0 {
		return errors.New("no update components provided")
	}

	stageDir, err := os.MkdirTemp("", fmt.Sprintf("argon-update-%d-", os.Getpid()))
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	type stagedComponent struct {
		comp     UpdateComponent
		filePath string
		baseName string
	}
	var staged []stagedComponent
	totalCount := len(components)

	for i, comp := range components {
		stageLabel := fmt.Sprintf("Downloading %s (%d/%d)…", comp.Name, i+1, totalCount)
		if totalCount == 1 {
			stageLabel = fmt.Sprintf("Downloading %s…", comp.Name)
		}
		filePath, baseName, err := downloadUpdateFile(ctx, stageDir, comp, func(dl, tot int64) {
			if onProgress != nil {
				onProgress(stageLabel, dl, tot)
			}
		})
		if err != nil {
			return err
		}
		staged = append(staged, stagedComponent{comp: comp, filePath: filePath, baseName: baseName})
	}

	// Apply extension component first (if any) so app restart happens last.
	for _, sc := range staged {
		if sc.comp.ID == "extension" {
			if onProgress != nil {
				onProgress("Updating Browser Extension…", 1, 1)
			}
			if err := applyExtensionZipUpdate(sc.filePath); err != nil {
				return fmt.Errorf("apply extension update: %w", err)
			}
		}
	}

	// Apply primary application component.
	for _, sc := range staged {
		if sc.comp.ID != "extension" {
			if onProgress != nil {
				onProgress("Installing Argon Download Manager…", 1, 1)
			}
			keepStage = true
			return applyAppUpdate(sc.filePath, sc.baseName, onQuit)
		}
	}
	return nil
}

func downloadUpdateFile(ctx context.Context, stageDir string, comp UpdateComponent, onProgress func(downloaded, total int64)) (string, string, error) {
	u, err := url.Parse(strings.TrimSpace(comp.AssetURL))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return "", "", errors.New("invalid update asset URL")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, comp.AssetURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "Argon-Download-Manager/"+strings.TrimPrefix(CurrentVersion, "v"))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("download update failed: HTTP %d", resp.StatusCode)
	}

	baseName := SanitizeFilename(filepath.Base(u.Path))
	if comp.ID != "extension" && runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(baseName), ".exe") {
		baseName += ".exe"
	}
	tmpPath := filepath.Join(stageDir, baseName)
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", "", fmt.Errorf("create temp installer: %w", err)
	}

	hasher := sha256.New()
	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 64*1024)
	lastEmit := time.Time{}

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Close()
				_ = os.Remove(tmpPath)
				return "", "", wErr
			}
			_, _ = hasher.Write(buf[:n])
			downloaded += int64(n)
			if onProgress != nil && (time.Since(lastEmit) >= 100*time.Millisecond || readErr == io.EOF) {
				lastEmit = time.Now()
				onProgress(downloaded, total)
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			_ = f.Close()
			_ = os.Remove(tmpPath)
			return "", "", readErr
		}
	}
	_ = f.Close()
	if onProgress != nil {
		onProgress(downloaded, total)
	}

	expectedSHA := strings.TrimSpace(comp.ExpectedSHA256)
	if expectedSHA == "" {
		checksumCacheMu.Lock()
		expectedSHA = checksumCache[comp.AssetURL]
		checksumCacheMu.Unlock()
	}
	if expectedSHA != "" {
		actualSHA := hex.EncodeToString(hasher.Sum(nil))
		if !strings.EqualFold(actualSHA, expectedSHA) {
			_ = os.Remove(tmpPath)
			return "", "", fmt.Errorf("update checksum mismatch for %s: expected %s, got %s", baseName, expectedSHA, actualSHA)
		}
	}
	return tmpPath, baseName, nil
}

func applyExtensionZipUpdate(zipPath string) error {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	extDir := filepath.Join(filepath.Dir(exe), "extension")
	if info, statErr := os.Stat(extDir); statErr != nil || !info.IsDir() {
		// Extension folder is not present next to the executable (e.g. embedded-only build); skip cleanly.
		return nil
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		clean := filepath.Clean(f.Name)
		if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			return fmt.Errorf("unsafe zip entry: %s", f.Name)
		}
		target := filepath.Join(extDir, clean)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			// Non-writable install dir (e.g. Program Files without elevation); NSIS installer will update it.
			return nil
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return nil
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 20<<20))
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

func resolveCurrentExecutable() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, rErr := filepath.EvalSymlinks(exePath); rErr == nil && resolved != "" {
		exePath = resolved
	}
	return filepath.Clean(exePath), nil
}

func resolvedTempDir() string {
	tmp := os.TempDir()
	if r, err := filepath.EvalSymlinks(tmp); err == nil && r != "" {
		tmp = r
	}
	return filepath.Clean(tmp)
}

// ResolveInstallDir returns the active installation directory from the running executable
// (resolving symlinks), falling back to Windows uninstall registry metadata if needed.
func ResolveInstallDir() string {
	exePath, err := resolveCurrentExecutable()
	if err == nil && exePath != "" {
		dir := filepath.Clean(filepath.Dir(exePath))
		if !isPathUnder(dir, resolvedTempDir()) {
			return dir
		}
	}
	if regDir := readInstallDirFromRegistry(); regDir != "" {
		return regDir
	}
	if exePath != "" {
		return filepath.Clean(filepath.Dir(exePath))
	}
	return ""
}

func isPathUnder(path, parent string) bool {
	p := strings.ToLower(filepath.Clean(path))
	par := strings.ToLower(filepath.Clean(parent))
	return p == par || strings.HasPrefix(p, par+string(filepath.Separator))
}

// IsPortableInstall reports whether installDir appears to be a standalone/portable
// directory rather than an NSIS-installed directory.
func IsPortableInstall(installDir string) bool {
	dir := filepath.Clean(strings.TrimSpace(installDir))
	if dir == "" || dir == "." || isPathUnder(dir, resolvedTempDir()) || isPathUnder(dir, os.TempDir()) {
		return false
	}
	for _, name := range []string{"uninstall.exe", "uninst.exe"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			return false
		}
	}
	if regDir := readInstallDirFromRegistry(); regDir != "" && strings.EqualFold(filepath.Clean(regDir), dir) {
		return false
	}
	return true
}

func applyAppUpdate(tmpPath, baseName string, onQuit func()) error {
	lower := strings.ToLower(baseName)
	if runtime.GOOS == "linux" {
		if strings.HasSuffix(lower, ".deb") {
			return fmt.Errorf("downloaded Debian package to %s — install with: sudo apt install \"%s\"", tmpPath, tmpPath)
		}
		if strings.HasSuffix(lower, ".tar.gz") {
			if err := applyLinuxTarGzUpdate(tmpPath); err != nil {
				return err
			}
			if onQuit != nil {
				onQuit()
			}
			return nil
		}
		return errors.New("unsupported Linux update asset format")
	}

	if runtime.GOOS != "windows" {
		return errors.New("automatic binary replacement is only supported on Windows and Linux")
	}

	installDir := ResolveInstallDir()
	if strings.Contains(lower, "installer") || strings.Contains(lower, "setup") {
		if err := launchInstaller(tmpPath, installDir); err != nil {
			return fmt.Errorf("launch installer: %w", err)
		}
		if onQuit != nil {
			onQuit()
		}
		return nil
	}

	// Standalone/portable .exe: replace current executable in place via a short batch script after PID exits.
	exePath, err := resolveCurrentExecutable()
	if err != nil {
		return err
	}
	batPath := filepath.Join(os.TempDir(), fmt.Sprintf("argon-apply-%d.bat", os.Getpid()))
	script := fmt.Sprintf("@echo off\r\n"+
		":wait\r\n"+
		"tasklist /FI \"PID eq %d\" 2>NUL | find /I \"%d\" >NUL\r\n"+
		"if not errorlevel 1 (\r\n"+
		"  timeout /t 1 /nobreak >NUL\r\n"+
		"  goto wait\r\n"+
		")\r\n"+
		"move /Y \"%s\" \"%s\"\r\n"+
		"start \"\" \"%s\"\r\n"+
		"del \"%%~f0\"\r\n",
		os.Getpid(), os.Getpid(), tmpPath, exePath, exePath)
	if err := os.WriteFile(batPath, []byte(script), 0o644); err != nil {
		return fmt.Errorf("write updater script: %w", err)
	}
	if err := exec.Command("cmd", "/C", "start", "/MIN", "", batPath).Start(); err != nil {
		return fmt.Errorf("launch updater script: %w", err)
	}
	if onQuit != nil {
		onQuit()
	}
	return nil
}

func applyLinuxTarGzUpdate(tarGzPath string) error {
	f, err := os.Open(tarGzPath)
	if err != nil {
		return err
	}
	defer f.Close()
	defer os.Remove(tarGzPath)

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open update archive: %w", err)
	}
	defer gz.Close()

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	exeDir := filepath.Dir(exePath)
	tmpNew := filepath.Join(exeDir, fmt.Sprintf(".argon-new-%d", os.Getpid()))

	tr := tar.NewReader(gz)
	var extracted bool
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read update archive: %w", err)
		}
		if hdr.Typeflag == tar.TypeReg && filepath.Base(hdr.Name) == "argon-download-manager" {
			out, err := os.OpenFile(tmpNew, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
			if err != nil {
				return fmt.Errorf("create updated binary: %w", err)
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				_ = os.Remove(tmpNew)
				return err
			}
			_ = out.Close()
			extracted = true
			break
		}
	}
	if !extracted {
		return errors.New("argon-download-manager binary not found in update archive")
	}
	if err := os.Rename(tmpNew, exePath); err != nil {
		_ = os.Remove(tmpNew)
		return fmt.Errorf("replace binary: %w", err)
	}
	_ = exec.Command(exePath).Start()
	return nil
}
