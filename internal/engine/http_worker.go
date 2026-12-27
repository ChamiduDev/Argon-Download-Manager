package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"flashget-go/internal/system"
	"flashget-go/internal/types"
)

type LinkExpiredError struct {
	Code   int
	Reason string
}

func (e *LinkExpiredError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("HTTP %d: %s", e.Code, e.Reason)
	}
	if e.Code == http.StatusForbidden {
		return "HTTP 403: forbidden / hotlink blocked (try Re-Link with Referer/headers)"
	}
	return fmt.Sprintf("HTTP %d: link expired", e.Code)
}

type TransientPauseError struct {
	Reason string
}

func (e *TransientPauseError) Error() string {
	return e.Reason
}

var (
	segmentStallTimeout = 20 * time.Second
	errSegmentStalled   = errors.New("connection stalled (no data received)")
	reconnectBackoffs   = []time.Duration{
		0,
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		15 * time.Second,
		30 * time.Second,
	}
)

type httpStatusError struct {
	Code   int
	Status string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.Code, e.Status)
}

func isTransientDisconnect(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errSegmentStalled) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var stErr *httpStatusError
	if errors.As(err, &stErr) {
		return stErr.Code == http.StatusTooManyRequests || stErr.Code == http.StatusServiceUnavailable || stErr.Code == http.StatusGatewayTimeout || stErr.Code == http.StatusBadGateway
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "eof")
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
	OnMeta         func(size int64, etag, lastMod, resolvedName string, segs []types.Segment, pkts []types.Packet)
	OnProgress     func(segIdx int, delta int64)
	OnReconnect    func(attempt int, reason string)
	OnMirrorSwitch func(activeURL string)
}

type mirrorSelector struct {
	mu           sync.Mutex
	sources      []string
	idx          int
	failCount    int
	expectedSize int64
	headersRaw   string
	cookies      string
	onSwitch     func(string)
}

func newMirrorSelector(primary string, mirrors []string, expectedSize int64, headersRaw, cookies string, onSwitch func(string)) *mirrorSelector {
	sources := []string{primary}
	seen := map[string]bool{strings.ToLower(strings.TrimSpace(primary)): true}
	for _, m := range mirrors {
		u := strings.TrimSpace(m)
		if u == "" || seen[strings.ToLower(u)] {
			continue
		}
		seen[strings.ToLower(u)] = true
		sources = append(sources, u)
	}
	return &mirrorSelector{
		sources:      sources,
		expectedSize: expectedSize,
		headersRaw:   headersRaw,
		cookies:      cookies,
		onSwitch:     onSwitch,
	}
}

func (ms *mirrorSelector) current() (url string, isPrimary bool) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return ms.sources[ms.idx], ms.idx == 0
}

func (ms *mirrorSelector) hasMore() bool {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return ms.idx+1 < len(ms.sources)
}

func (ms *mirrorSelector) recordSuccess() {
	ms.mu.Lock()
	ms.failCount = 0
	ms.mu.Unlock()
}

func (ms *mirrorSelector) recordFailureAndMaybeSwitch(ctx context.Context, requireRange bool, threshold int) (string, bool) {
	ms.mu.Lock()
	if ms.idx+1 >= len(ms.sources) {
		ms.mu.Unlock()
		return "", false
	}
	ms.failCount++
	if ms.failCount < threshold {
		ms.mu.Unlock()
		return "", false
	}
	startIdx := ms.idx
	candidates := append([]string(nil), ms.sources[startIdx+1:]...)
	expectedSize := ms.expectedSize
	headersRaw := ms.headersRaw
	cookies := ms.cookies
	onSwitch := ms.onSwitch
	ms.mu.Unlock()

	for offset, cand := range candidates {
		probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		probe, err := probeHTTP(probeCtx, cand, headersRaw, cookies)
		cancel()
		if err != nil {
			continue
		}
		if expectedSize > 0 && probe.Size > 0 && probe.Size != expectedSize {
			continue
		}
		if requireRange && !probe.AcceptRanges {
			continue
		}
		newIdx := startIdx + 1 + offset
		ms.mu.Lock()
		if newIdx > ms.idx {
			ms.idx = newIdx
			ms.failCount = 0
		}
		active := ms.sources[ms.idx]
		ms.mu.Unlock()
		if onSwitch != nil {
			onSwitch(active)
		}
		return active, true
	}
	return "", false
}

var bufPool64K = sync.Pool{
	New: func() any {
		b := make([]byte, 64*1024)
		return &b
	},
}

var httpClient = &http.Client{
	Timeout: 0, // Per-request cancellation via context
	Transport: &http.Transport{
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
		DisableCompression:  true,
	},
}

func applyHeaders(req *http.Request, rawHeaders, cookies string) {
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if hMap, err := system.ParseHeaders(rawHeaders); err == nil {
		for k, v := range hMap {
			if strings.EqualFold(k, "Cookie") && cookies == "" {
				cookies = v
				continue
			}
			req.Header.Set(k, v)
		}
	}
	if req.Header.Get("Referer") == "" && req.URL != nil && req.URL.Scheme != "" && req.URL.Host != "" {
		req.Header.Set("Referer", req.URL.Scheme+"://"+req.URL.Host+"/")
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

	if resp2.StatusCode == http.StatusForbidden {
		// Some servers/CDNs block Range requests with 403 while allowing plain GET.
		req3, err3 := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err3 == nil {
			applyHeaders(req3, rawHeaders, cookies)
			if resp3, err3 := httpClient.Do(req3); err3 == nil {
				defer resp3.Body.Close()
				if resp3.StatusCode >= 200 && resp3.StatusCode < 300 {
					sz := resp3.ContentLength
					if sz < 0 {
						sz = 0
					}
					return HTTPProbe{
						Size:            sz,
						AcceptRanges:    false,
						ETag:            resp3.Header.Get("ETag"),
						LastModified:    resp3.Header.Get("Last-Modified"),
						ContentType:     resp3.Header.Get("Content-Type"),
						DispositionName: parseDispositionFilename(resp3.Header.Get("Content-Disposition")),
					}, nil
				}
			}
		}
		return HTTPProbe{}, &LinkExpiredError{Code: resp2.StatusCode}
	}
	if resp2.StatusCode == http.StatusUnauthorized || resp2.StatusCode == http.StatusGone {
		return HTTPProbe{}, &LinkExpiredError{Code: resp2.StatusCode}
	}
	if resp2.StatusCode >= 400 {
		return HTTPProbe{}, &httpStatusError{Code: resp2.StatusCode, Status: resp2.Status}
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
	startURL := d.URL
	if d.ActiveMirror != "" {
		startURL = d.ActiveMirror
	}
	mirrors := newMirrorSelector(startURL, d.MirrorURLs, d.Size, d.HeadersRaw, d.Cookies, hooks.OnMirrorSwitch)
	activeURL, _ := mirrors.current()

	probe, err := probeHTTP(ctx, activeURL, d.HeadersRaw, d.Cookies)
	if err != nil && isTransientDisconnect(err) && mirrors.hasMore() {
		if switchedURL, ok := mirrors.recordFailureAndMaybeSwitch(ctx, false, 1); ok {
			activeURL = switchedURL
			probe, err = probeHTTP(ctx, activeURL, d.HeadersRaw, d.Cookies)
		}
	}
	if err != nil {
		return err
	}
	mirrors.mu.Lock()
	if mirrors.expectedSize <= 0 && probe.Size > 0 {
		mirrors.expectedSize = probe.Size
	}
	mirrors.mu.Unlock()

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
	if canResume {
		// Verify partial file bounds on disk before resuming so we never skip unwritten bytes.
		if info, stErr := os.Stat(tempPath); stErr != nil {
			canResume = false
		} else {
			diskSize := info.Size()
			for i := range segs {
				maxDone := diskSize - segs[i].Offset
				if maxDone < 0 {
					maxDone = 0
				}
				if int64(segs[i].Done) > maxDone {
					segs[i].Done = float64(maxDone)
					SyncSegmentPackets(pkts, i, maxDone, false)
				}
			}
		}
	}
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

	useRange := probe.AcceptRanges && probe.Size > 0
	runSegments := func(segList []types.Segment, allowRange bool) error {
		var (
			wg       sync.WaitGroup
			errMu    sync.Mutex
			segErr   error
		)
		setErr := func(e error) {
			if e == nil || errors.Is(e, context.Canceled) {
				return
			}
			errMu.Lock()
			if segErr == nil {
				segErr = e
			}
			errMu.Unlock()
		}

		segCtx, cancelSegs := context.WithCancel(ctx)
		defer cancelSegs()

		for i := range segList {
			seg := segList[i]
			segSize := int64(seg.Size)
			segDone := int64(seg.Done)
			if probe.Size > 0 && segDone >= segSize {
				continue
			}
			wg.Add(1)
			go func(idx int, offset, size, done int64) {
				defer wg.Done()
				maxAttempts := len(reconnectBackoffs)
				if !allowRange {
					maxAttempts = 3 // initial + up to 2 full-restart retries when Range is unsupported
				}
				for attempt := 0; attempt < maxAttempts; attempt++ {
					wait := reconnectBackoffs[attempt]
					if wait > 0 {
						select {
						case <-segCtx.Done():
							return
						case <-time.After(wait):
						}
					}
					srcURL, isPrimary := mirrors.current()
					written, err := downloadSegmentAttempt(segCtx, srcURL, isPrimary, d, f, idx, offset, size, done, allowRange, limiter, hooks.OnProgress)
					if allowRange {
						done += written
					} else if err != nil {
						// Full restart when server doesn't support Range.
						done = 0
					}
					if err == nil {
						mirrors.recordSuccess()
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
					if !isTransientDisconnect(err) {
						setErr(err)
						cancelSegs()
						return
					}
					threshold := 2
					if errors.Is(err, errSegmentStalled) {
						threshold = 1
					}
					if _, switched := mirrors.recordFailureAndMaybeSwitch(segCtx, allowRange, threshold); switched {
						if hooks.OnReconnect != nil {
							hooks.OnReconnect(attempt+1, "Switched to mirror")
						}
						if attempt > 0 {
							attempt-- // give the new mirror fresh retry budget
						}
						continue
					}
					if attempt == maxAttempts-1 {
						setErr(&TransientPauseError{Reason: fmt.Sprintf("Disconnected (%v)", err)})
						cancelSegs()
						return
					}
					if hooks.OnReconnect != nil {
						hooks.OnReconnect(attempt+1, err.Error())
					}
				}
			}(i, seg.Offset, segSize, segDone)
		}
		wg.Wait()
		return segErr
	}

	firstErr := runSegments(segs, useRange)
	var expErr *LinkExpiredError
	if useRange && errors.As(firstErr, &expErr) && expErr.Code == http.StatusForbidden {
		// Parallel Range requests were blocked with 403; fall back to single-connection GET.
		singleSegs, singlePkts := BuildSegmentsAndPackets(1, probe.Size)
		if hooks.OnMeta != nil {
			hooks.OnMeta(probe.Size, probe.ETag, probe.LastModified, resolvedName, singleSegs, singlePkts)
		}
		firstErr = runSegments(singleSegs, false)
	}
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
	srcURL string,
	isPrimary bool,
	d *types.Download,
	f *os.File,
	segIdx int,
	offset, size, done int64,
	useRange bool,
	limiter *RateLimiter,
	onProgress func(segIdx int, delta int64),
) (int64, error) {
	attemptCtx, cancelAttempt := context.WithCancel(ctx)
	defer cancelAttempt()

	var stalled atomic.Bool
	watchdog := time.AfterFunc(segmentStallTimeout, func() {
		stalled.Store(true)
		cancelAttempt()
	})
	defer watchdog.Stop()

	req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, srcURL, nil)
	if err != nil {
		return 0, err
	}
	applyHeaders(req, d.HeadersRaw, d.Cookies)

	writePos := offset + done
	if useRange {
		end := offset + size - 1
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", writePos, end))
		if isPrimary && d.ETag != "" {
			req.Header.Set("If-Range", d.ETag)
		}
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		if stalled.Load() {
			return 0, errSegmentStalled
		}
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusGone {
		return 0, &LinkExpiredError{Code: resp.StatusCode}
	}
	if resp.StatusCode >= 400 {
		return 0, &httpStatusError{Code: resp.StatusCode, Status: resp.Status}
	}
	if useRange && writePos > 0 && resp.StatusCode == http.StatusOK {
		return 0, fmt.Errorf("server ignored Range header (HTTP 200)")
	}

	bufPtr := bufPool64K.Get().(*[]byte)
	buf := *bufPtr
	defer bufPool64K.Put(bufPtr)

	var totalWritten, pendingProg int64
	lastProg := time.Now()
	flushProgress := func(force bool) {
		if onProgress != nil && pendingProg > 0 && (force || pendingProg >= 256*1024 || time.Since(lastProg) >= 50*time.Millisecond) {
			onProgress(segIdx, pendingProg)
			pendingProg = 0
			lastProg = time.Now()
		}
	}
	defer flushProgress(true)

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			watchdog.Reset(segmentStallTimeout)
			if limiter != nil {
				if err := limiter.WaitN(attemptCtx, n); err != nil {
					if stalled.Load() {
						return totalWritten, errSegmentStalled
					}
					return totalWritten, err
				}
			}
			if _, err := f.WriteAt(buf[:n], writePos); err != nil {
				return totalWritten, fmt.Errorf("write file: %w", err)
			}
			writePos += int64(n)
			totalWritten += int64(n)
			pendingProg += int64(n)
			flushProgress(false)
		}
		if readErr != nil {
			if stalled.Load() {
				return totalWritten, errSegmentStalled
			}
			if readErr == io.EOF {
				return totalWritten, nil
			}
			return totalWritten, readErr
		}
	}
}
