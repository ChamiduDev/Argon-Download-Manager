package storage

import "testing"
import "flashget-go/internal/types"

func TestMediaHistoryCRUD(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	it1 := types.MediaHistoryItem{
		ID:            "mh-1",
		Title:         "Sample Video 1",
		URL:           "https://example.com/v1",
		Thumbnail:     "https://example.com/t1.jpg",
		FormatLabel:   "720p (MP4)",
		FilePath:      "C:\\Downloads\\v1.mp4",
		FileSizeBytes: 1024000,
		DurationText:  "3:20",
		CompletedAt:   1000,
	}
	it2 := types.MediaHistoryItem{
		ID:            "mh-2",
		Title:         "Sample Video 2",
		URL:           "https://example.com/v2",
		FormatLabel:   "Audio (M4A)",
		FilePath:      "C:\\Downloads\\v2.m4a",
		FileSizeBytes: 512000,
		DurationText:  "4:10",
		CompletedAt:   2000,
	}
	if err := store.InsertMediaHistory(it1); err != nil {
		t.Fatalf("insert it1: %v", err)
	}
	if err := store.InsertMediaHistory(it2); err != nil {
		t.Fatalf("insert it2: %v", err)
	}

	list, err := store.ListMediaHistory()
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(list) != 2 || list[0].ID != "mh-2" || list[1].ID != "mh-1" {
		t.Fatalf("unexpected history order: %+v", list)
	}

	got, ok, err := store.GetMediaHistoryItem("mh-1")
	if err != nil || !ok || got.Title != "Sample Video 1" {
		t.Fatalf("get mh-1 failed: ok=%v err=%v got=%+v", ok, err, got)
	}

	if err := store.DeleteMediaHistoryItem("mh-1"); err != nil {
		t.Fatalf("delete mh-1: %v", err)
	}
	list2, _ := store.ListMediaHistory()
	if len(list2) != 1 || list2[0].ID != "mh-2" {
		t.Fatalf("expected only mh-2 after delete, got %+v", list2)
	}

	if err := store.ClearMediaHistory(); err != nil {
		t.Fatalf("clear history: %v", err)
	}
	list3, _ := store.ListMediaHistory()
	if len(list3) != 0 {
		t.Fatalf("expected empty history after clear, got %+v", list3)
	}
}
