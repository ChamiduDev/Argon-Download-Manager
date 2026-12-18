package system

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	if CompareSemver("v1.1.2", "v1.1.1") <= 0 {
		t.Fatalf("expected v1.1.2 > v1.1.1")
	}
	if CompareSemver("v1.2.0", "v1.1.9") <= 0 {
		t.Fatalf("expected v1.2.0 > v1.1.9")
	}
	if CompareSemver("v1.1.1", "v1.1.1") != 0 {
		t.Fatalf("expected v1.1.1 == v1.1.1")
	}
	if CompareSemver("v1.1.1", "1.1.1") != 0 {
		t.Fatalf("expected v1.1.1 == 1.1.1")
	}
	if CompareSemver("v1.1.1-beta", "v1.1.1") >= 0 {
		t.Fatalf("expected prerelease < release")
	}
}

func TestCheckForUpdates(t *testing.T) {
	// 1. Newer release available (v1.2.0 > v1.1.1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.2.0",
			"body":     "Bug fixes and performance improvements.",
			"html_url": "https://github.com/ChamiduDev/Argon-Download-Manager/releases/tag/v1.2.0",
			"assets": []map[string]string{
				{"name": "argon-download-manager.exe", "browser_download_url": "https://example.com/argon.exe"},
				{"name": "ArgonDownloadManager-v1.2.0-Setup.exe", "browser_download_url": "https://example.com/installer.exe"},
			},
		})
	}))
	defer srv.Close()

	info, err := CheckForUpdates(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("CheckForUpdates failed: %v", err)
	}
	if !info.Available || info.LatestVersion != "v1.2.0" || !info.IsInstaller || info.AssetURL != "https://example.com/installer.exe" {
		t.Fatalf("unexpected UpdateInfo: %+v", info)
	}

	// 2. Same version (v1.1.1 == v1.1.1) -> no update notification
	srvSame := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.1.1",
			"assets": []map[string]string{
				{"name": "ArgonDownloadManager-v1.1.1-Setup.exe", "browser_download_url": "https://example.com/v1.1.1-setup.exe"},
			},
		})
	}))
	defer srvSame.Close()

	sameInfo, err := CheckForUpdates(context.Background(), srvSame.URL)
	if err != nil {
		t.Fatalf("CheckForUpdates same version failed: %v", err)
	}
	if sameInfo.Available {
		t.Fatalf("expected Available=false when installed and latest are both v1.1.1, got %+v", sameInfo)
	}

	// 3. Installed version newer than release (v1.1.1 > v1.0.5) -> no update notification
	srvOlder := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.0.5",
			"assets": []map[string]string{
				{"name": "ArgonDownloadManager-v1.0.5-Setup.exe", "browser_download_url": "https://example.com/v1.0.5-setup.exe"},
			},
		})
	}))
	defer srvOlder.Close()

	olderInfo, err := CheckForUpdates(context.Background(), srvOlder.URL)
	if err != nil {
		t.Fatalf("CheckForUpdates older version failed: %v", err)
	}
	if olderInfo.Available {
		t.Fatalf("expected Available=false when installed is newer than release, got %+v", olderInfo)
	}
}
