package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"flashget-go/internal/types"
)

const (
	boostWriteBufSize = 512 * 1024  // 512 KB buffered WriteAt
	boostMinSplitSize = 1024 * 1024 // 1 MB minimum remaining bytes to split
)

var errBoostFallback = errors.New("fallback to normal mode")

var boostHTTPClient = &http.Client{
	Timeout: 0,
	Transport: &http.Transport{
		MaxIdleConns:        128,
		MaxIdleConnsPerHost: 64,
		MaxConnsPerHost:     64,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true,
		ForceAttemptHTTP2:   true,
		ReadBufferSize:      256 * 1024,
		WriteBufferSize:     256 * 1024,
	},
}

func adaptiveSegmentCount(size int64) int {
	const MB = 1024 * 1024
	switch {
	case size < 512*1024:
		return 1
	case size < 5*MB:
		return 2
	case size <= 100*MB:
		return 8
	case size <= 500*MB:
		return 16
	default:
		return 24
	}
}

type boostChunk struct {
	start  int64 // inclusive
	end    int64 // inclusive
	cursor int64 // next byte to download
	active bool
	done   bool
}

type boostPool struct {
	mu     sync.Mutex
	chunks []*boostChunk
}

func (p *boostPool) acquire() *boostChunk {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, c := range p.chunks {
		if !c.active && !c.done && c.cursor <= c.end {
			c.active = true
			return c
		}
	}

	// Work-stealing: split the largest remaining active chunk.
	var best *boostChunk
	var bestRem int64
	for _, c := range p.chunks {
		if c.active && !c.done {
			rem := c.end - c.cursor + 1
			if rem >= boostMinSplitSize && rem > bestRem {
				best = c
				bestRem = rem
			}
		}
	}
	if best == nil {
		return nil
	}

	mid := best.cursor + bestRem/2
	stolen := &boostChunk{
		start:  mid,
		end:    best.end,
		cursor: mid,
		active: true,
	}
	best.end = mid - 1
	p.chunks = append(p.chunks, stolen)
	return stolen
}

func (p *boostPool) currentEnd(c *boostChunk) int64 {
	p.mu.Lock()
	end := c.end
	p.mu.Unlock()
	return end
}

func (p *boostPool) advance(c *boostChunk, n int64) {
	p.mu.Lock()
	c.cursor += n
	if c.cursor > c.end {
		c.done = true
		c.active = false
	}
	p.mu.Unlock()
}

func (p *boostPool) release(c *boostChunk) {
	p.mu.Lock()
	c.active = false
	if c.cursor > c.end {
		c.done = true
	}
	p.mu.Unlock()
}

func runBoostHTTPDownload(ctx context.Context, d *types.Download, limiter *RateLimiter, hooks HTTPHooks) error {
	probe, err := probeHTTP(ctx, d.URL, d.HeadersRaw, d.Cookies)
	if err != nil {
		return err
	}
	if !probe.AcceptRanges || probe.Size <= 0 {
		return runHTTPDownload(ctx, d, 1, limiter, hooks)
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

	segs := d.Segments
	pkts := d.Packets
	canResume := len(segs) > 0 && d.Size == probe.Size &&
		(d.ETag == "" || probe.ETag == "" || d.ETag == probe.ETag)
	if !canResume {
		n := adaptiveSegmentCount(probe.Size)
		segs, pkts = BuildSegmentsAndPackets(n, probe.Size)
		if hooks.OnMeta != nil {
			hooks.OnMeta(probe.Size, probe.ETag, probe.LastModified, resolvedName, segs, pkts)
		}
	} else if resolvedName != "" && hooks.OnMeta != nil {
		hooks.OnMeta(d.Size, d.ETag, d.LastModified, resolvedName, segs, pkts)
	}

	pool := &boostPool{}
	for _, seg := range segs {
		segEnd := seg.Offset + int64(seg.Size) - 1
		cursor := seg.Offset + int64(seg.Done)
		if cursor <= segEnd {
			pool.chunks = append(pool.chunks, &boostChunk{
				start:  seg.Offset,
				end:    segEnd,
				cursor: cursor,
			})
		}
	}
	if len(pool.chunks) == 0 {
		_ = os.Remove(d.SavePath)
		return os.Rename(tempPath, d.SavePath)
	}

	f, err := os.OpenFile(tempPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("open part file: %w", err)
	}
	if err := f.Truncate(probe.Size); err != nil {
		_ = f.Close()
		return fmt.Errorf("allocate file: %w", err)
	}

	workerCount := len(pool.chunks)
	if workerCount < adaptiveSegmentCount(probe.Size) {
		workerCount = adaptiveSegmentCount(probe.Size)
	}

	boostCtx, cancelBoost := context.WithCancel(ctx)
	defer cancelBoost()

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

	logicalSegs := len(segs)
	for w := 0; w < workerCount; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			writeBuf := make([]byte, 0, boostWriteBufSize)
			readBuf := make([]byte, 64*1024)

			for {
				chunk := pool.acquire()
				if chunk == nil {
					return
				}

				err := downloadBoostChunk(boostCtx, d, f, pool, chunk, probe.Size, logicalSegs, limiter, hooks.OnProgress, &writeBuf, readBuf)
				if err != nil {
					pool.release(chunk)
					if errors.Is(err, context.Canceled) {
						return
					}
					setErr(err)
					cancelBoost()
					return
				}
			}
		}()
	}

	wg.Wait()
	_ = f.Sync()
	_ = f.Close()

	if errors.Is(firstErr, errBoostFallback) && ctx.Err() == nil {
		return runHTTPDownload(ctx, d, 2, limiter, hooks)
	}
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

func downloadBoostChunk(
	ctx context.Context,
	d *types.Download,
	f *os.File,
	pool *boostPool,
	chunk *boostChunk,
	totalSize int64,
	logicalSegs int,
	limiter *RateLimiter,
	onProgress func(segIdx int, delta int64),
	writeBuf *[]byte,
	readBuf []byte,
) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
	if err != nil {
		return err
	}
	applyHeaders(req, d.HeadersRaw, d.Cookies)

	pool.mu.Lock()
	startPos := chunk.cursor
	endPos := chunk.end
	pool.mu.Unlock()
	if startPos > endPos {
		pool.release(chunk)
		return nil
	}

	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", startPos, endPos))
	if d.ETag != "" {
		req.Header.Set("If-Range", d.ETag)
	}

	resp, err := boostHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusGone {
		return &LinkExpiredError{Code: resp.StatusCode}
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return errBoostFallback
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	*writeBuf = (*writeBuf)[:0]
	bufOffset := startPos

	flush := func() error {
		if len(*writeBuf) == 0 {
			return nil
		}
		if _, wErr := f.WriteAt(*writeBuf, bufOffset); wErr != nil {
			return fmt.Errorf("write file: %w", wErr)
		}
		nBytes := int64(len(*writeBuf))
		if onProgress != nil && totalSize > 0 && logicalSegs > 0 {
			segIdx := int(bufOffset * int64(logicalSegs) / totalSize)
			if segIdx >= logicalSegs {
				segIdx = logicalSegs - 1
			}
			onProgress(segIdx, nBytes)
		}
		pool.advance(chunk, nBytes)
		bufOffset += nBytes
		*writeBuf = (*writeBuf)[:0]
		return nil
	}

	for {
		curEnd := pool.currentEnd(chunk)
		pendingPos := bufOffset + int64(len(*writeBuf))
		if pendingPos > curEnd {
			return flush()
		}

		n, readErr := resp.Body.Read(readBuf)
		if n > 0 {
			curEnd = pool.currentEnd(chunk)
			maxAllow := curEnd - pendingPos + 1
			if maxAllow <= 0 {
				return flush()
			}
			if int64(n) > maxAllow {
				n = int(maxAllow)
			}
			if limiter != nil {
				if err := limiter.WaitN(ctx, n); err != nil {
					_ = flush()
					return err
				}
			}
			*writeBuf = append(*writeBuf, readBuf[:n]...)
			if len(*writeBuf) >= boostWriteBufSize || (pendingPos+int64(n) > curEnd) {
				if err := flush(); err != nil {
					return err
				}
			}
		}
		if readErr != nil {
			if fErr := flush(); fErr != nil {
				return fErr
			}
			if readErr == io.EOF {
				return nil
			}
			return readErr
		}
	}
}
