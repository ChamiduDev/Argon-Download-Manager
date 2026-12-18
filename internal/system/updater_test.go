package system

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	if CompareSemver("v1.0.6", "v1.0.5") <= 0 {
		t.Fatalf("expected v1.0.6 > v1.0.5")
	}
	if CompareSemver("v1.1.0", "v1.0.9") <= 0 {
		t.Fatalf("expected v1.1.0 > v1.0.9")
	}
	if CompareSemver("v1.0.5", "v1.0.5") != 0 {
		t.Fatalf("expected v1.0.5 == v1.0.5")
	}
	if CompareSemver("v1.0.5-beta", "v1.0.5") >= 0 {
		t.Fatalf("expected prerelease < release")
	}
}

func TestCheckForUpdates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.2.0",
			"body":     "Bug fixes and performance improvements.",
			"html_url": "https://github.com/ChamiduDev/Argon-Download-Manager/releases/tag/v1.2.0",
			"assets": []map[string]string{
				{"name": "argon-download-manager.exe", "browser_download_url": "https://example.com/argon.exe"},
				{"name": "Argon Download Manager-amd64-installer.exe", "browser_download_url": "https://example.com/installer.exe"},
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
}
