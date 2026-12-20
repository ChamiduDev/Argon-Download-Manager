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
	"sync/atomic"
	"time"

	"flashget-go/internal/types"
)

const (
	boostWriteBufSize = 512 * 1024     // 512 KB buffered WriteAt
	boostMinSplitSize = 4 * 1024 * 1024 // 4 MB minimum remaining bytes to split
)

var boostWritePool = sync.Pool{
	New: func() any {
		b := make([]byte, 0, boostWriteBufSize)
		return &b
	},
}

var errBoostFallback = errors.New("fallback to normal mode")

var boostHTTPClient = &http.Client{
	Timeout: 0,
	Transport: &http.Transport{
		MaxIdleConns:        128,
		MaxIdleConnsPerHost: 32,
		MaxConnsPerHost:     32,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true,
		ForceAttemptHTTP2:   false,
		ReadBufferSize:      256 * 1024,
		WriteBufferSize:     256 * 1024,
	},
}

func adaptiveSegmentCount(size int64) int {
	const MB = 1024 * 1024
	switch {
	case size < 2*MB:
		return 1
	case size <= 20*MB:
		return 4
	case size <= 200*MB:
		return 8
	default:
		return 12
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
	if !probe.AcceptRanges || probe.Size <= 0 {
		d.ActiveMirror = activeURL
		return runHTTPDownload(ctx, d, 1, limiter, hooks)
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
			wPtr := boostWritePool.Get().(*[]byte)
			writeBuf := (*wPtr)[:0]
			defer func() {
				*wPtr = writeBuf[:0]
				boostWritePool.Put(wPtr)
			}()
			rPtr := bufPool64K.Get().(*[]byte)
			readBuf := *rPtr
			defer bufPool64K.Put(rPtr)

			for {
				chunk := pool.acquire()
				if chunk == nil {
					return
				}

				var chunkDone bool
				for attempt := 0; attempt < len(reconnectBackoffs); attempt++ {
					wait := reconnectBackoffs[attempt]
					if wait > 0 {
						select {
						case <-boostCtx.Done():
							pool.release(chunk)
							return
						case <-time.After(wait):
						}
					}

					srcURL, isPrimary := mirrors.current()
					err := downloadBoostChunk(boostCtx, srcURL, isPrimary, mirrors.hasMore(), d, f, pool, chunk, probe.Size, logicalSegs, limiter, hooks.OnProgress, &writeBuf, readBuf)
					if err == nil {
						mirrors.recordSuccess()
						chunkDone = true
						break
					}
					if errors.Is(err, context.Canceled) {
						pool.release(chunk)
						return
					}
					var expErr *LinkExpiredError
					if errors.As(err, &expErr) || errors.Is(err, errBoostFallback) {
						pool.release(chunk)
						setErr(err)
						cancelBoost()
						return
					}
					if !isTransientDisconnect(err) {
						pool.release(chunk)
						setErr(err)
						cancelBoost()
						return
					}
					threshold := 2
					if errors.Is(err, errSegmentStalled) {
						threshold = 1
					}
					if _, switched := mirrors.recordFailureAndMaybeSwitch(boostCtx, true, threshold); switched {
						if hooks.OnReconnect != nil {
							hooks.OnReconnect(attempt+1, "Switched to mirror")
						}
						if attempt > 0 {
							attempt--
						}
						continue
					}
					if attempt == len(reconnectBackoffs)-1 {
						pool.release(chunk)
						setErr(&TransientPauseError{Reason: fmt.Sprintf("Disconnected (%v)", err)})
						cancelBoost()
						return
					}
					if hooks.OnReconnect != nil {
						hooks.OnReconnect(attempt+1, err.Error())
					}
				}
				if !chunkDone {
					return
				}
			}
		}()
	}

	wg.Wait()
	_ = f.Sync()
	_ = f.Close()

	if errors.Is(firstErr, errBoostFallback) && ctx.Err() == nil {
		// Short backoff on 429/503/416 before falling back to conservative 2-segment normal mode.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(750 * time.Millisecond):
		}
		// Sync partial progress into d.Segments via [start, end) range intersection so runHTTPDownload resumes cleanly.
		d.Size = probe.Size
		d.ETag = probe.ETag
		d.LastModified = probe.LastModified
		for i := range segs {
			segStart := segs[i].Offset
			segSize := int64(segs[i].Size)
			segEnd := segStart + segSize
			var doneBytes int64
			for _, c := range pool.chunks {
				cCur := c.cursor
				if cCur > c.end+1 {
					cCur = c.end + 1
				}
				lo := c.start
				if segStart > lo {
					lo = segStart
				}
				hi := cCur
				if segEnd < hi {
					hi = segEnd
				}
				if hi > lo {
					doneBytes += hi - lo
				}
			}
			if doneBytes > segSize {
				doneBytes = segSize
			}
			segs[i].Done = float64(doneBytes)
			SyncSegmentPackets(pkts, i, doneBytes, false)
		}
		d.Segments = segs
		d.Packets = pkts
		curURL, _ := mirrors.current()
		d.ActiveMirror = curURL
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
	srcURL string,
	isPrimary bool,
	hasMirrors bool,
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
	if isPrimary && d.ETag != "" {
		req.Header.Set("If-Range", d.ETag)
	}

	resp, err := boostHTTPClient.Do(req)
	if err != nil {
		if stalled.Load() {
			return errSegmentStalled
		}
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusGone {
		return &LinkExpiredError{Code: resp.StatusCode}
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		if hasMirrors {
			return &httpStatusError{Code: resp.StatusCode, Status: resp.Status}
		}
		return errBoostFallback
	}
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return errBoostFallback
	}
	if resp.StatusCode >= 400 {
		return &httpStatusError{Code: resp.StatusCode, Status: resp.Status}
	}
	if startPos > 0 && resp.StatusCode == http.StatusOK {
		return errBoostFallback
	}

	*writeBuf = (*writeBuf)[:0]
	bufOffset := startPos

	var pendingProg int64
	var pendingSeg int
	lastProg := time.Now()
	flushProgress := func(force bool) {
		if onProgress != nil && pendingProg > 0 && (force || pendingProg >= 256*1024 || time.Since(lastProg) >= 50*time.Millisecond) {
			onProgress(pendingSeg, pendingProg)
			pendingProg = 0
			lastProg = time.Now()
		}
	}
	defer flushProgress(true)

	reportProgress := func(pos, delta int64) {
		if onProgress != nil && totalSize > 0 && logicalSegs > 0 && delta > 0 {
			segIdx := int(pos * int64(logicalSegs) / totalSize)
			if segIdx >= logicalSegs {
				segIdx = logicalSegs - 1
			}
			if pendingProg > 0 && segIdx != pendingSeg {
				onProgress(pendingSeg, pendingProg)
				pendingProg = 0
			}
			pendingSeg = segIdx
			pendingProg += delta
			flushProgress(false)
		}
	}

	flush := func() error {
		if len(*writeBuf) == 0 {
			return nil
		}
		if _, wErr := f.WriteAt(*writeBuf, bufOffset); wErr != nil {
			return fmt.Errorf("write file: %w", wErr)
		}
		nBytes := int64(len(*writeBuf))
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
			watchdog.Reset(segmentStallTimeout)
			curEnd = pool.currentEnd(chunk)
			maxAllow := curEnd - pendingPos + 1
			if maxAllow <= 0 {
				return flush()
			}
			if int64(n) > maxAllow {
				n = int(maxAllow)
			}
			if limiter != nil {
				if err := limiter.WaitN(attemptCtx, n); err != nil {
					_ = flush()
					if stalled.Load() {
						return errSegmentStalled
					}
					return err
				}
			}
			*writeBuf = append(*writeBuf, readBuf[:n]...)
			reportProgress(pendingPos, int64(n))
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
			if stalled.Load() {
				return errSegmentStalled
			}
			if readErr == io.EOF {
				return nil
			}
			return readErr
		}
	}
}
