package storage

import (
	"testing"
	"time"

	"flashget-go/internal/types"
)

func TestStoreCRUDAndPriority(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg := types.DefaultSettings()
	cfg.MaxActive = 6
	if err := store.SaveSettings(cfg); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	loaded, err := store.LoadSettings()
	if err != nil || loaded.MaxActive != 6 {
		t.Fatalf("load settings mismatch: got %+v, err=%v", loaded, err)
	}

	d1 := &types.Download{
		ID: "d1", Priority: 0, Name: "a.zip", URL: "https://example.com/a.zip",
		Type: types.TypeHTTP, Category: "Archives", Size: 100, Status: types.StatusDownloading,
		SavePath: "C:\\Downloads\\a.zip", AddedAt: time.Now().UnixMilli(),
		Segments: []types.Segment{{Offset: 0, Size: 100, Done: 50}},
		Packets:  []types.Packet{{Index: 0, Segment: 0, Offset: 0, Size: 100, Done: 50, State: types.PacketActive}},
	}
	d2 := &types.Download{
		ID: "d2", Priority: 1, Name: "b.zip", URL: "https://example.com/b.zip",
		Type: types.TypeHTTP, Category: "Archives", Size: 200, Status: types.StatusQueued,
		SavePath: "C:\\Downloads\\b.zip", AddedAt: time.Now().UnixMilli(),
	}
	if err := store.InsertDownload(d1); err != nil {
		t.Fatalf("insert d1: %v", err)
	}
	if err := store.InsertDownload(d2); err != nil {
		t.Fatalf("insert d2: %v", err)
	}

	if err := store.UpdatePriorities([]string{"d2", "d1"}); err != nil {
		t.Fatalf("update priorities: %v", err)
	}
	if err := store.RecoverInterrupted(); err != nil {
		t.Fatalf("recover interrupted: %v", err)
	}

	list, err := store.ListDownloads()
	if err != nil {
		t.Fatalf("list downloads: %v", err)
	}
	if len(list) != 2 || list[0].ID != "d2" || list[1].ID != "d1" {
		t.Fatalf("unexpected order: %+v", list)
	}
	if list[1].Status != types.StatusPaused || list[1].Packets[0].State != types.PacketPending {
		t.Fatalf("expected recovered paused/pending state, got status=%s pkt=%s", list[1].Status, list[1].Packets[0].State)
	}

	today := time.Now().Format("2006-01-02")
	if err := store.AddBandwidthSample(today, 512*1024*1024, 64*1024*1024, 256*1024*1024); err != nil {
		t.Fatalf("add bandwidth sample: %v", err)
	}
	stats, err := store.GetBandwidthStats("7d", 1.0)
	if err != nil {
		t.Fatalf("get bandwidth stats: %v", err)
	}
	if len(stats.Days) != 7 || stats.TotalDown != 512*1024*1024 || stats.TotalBoost != 256*1024*1024 {
		t.Fatalf("unexpected bandwidth stats: %+v", stats)
	}
	if stats.CapPct < 49.0 || stats.CapPct > 51.0 {
		t.Fatalf("expected ~50%% cap usage, got %.2f%%", stats.CapPct)
	}
}
