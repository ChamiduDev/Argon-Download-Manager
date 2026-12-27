package media

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type MediaFormat struct {
	FormatID   string `json:"formatId"`
	Ext        string `json:"ext"`
	Resolution string `json:"resolution"`
	Height     int    `json:"height"`
	Kind       string `json:"kind"` // "video" (pre-muxed) or "audio"
	Label      string `json:"label"`
	Filesize   int64  `json:"filesize"`
}

type MediaProbeResult struct {
	Title       string        `json:"title"`
	DurationSec float64       `json:"durationSec"`
	Thumbnail   string        `json:"thumbnail"`
	URL         string        `json:"url"`
	Formats     []MediaFormat `json:"formats"`
}

type MediaDownloadRequest struct {
	URL          string `json:"url"`
	FormatID     string `json:"formatId"`
	Kind         string `json:"kind"` // "video" or "audio"
	Title        string `json:"title,omitempty"`
	Thumbnail    string `json:"thumbnail,omitempty"`
	FormatLabel  string `json:"formatLabel,omitempty"`
	DurationText string `json:"durationText,omitempty"`
}

type MediaDownloadProgress struct {
	Stage    string  `json:"stage"`
	Percent  float64 `json:"percent"`
	Speed    string  `json:"speed,omitempty"`
	SizeText string  `json:"sizeText,omitempty"`
	ETA      string  `json:"eta,omitempty"`
}

func validateHTTPURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (!strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https")) {
		return "", errors.New("enter a valid http or https URL")
	}
	return u.String(), nil
}

// ProbeMediaURL runs yt-dlp metadata extraction and returns pre-muxed video
// and direct audio-only formats (no ffmpeg required).
func ProbeMediaURL(ctx context.Context, toolsDir, rawURL string) (MediaProbeResult, error) {
	cleanURL, err := validateHTTPURL(rawURL)
	if err != nil {
		return MediaProbeResult{}, err
	}
	bin := ResolveYtdlpPath(toolsDir)
	if bin == "" {
		return MediaProbeResult{}, errors.New("yt-dlp is not installed")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	pCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	cmd := exec.CommandContext(pCtx, bin, "--dump-single-json", "--no-playlist", "--no-warnings", cleanURL)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	configureHiddenCmd(cmd)
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return MediaProbeResult{}, fmt.Errorf("probe failed: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return MediaProbeResult{}, fmt.Errorf("probe failed: %w", err)
	}

	var doc struct {
		Title     string  `json:"title"`
		Duration  float64 `json:"duration"`
		Thumbnail string  `json:"thumbnail"`
		Formats   []struct {
			FormatID       string  `json:"format_id"`
			Ext            string  `json:"ext"`
			Resolution     string  `json:"resolution"`
			Height         int     `json:"height"`
			VCodec         string  `json:"vcodec"`
			ACodec         string  `json:"acodec"`
			Filesize       int64   `json:"filesize"`
			FilesizeApprox float64 `json:"filesize_approx"`
			ABR            float64 `json:"abr"`
		} `json:"formats"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return MediaProbeResult{}, fmt.Errorf("parse media metadata: %w", err)
	}

	var videos, audios []MediaFormat
	for _, f := range doc.Formats {
		if f.FormatID == "" {
			continue
		}
		sz := f.Filesize
		if sz <= 0 && f.FilesizeApprox > 0 {
			sz = int64(f.FilesizeApprox)
		}
		hasVideo := f.VCodec != "" && f.VCodec != "none"
		hasAudio := f.ACodec != "" && f.ACodec != "none"
		if hasVideo && hasAudio {
			res := f.Resolution
			if f.Height > 0 {
				res = fmt.Sprintf("%dp", f.Height)
			} else if res == "" {
				res = "video"
			}
			videos = append(videos, MediaFormat{
				FormatID:   f.FormatID,
				Ext:        f.Ext,
				Resolution: res,
				Height:     f.Height,
				Kind:       "video",
				Label:      fmt.Sprintf("%s (%s)", res, strings.ToUpper(f.Ext)),
				Filesize:   sz,
			})
		} else if !hasVideo && hasAudio && (strings.EqualFold(f.Ext, "m4a") || strings.EqualFold(f.Ext, "webm") || strings.EqualFold(f.Ext, "mp3")) {
			kbps := ""
			if f.ABR > 0 {
				kbps = fmt.Sprintf(" · %.0f kbps", f.ABR)
			}
			audios = append(audios, MediaFormat{
				FormatID: f.FormatID,
				Ext:      f.Ext,
				Kind:     "audio",
				Label:    fmt.Sprintf("Audio (%s%s)", strings.ToUpper(f.Ext), kbps),
				Filesize: sz,
			})
		}
	}

	sort.SliceStable(videos, func(i, j int) bool { return videos[i].Height > videos[j].Height })
	formats := append(videos, audios...)

	return MediaProbeResult{
		Title:       doc.Title,
		DurationSec: doc.Duration,
		Thumbnail:   doc.Thumbnail,
		URL:         cleanURL,
		Formats:     formats,
	}, nil
}

var (
	ytdlpPctRe   = regexp.MustCompile(`\[download\]\s+(\d+(?:\.\d+)?)%`)
	ytdlpSizeRe  = regexp.MustCompile(`\bof\s+~?\s*([0-9.]+\s*[KMGTP]?i?B)\b`)
	ytdlpSpeedRe = regexp.MustCompile(`\bat\s+([0-9.]+\s*[KMGTP]?i?B/s)\b`)
	ytdlpETARe   = regexp.MustCompile(`\bETA\s+([0-9:]+)\b`)
)

// DownloadMedia downloads a single media item directly into saveDir using yt-dlp
// without ffmpeg post-processing.
func DownloadMedia(
	ctx context.Context,
	toolsDir, saveDir string,
	req MediaDownloadRequest,
	onProgress func(p MediaDownloadProgress),
) (string, error) {
	cleanURL, err := validateHTTPURL(req.URL)
	if err != nil {
		return "", err
	}
	bin := ResolveYtdlpPath(toolsDir)
	if bin == "" {
		return "", errors.New("yt-dlp is not installed")
	}
	if strings.TrimSpace(saveDir) == "" {
		return "", errors.New("save directory is required")
	}
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		return "", fmt.Errorf("create save directory: %w", err)
	}

	formatSpec := strings.TrimSpace(req.FormatID)
	if formatSpec == "" {
		if strings.EqualFold(req.Kind, "audio") {
			formatSpec = "bestaudio[ext=m4a]/bestaudio"
		} else {
			formatSpec = "best[ext=mp4]/best"
		}
	}

	if ctx == nil {
		ctx = context.Background()
	}
	outTpl := filepath.Join(saveDir, "%(title).120B [%(id)s].%(ext)s")
	finalPath, err := runYtdlpDownload(ctx, bin, cleanURL, formatSpec, outTpl, nil, onProgress)
	if err != nil && ctx.Err() == nil && (strings.Contains(err.Error(), "403") || strings.Contains(strings.ToLower(err.Error()), "forbidden")) {
		if onProgress != nil {
			onProgress(MediaDownloadProgress{Stage: "Retrying with alternate client…", Percent: 0})
		}
		fallbackFmt := formatSpec
		if !strings.Contains(fallbackFmt, "/") {
			if strings.EqualFold(req.Kind, "audio") {
				fallbackFmt += "/bestaudio[ext=m4a]/bestaudio"
			} else {
				fallbackFmt += "/best[ext=mp4]/best"
			}
		}
		finalPath, err = runYtdlpDownload(
			ctx, bin, cleanURL, fallbackFmt, outTpl,
			[]string{"--extractor-args", "youtube:player_client=android_vr,ios,web", "--force-ipv4"},
			onProgress,
		)
		if err != nil && (strings.Contains(err.Error(), "403") || strings.Contains(strings.ToLower(err.Error()), "forbidden")) {
			return "", fmt.Errorf("%w (try clicking 'Check Update' for yt-dlp)", err)
		}
	}
	if err != nil {
		return "", err
	}
	if onProgress != nil {
		onProgress(MediaDownloadProgress{Stage: "Completed", Percent: 100})
	}
	return finalPath, nil
}

func runYtdlpDownload(
	ctx context.Context,
	bin, cleanURL, formatSpec, outTpl string,
	extraArgs []string,
	onProgress func(p MediaDownloadProgress),
) (string, error) {
	args := []string{
		"--newline",
		"--no-playlist",
		"--no-warnings",
		"--no-simulate",
		"--no-cache-dir",
		"--retries", "3",
		"--fragment-retries", "3",
	}
	args = append(args, extraArgs...)
	args = append(args, "-f", formatSpec, "-o", outTpl, "--print", "after_move:filepath", cleanURL)

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	configureHiddenCmd(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return "", err
	}

	var finalPath string
	var lastErrLine string
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if m := ytdlpPctRe.FindStringSubmatch(line); len(m) == 2 {
			if p, pErr := strconv.ParseFloat(m[1], 64); pErr == nil && onProgress != nil {
				prog := MediaDownloadProgress{Stage: "Downloading…", Percent: p}
				if sm := ytdlpSizeRe.FindStringSubmatch(line); len(sm) == 2 {
					prog.SizeText = strings.TrimSpace(sm[1])
				}
				if sp := ytdlpSpeedRe.FindStringSubmatch(line); len(sp) == 2 {
					prog.Speed = strings.TrimSpace(sp[1])
				}
				if et := ytdlpETARe.FindStringSubmatch(line); len(et) == 2 {
					prog.ETA = strings.TrimSpace(et[1])
				}
				onProgress(prog)
			}
			continue
		}
		if strings.HasPrefix(line, "ERROR:") {
			lastErrLine = line
			continue
		}
		if !strings.HasPrefix(line, "[") && filepath.IsAbs(line) {
			finalPath = line
		}
	}
	if err := cmd.Wait(); err != nil {
		if lastErrLine != "" {
			return "", errors.New(lastErrLine)
		}
		return "", fmt.Errorf("yt-dlp failed: %w", err)
	}
	return finalPath, nil
}
