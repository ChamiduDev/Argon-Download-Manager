package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"flashget-go/internal/system"
	"flashget-go/internal/types"
)

type LinkExpiredError struct {
	Code int
}

func (e *LinkExpiredError) Error() string {
	return fmt.Sprintf("HTTP %d: link expired", e.Code)
}

type HTTPProbe struct {
	Size            int64
	AcceptRanges    bool
	ETag            string
	LastModified    string
	ContentType     string
	DispositionName string
}

type HTTPHooks struct {
	OnMeta     func(size int64, etag, lastMod, resolvedName string, segs []types.Segment, pkts []types.Packet)
	OnProgress func(segIdx int, delta int64)
}

var httpClient = &http.Client{
	Timeout: 0, // Per-request cancellation via context
	Transport: &http.Transport{
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
	},
}

func applyHeaders(req *http.Request, rawHeaders, cookies string) {
	req.Header.Set("User-Agent", "Argon-Download-Manager/1.0")
	if hMap, err := system.ParseHeaders(rawHeaders); err == nil {
		for k, v := range hMap {
			if strings.EqualFold(k, "Cookie") && cookies == "" {
				cookies = v
				continue
			}
			req.Header.Set(k, v)
		}
	}
	if cookies != "" {
		req.Header.Set("Cookie", cookies)
	}
}

func parseDispositionFilename(h string) string {
	if h == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(h)
	if err != nil {
		return ""
	}
	if fn := params["filename"]; fn != "" {
		return system.SanitizeFilename(fn)
	}
	return ""
}

var commonMimeExts = map[string]string{
	"image/jpeg":               ".jpg",
	"image/jpg":                ".jpg",
	"image/png":                ".png",
	"image/webp":               ".webp",
	"image/gif":                ".gif",
	"image/svg+xml":            ".svg",
	"image/bmp":                ".bmp",
	"image/avif":               ".avif",
	"image/x-icon":             ".ico",
	"image/vnd.microsoft.icon": ".ico",
	"video/mp4":                ".mp4",
	"video/webm":               ".webm",
	"audio/mpeg":               ".mp3",
	"application/pdf":          ".pdf",
	"application/zip":          ".zip",
}

func extFromContentType(ct string) string {
	if ct == "" {
		return ""
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil {
		mediaType = strings.TrimSpace(strings.Split(ct, ";")[0])
	}
	mediaType = strings.ToLower(mediaType)
	if ext, ok := commonMimeExts[mediaType]; ok {
		return ext
	}
	if exts, err := mime.ExtensionsByType(mediaType); err == nil && len(exts) > 0 {
		return exts[0]
	}
	return ""
}

func resolveNameFromProbe(currentName string, probe HTTPProbe) string {
	if filepath.Ext(currentName) != "" {
		return currentName
	}
	if probe.DispositionName != "" && filepath.Ext(probe.DispositionName) != "" {
		return probe.DispositionName
	}
	if ext := extFromContentType(probe.ContentType); ext != "" {
		if currentName == "" || currentName == "download" || currentName == "index.html" {
			return "download" + ext
		}
		return currentName + ext
	}
	return currentName
}

func probeHTTP(ctx context.Context, rawURL, rawHeaders, cookies string) (HTTPProbe, error) {
	// Presigned S3/R2/GCS URLs are typically signed for GET only and return 403 on HEAD.
	if !strings.Contains(rawURL, "X-Amz-Signature=") && !strings.Contains(rawURL, "X-Goog-Signature=") {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
		if err != nil {
			return HTTPProbe{}, err
		}
		applyHeaders(req, rawHeaders, cookies)

		resp, err := httpClient.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				size := resp.ContentLength
				acceptRanges := strings.EqualFold(resp.Header.Get("Accept-Ranges"), "bytes")
				if size > 0 {
					return HTTPProbe{
						Size:            size,
						AcceptRanges:    acceptRanges,
						ETag:            resp.Header.Get("ETag"),
						LastModified:    resp.Header.Get("Last-Modified"),
						ContentType:     resp.Header.Get("Content-Type"),
						DispositionName: parseDispositionFilename(resp.Header.Get("Content-Disposition")),
					}, nil
				}
			}
		}
	}

	// Fallback (and primary path for presigned URLs): GET with Range: bytes=0-0
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return HTTPProbe{}, err
	}
	applyHeaders(req2, rawHeaders, cookies)
	req2.Header.Set("Range", "bytes=0-0")

	resp2, err := httpClient.Do(req2)
	if err != nil {
		return HTTPProbe{}, err
	}
	defer resp2.Body.Close()

	if resp2.StatusCode == http.StatusUnauthorized || resp2.StatusCode == http.StatusForbidden || resp2.StatusCode == http.StatusGone {
		return HTTPProbe{}, &LinkExpiredError{Code: resp2.StatusCode}
	}
	if resp2.StatusCode >= 400 {
		return HTTPProbe{}, fmt.Errorf("HTTP %d: %s", resp2.StatusCode, resp2.Status)
	}

	var size int64 = resp2.ContentLength
	acceptRanges := resp2.StatusCode == http.StatusPartialContent || strings.EqualFold(resp2.Header.Get("Accept-Ranges"), "bytes")
	if cr := resp2.Header.Get("Content-Range"); cr != "" {
		if idx := strings.LastIndexByte(cr, '/'); idx >= 0 {
			if total, err := strconv.ParseInt(strings.TrimSpace(cr[idx+1:]), 10, 64); err == nil {
				size = total
			}
		}
	}
	if size < 0 {
		size = 0
	}
	return HTTPProbe{
		Size:            size,
		AcceptRanges:    acceptRanges,
		ETag:            resp2.Header.Get("ETag"),
		LastModified:    resp2.Header.Get("Last-Modified"),
		ContentType:     resp2.Header.Get("Content-Type"),
		DispositionName: parseDispositionFilename(resp2.Header.Get("Content-Disposition")),
	}, nil
}

func runHTTPDownload(ctx context.Context, d *types.Download, segCount int, limiter *RateLimiter, hooks HTTPHooks) error {
	probe, err := probeHTTP(ctx, d.URL, d.HeadersRaw, d.Cookies)
	if err != nil {
		return err
	}

	resolvedName := resolveNameFromProbe(d.Name, probe)
	if resolvedName != "" && resolvedName != d.Name {
		dir := filepath.Dir(d.SavePath)
		d.Name = resolvedName
		d.SavePath = filepath.Join(dir, resolvedName)
		d.TempPath = d.SavePath + ".fgpart"
	}

	if err := os.MkdirAll(filepath.Dir(d.SavePath), 0o755); err != nil {
		return fmt.Errorf("create destination folder: %w", err)
	}
	tempPath := d.TempPath
	if tempPath == "" {
		tempPath = d.SavePath + ".fgpart"
	}

	// Determine if existing segments/packets are still valid for resuming.
	segs := d.Segments
	pkts := d.Packets
	canResume := len(segs) > 0 && d.Size == probe.Size && probe.Size > 0 && probe.AcceptRanges &&
		(d.ETag == "" || probe.ETag == "" || d.ETag == probe.ETag)
	if !canResume {
		n := segCount
		if !probe.AcceptRanges || probe.Size <= 0 {
			n = 1
		}
		segs, pkts = BuildSegmentsAndPackets(n, probe.Size)
		if hooks.OnMeta != nil {
			hooks.OnMeta(probe.Size, probe.ETag, probe.LastModified, resolvedName, segs, pkts)
		}
	} else if resolvedName != "" && hooks.OnMeta != nil {
		hooks.OnMeta(d.Size, d.ETag, d.LastModified, resolvedName, segs, pkts)
	}

	f, err := os.OpenFile(tempPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("open part file: %w", err)
	}
	if probe.Size > 0 {
		if err := f.Truncate(probe.Size); err != nil {
			_ = f.Close()
			return fmt.Errorf("allocate file: %w", err)
		}
	}

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	setErr := func(e error) {
		if e == nil || errors.Is(e, context.Canceled) {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = e
		}
		errMu.Unlock()
	}

	segCtx, cancelSegs := context.WithCancel(ctx)
	defer cancelSegs()

	for i := range segs {
		seg := segs[i]
		segSize := int64(seg.Size)
		segDone := int64(seg.Done)
		if probe.Size > 0 && segDone >= segSize {
			continue
		}
		wg.Add(1)
		go func(idx int, offset, size, done int64) {
			defer wg.Done()
			var lastErr error
			backoffs := []time.Duration{0, 1 * time.Second, 3 * time.Second, 9 * time.Second}
			for attempt, wait := range backoffs {
				if wait > 0 {
					select {
					case <-segCtx.Done():
						return
					case <-time.After(wait):
					}
				}
				written, err := downloadSegmentAttempt(segCtx, d, f, idx, offset, size, done, probe.AcceptRanges && probe.Size > 0, limiter, hooks.OnProgress)
				done += written
				if err == nil {
					return
				}
				if errors.Is(err, context.Canceled) {
					return
				}
				var expErr *LinkExpiredError
				if errors.As(err, &expErr) {
					setErr(err)
					cancelSegs()
					return
				}
				lastErr = err
				if attempt == len(backoffs)-1 {
					setErr(lastErr)
					cancelSegs()
					return
				}
			}
		}(i, seg.Offset, segSize, segDone)
	}

	wg.Wait()
	_ = f.Sync()
	_ = f.Close()

	if firstErr != nil {
		return firstErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	_ = os.Remove(d.SavePath)
	if err := os.Rename(tempPath, d.SavePath); err != nil {
		return fmt.Errorf("finalize file: %w", err)
	}
	return nil
}

func downloadSegmentAttempt(
	ctx context.Context,
	d *types.Download,
	f *os.File,
	segIdx int,
	offset, size, done int64,
	useRange bool,
	limiter *RateLimiter,
	onProgress func(segIdx int, delta int64),
) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
	if err != nil {
		return 0, err
	}
	applyHeaders(req, d.HeadersRaw, d.Cookies)

	writePos := offset + done
	if useRange {
		end := offset + size - 1
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", writePos, end))
		if d.ETag != "" {
			req.Header.Set("If-Range", d.ETag)
		}
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusGone {
		return 0, &LinkExpiredError{Code: resp.StatusCode}
	}
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	buf := make([]byte, 32*1024)
	var totalWritten int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if limiter != nil {
				if err := limiter.WaitN(ctx, n); err != nil {
					return totalWritten, err
				}
			}
			if _, err := f.WriteAt(buf[:n], writePos); err != nil {
				return totalWritten, fmt.Errorf("write file: %w", err)
			}
			writePos += int64(n)
			totalWritten += int64(n)
			if onProgress != nil {
				onProgress(segIdx, int64(n))
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return totalWritten, nil
			}
			return totalWritten, readErr
		}
	}
}
