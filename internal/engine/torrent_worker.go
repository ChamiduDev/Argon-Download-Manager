package engine

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"

	"flashget-go/internal/types"
)

type TorrentEngine struct {
	mu        sync.Mutex
	client    *torrent.Client
	dataDir   string
	metaCache map[string]types.InspectResult
}

func NewTorrentEngine(dataDir string) *TorrentEngine {
	return &TorrentEngine{
		dataDir:   dataDir,
		metaCache: make(map[string]types.InspectResult),
	}
}

func (te *TorrentEngine) ensureClient(cfg types.Settings) (*torrent.Client, error) {
	te.mu.Lock()
	defer te.mu.Unlock()
	if te.client != nil {
		return te.client, nil
	}
	if err := os.MkdirAll(te.dataDir, 0o755); err != nil {
		return nil, err
	}
	tc := torrent.NewDefaultClientConfig()
	tc.DataDir = te.dataDir
	tc.NoDHT = !cfg.DHT
	tc.DisablePEX = !cfg.PEX
	tc.Seed = true
	cli, err := torrent.NewClient(tc)
	if err != nil {
		return nil, err
	}
	te.client = cli
	return cli, nil
}

func (te *TorrentEngine) Close() {
	te.mu.Lock()
	defer te.mu.Unlock()
	if te.client != nil {
		te.client.Close()
		te.client = nil
	}
}

func (te *TorrentEngine) InspectSource(ctx context.Context, req types.InspectRequest, cfg types.Settings) (types.InspectResult, error) {
	if req.TorrentData != "" {
		raw, err := base64.StdEncoding.DecodeString(req.TorrentData)
		if err != nil {
			return types.InspectResult{}, fmt.Errorf("decode torrent: %w", err)
		}
		mi, err := metainfo.Load(bytes.NewReader(raw))
		if err != nil {
			return types.InspectResult{}, fmt.Errorf("parse torrent: %w", err)
		}
		info, err := mi.UnmarshalInfo()
		if err != nil {
			return types.InspectResult{}, fmt.Errorf("unmarshal torrent info: %w", err)
		}
		files := make([]types.InspectFile, 0, len(info.UpvertedFiles()))
		for idx, f := range info.UpvertedFiles() {
			files = append(files, types.InspectFile{
				Index: idx,
				Path:  filepath.ToSlash(filepath.Join(append([]string{info.BestName()}, f.Path...)...)),
				Size:  f.Length,
			})
		}
		return types.InspectResult{Name: info.BestName(), Files: files}, nil
	}

	if req.URL == "" {
		return types.InspectResult{}, errors.New("missing URL or torrent data")
	}
	if mag, mErr := metainfo.ParseMagnetUri(req.URL); mErr == nil {
		te.mu.Lock()
		cached, ok := te.metaCache[mag.InfoHash.HexString()]
		te.mu.Unlock()
		if ok {
			return cached, nil
		}
	}

	cli, err := te.ensureClient(cfg)
	if err != nil {
		return types.InspectResult{}, err
	}
	t, err := cli.AddMagnet(req.URL)
	if err != nil {
		return types.InspectResult{}, fmt.Errorf("add magnet: %w", err)
	}
	// Only drop if we were the ones who added it without an active download using it.
	if t.Info() == nil {
		defer t.Drop()
	}

	waitCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	select {
	case <-t.GotInfo():
	case <-waitCtx.Done():
		if errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
			return types.InspectResult{}, errors.New("timed out waiting for magnet peers/metadata")
		}
		return types.InspectResult{}, waitCtx.Err()
	}

	info := t.Info()
	files := make([]types.InspectFile, 0, len(t.Files()))
	for idx, f := range t.Files() {
		files = append(files, types.InspectFile{
			Index: idx,
			Path:  filepath.ToSlash(f.DisplayPath()),
			Size:  f.Length(),
		})
	}
	name := info.BestName()
	if name == "" {
		name = t.Name()
	}
	res := types.InspectResult{Name: name, Files: files}
	te.mu.Lock()
	if te.metaCache != nil {
		te.metaCache[t.InfoHash().HexString()] = res
	}
	te.mu.Unlock()
	return res, nil
}

type TorrentHooks struct {
	OnMeta     func(infoHash string, totalSize int64, segs []types.Segment, pkts []types.Packet)
	OnProgress func(downloaded, uploaded int64, seeds, peers int, segDone []int64)
}

func (te *TorrentEngine) RunDownload(ctx context.Context, d *types.Download, cfg types.Settings, hooks TorrentHooks) error {
	cli, err := te.ensureClient(cfg)
	if err != nil {
		return err
	}

	var t *torrent.Torrent
	if d.TorrentData != "" {
		raw, err := base64.StdEncoding.DecodeString(d.TorrentData)
		if err != nil {
			return fmt.Errorf("decode torrent: %w", err)
		}
		mi, err := metainfo.Load(bytes.NewReader(raw))
		if err != nil {
			return fmt.Errorf("parse torrent: %w", err)
		}
		t, err = cli.AddTorrent(mi)
		if err != nil {
			return fmt.Errorf("add torrent: %w", err)
		}
	} else {
		t, err = cli.AddMagnet(d.URL)
		if err != nil {
			return fmt.Errorf("add magnet: %w", err)
		}
	}
	defer t.Drop()

	select {
	case <-t.GotInfo():
	case <-ctx.Done():
		return ctx.Err()
	}

	selectedSet := make(map[int]bool)
	for _, idx := range d.SelectedFiles {
		selectedSet[idx] = true
	}

	var targetSize int64
	for idx, f := range t.Files() {
		if len(selectedSet) == 0 || selectedSet[idx] {
			f.Download()
			targetSize += f.Length()
		}
	}
	if targetSize == 0 {
		targetSize = t.Length()
	}

	const torrentSegs = 8
	segs, pkts := BuildSegmentsAndPackets(torrentSegs, targetSize)
	if hooks.OnMeta != nil {
		hooks.OnMeta(t.InfoHash().HexString(), targetSize, segs, pkts)
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	lastCompleted := int64(-1)
	lastSegDone := make([]int64, torrentSegs)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			completed := t.BytesCompleted()
			if completed > targetSize {
				completed = targetSize
			}
			stats := t.Stats()
			uploaded := stats.BytesWrittenData.Int64()

			if completed != lastCompleted {
				lastCompleted = completed
				numPieces := t.NumPieces()
				if numPieces > 0 {
					for s := 0; s < torrentSegs; s++ {
						startP := s * numPieces / torrentSegs
						endP := (s + 1) * numPieces / torrentSegs
						if endP <= startP {
							endP = startP + 1
						}
						var doneCount int
						for p := startP; p < endP && p < numPieces; p++ {
							if t.PieceState(p).Complete {
								doneCount++
							}
						}
						ratio := float64(doneCount) / float64(endP-startP)
						lastSegDone[s] = int64(float64(segs[s].Size) * ratio)
					}
				}
			}

			if hooks.OnProgress != nil {
				hooks.OnProgress(completed, uploaded, stats.ConnectedSeeders, stats.ActivePeers, lastSegDone)
			}
			if completed >= targetSize && targetSize > 0 {
				return nil
			}
		}
	}
}
