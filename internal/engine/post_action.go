package engine

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"flashget-go/internal/types"
)

const maxExtractFileBytes = 4 << 30 // 4 GiB safety cap per extracted entry

// ExtractArchiveSafe extracts a .zip, .tar.gz, or .tgz archive into destDir,
// rejecting path traversal (zip-slip), absolute paths, and symlinks.
func ExtractArchiveSafe(archivePath, destDir string) (string, error) {
	if strings.TrimSpace(archivePath) == "" || strings.TrimSpace(destDir) == "" {
		return "", errors.New("invalid archive or destination path")
	}
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(absDest, 0o755); err != nil {
		return "", fmt.Errorf("create extract directory: %w", err)
	}

	lower := strings.ToLower(archivePath)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		if err := extractZipSafe(archivePath, absDest); err != nil {
			return "", err
		}
		return absDest, nil
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		if err := extractTarGzSafe(archivePath, absDest); err != nil {
			return "", err
		}
		return absDest, nil
	default:
		return "", fmt.Errorf("unsupported archive format: %s", filepath.Base(archivePath))
	}
}

func safeArchiveTarget(absDest, entryName string) (string, error) {
	if strings.ContainsRune(entryName, '\x00') {
		return "", fmt.Errorf("invalid archive entry name: %q", entryName)
	}
	clean := filepath.Clean(filepath.FromSlash(entryName))
	if clean == "." || clean == "" {
		return absDest, nil
	}
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("unsafe archive path traversal: %s", entryName)
	}
	target := filepath.Join(absDest, clean)
	rel, err := filepath.Rel(absDest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe archive path escape: %s", entryName)
	}
	return target, nil
}

func extractZipSafe(zipPath, absDest string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe symlink in zip: %s", f.Name)
		}
		target, err := safeArchiveTarget(absDest, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, maxExtractFileBytes))
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

func extractTarGzSafe(tarGzPath, absDest string) error {
	f, err := os.Open(tarGzPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open gzip: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar: %w", err)
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			return fmt.Errorf("unsafe link in tar archive: %s", hdr.Name)
		}
		target, err := safeArchiveTarget(absDest, hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, io.LimitReader(tr, maxExtractFileBytes))
			_ = out.Close()
			if copyErr != nil {
				return copyErr
			}
		}
	}
	return nil
}

func computeFileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// RunPostDownloadActions executes configured post-download verification, archive extraction,
// and optional shell command for a completed download.
func RunPostDownloadActions(ctx context.Context, d *types.Download, defaults types.Settings) (string, error) {
	if d == nil || d.SavePath == "" {
		return "", nil
	}
	var notes []string

	if d.VerifySHA256 || defaults.DefaultVerifySHA256 {
		sum, err := computeFileSHA256(d.SavePath)
		if err != nil {
			return "", fmt.Errorf("SHA-256 verification failed: %w", err)
		}
		exp := strings.ToLower(strings.TrimSpace(d.ExpectedSHA256))
		if exp != "" && !strings.EqualFold(sum, exp) {
			return "", fmt.Errorf("SHA-256 mismatch: expected %s, got %s", exp, sum)
		}
		if len(sum) >= 12 {
			notes = append(notes, "SHA-256 OK ("+sum[:12]+"…)")
		} else {
			notes = append(notes, "SHA-256 OK")
		}
	}

	if d.AutoExtract || defaults.DefaultAutoExtract {
		lower := strings.ToLower(d.SavePath)
		if strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
			base := strings.TrimSuffix(d.SavePath, filepath.Ext(d.SavePath))
			if strings.HasSuffix(lower, ".tar.gz") {
				base = strings.TrimSuffix(d.SavePath, ".tar.gz")
			}
			dest, err := ExtractArchiveSafe(d.SavePath, base)
			if err != nil {
				return strings.Join(notes, "; "), fmt.Errorf("auto-extract failed: %w", err)
			}
			notes = append(notes, "Extracted to "+filepath.Base(dest))
		}
	}

	cmdStr := strings.TrimSpace(d.PostCommand)
	if cmdStr == "" {
		cmdStr = strings.TrimSpace(defaults.DefaultPostCommand)
	}
	if cmdStr != "" {
		cmdCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		replaced := strings.ReplaceAll(cmdStr, "{file}", d.SavePath)
		replaced = strings.ReplaceAll(replaced, "{dir}", filepath.Dir(d.SavePath))
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(cmdCtx, "cmd", "/C", replaced)
		} else {
			cmd = exec.CommandContext(cmdCtx, "sh", "-c", replaced)
		}
		cmd.Env = append(os.Environ(),
			"ARGON_FILE="+d.SavePath,
			"ARGON_DIR="+filepath.Dir(d.SavePath),
			"ARGON_ID="+d.ID,
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			return strings.Join(notes, "; "), fmt.Errorf("post-command failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		notes = append(notes, "Post-command OK")
	}

	return strings.Join(notes, "; "), nil
}
