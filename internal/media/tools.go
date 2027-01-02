package media

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	ytdlpLatestBaseURL = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/"
)

type ToolStatus struct {
	YtdlpInstalled bool   `json:"ytdlpInstalled"`
	YtdlpVersion   string `json:"ytdlpVersion"`
	YtdlpPath      string `json:"ytdlpPath"`
	ToolsDir       string `json:"toolsDir"`
}

func normalizeToolsDir(toolsDir string) string {
	dir := strings.TrimSpace(toolsDir)
	if dir == "" {
		dir = DefaultToolsDir()
	}
	dir = filepath.Clean(dir)
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// DefaultToolsDir returns the user-writable directory for optional media sidecar binaries.
func DefaultToolsDir() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(cfgDir) == "" {
		return normalizeToolsDir(filepath.Join(".", "tools"))
	}
	return filepath.Clean(filepath.Join(cfgDir, "ArgonDownloadManager", "tools"))
}

// ResolveYtdlpPath returns the normalized path to yt-dlp, preferring toolsDir before system PATH.
func ResolveYtdlpPath(toolsDir string) string {
	dir := normalizeToolsDir(toolsDir)
	cand := filepath.Join(dir, ytdlpBinaryName())
	if info, err := os.Stat(cand); err == nil && !info.IsDir() {
		return cand
	}
	if p, err := exec.LookPath(ytdlpBinaryName()); err == nil {
		if abs, aErr := filepath.Abs(filepath.Clean(p)); aErr == nil {
			return abs
		}
		return filepath.Clean(p)
	}
	if p, err := exec.LookPath("yt-dlp"); err == nil {
		if abs, aErr := filepath.Abs(filepath.Clean(p)); aErr == nil {
			return abs
		}
		return filepath.Clean(p)
	}
	return ""
}

// GetMediaToolStatus checks whether yt-dlp is available in toolsDir or PATH and reads its version.
func GetMediaToolStatus(ctx context.Context, toolsDir string) ToolStatus {
	dir := normalizeToolsDir(toolsDir)
	st := ToolStatus{ToolsDir: dir}
	binPath := ResolveYtdlpPath(dir)
	if binPath == "" {
		return st
	}
	st.YtdlpInstalled = true
	st.YtdlpPath = binPath

	if ver, err := probeYtdlpVersion(ctx, binPath); err == nil {
		st.YtdlpVersion = ver
	}
	return st
}

func probeYtdlpVersion(ctx context.Context, binPath string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	vCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(vCtx, binPath, "--version")
	configureHiddenCmd(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// InstallYtdlp downloads the official yt-dlp release binary into toolsDir,
// verifies SHA2-256SUMS, verifies the installed binary executes, and cleans up
// temporary staging files on failure.
func InstallYtdlp(ctx context.Context, toolsDir string, onProgress func(stage string, downloaded, total int64)) error {
	asset := ytdlpReleaseAssetName()
	return installYtdlpFromURLs(
		ctx,
		toolsDir,
		ytdlpLatestBaseURL+asset,
		ytdlpLatestBaseURL+"SHA2-256SUMS",
		asset,
		true,
		onProgress,
	)
}

func installYtdlpFromURLs(
	ctx context.Context,
	toolsDir, binURL, sumsURL, assetName string,
	verifyExec bool,
	onProgress func(stage string, downloaded, total int64),
) error {
	toolsDir = normalizeToolsDir(toolsDir)
	if ctx == nil {
		ctx = context.Background()
	}
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		return fmt.Errorf("create tools directory: %w", err)
	}

	stageDir, err := os.MkdirTemp("", "argon-ytdlp-*")
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(stageDir)

	if onProgress != nil {
		onProgress("Fetching checksums…", 0, 0)
	}
	expectedSHA, err := fetchExpectedSHA256(ctx, sumsURL, assetName)
	if err != nil {
		return fmt.Errorf("verify release checksums: %w", err)
	}

	stageFile := filepath.Join(stageDir, ytdlpBinaryName())
	actualSHA, err := downloadFileWithSHA256(ctx, binURL, stageFile, func(dl, tot int64) {
		if onProgress != nil {
			onProgress("Downloading yt-dlp…", dl, tot)
		}
	})
	if err != nil {
		return err
	}

	if expectedSHA != "" && !strings.EqualFold(actualSHA, expectedSHA) {
		return fmt.Errorf("yt-dlp checksum mismatch: expected %s, got %s", expectedSHA, actualSHA)
	}

	if err := os.Chmod(stageFile, 0o755); err != nil {
		return fmt.Errorf("set executable permissions: %w", err)
	}

	destPath := filepath.Join(toolsDir, ytdlpBinaryName())
	if err := moveOrCopyFile(stageFile, destPath); err != nil {
		return fmt.Errorf("install yt-dlp: %w", err)
	}
	if err := os.Chmod(destPath, 0o755); err != nil {
		return fmt.Errorf("set final permissions: %w", err)
	}
	if _, err := os.Stat(destPath); err != nil {
		return fmt.Errorf("yt-dlp binary missing after install at %s: %w", destPath, err)
	}
	if verifyExec {
		if onProgress != nil {
			onProgress("Verifying yt-dlp…", 1, 1)
		}
		if _, err := probeYtdlpVersion(ctx, destPath); err != nil {
			return fmt.Errorf("yt-dlp was downloaded to %s but failed to execute (antivirus or permissions may be blocking it): %w", destPath, err)
		}
	}
	if onProgress != nil {
		onProgress("yt-dlp installed", 1, 1)
	}
	return nil
}

// UpdateYtdlp updates yt-dlp in toolsDir (or installs it if missing).
func UpdateYtdlp(ctx context.Context, toolsDir string, onProgress func(stage string, downloaded, total int64)) error {
	if strings.TrimSpace(toolsDir) == "" {
		toolsDir = DefaultToolsDir()
	}
	localBin := filepath.Join(toolsDir, ytdlpBinaryName())
	if info, err := os.Stat(localBin); err == nil && !info.IsDir() {
		if onProgress != nil {
			onProgress("Checking for yt-dlp updates…", 0, 0)
		}
		uCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(uCtx, localBin, "-U")
		configureHiddenCmd(cmd)
		if err := cmd.Run(); err == nil {
			if onProgress != nil {
				onProgress("yt-dlp is up to date", 1, 1)
			}
			return nil
		}
	}
	return InstallYtdlp(ctx, toolsDir, onProgress)
}

func fetchExpectedSHA256(ctx context.Context, sumsURL, assetName string) (string, error) {
	if strings.TrimSpace(sumsURL) == "" {
		return "", nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, sumsURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Argon-Download-Manager")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 512*1024))
	for sc.Scan() {
		fields := strings.Fields(strings.TrimSpace(sc.Text()))
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		if strings.EqualFold(filepath.Base(name), assetName) && len(hash) == 64 {
			return hash, nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("checksum entry not found for %s", assetName)
}

func downloadFileWithSHA256(ctx context.Context, rawURL, destPath string, onProgress func(downloaded, total int64)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Argon-Download-Manager")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 64*1024)
	lastEmit := time.Time{}

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				return "", wErr
			}
			_, _ = h.Write(buf[:n])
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
			return "", readErr
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func moveOrCopyFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmpDst := dst + ".tmp"
	out, err := os.OpenFile(tmpDst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmpDst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmpDst)
		return err
	}
	if err := os.Rename(tmpDst, dst); err != nil {
		_ = os.Remove(tmpDst)
		return errors.New("replace target binary: " + err.Error())
	}
	return nil
}
