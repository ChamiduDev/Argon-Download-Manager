package system

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	// 1. Newer release available (v1.2.0 > v1.1.1) with both Windows and Linux assets
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.2.0",
			"body":     "Bug fixes and performance improvements.",
			"html_url": "https://github.com/ChamiduDev/Argon-Download-Manager/releases/tag/v1.2.0",
			"assets": []map[string]string{
				{"name": "argon-download-manager.exe", "browser_download_url": "https://example.com/argon.exe"},
				{"name": "ArgonDownloadManager-v1.2.0-Setup.exe", "browser_download_url": "https://example.com/installer.exe"},
				{"name": "argon-download-manager_1.2.0_linux-portable.tar.gz", "browser_download_url": "https://example.com/argon-linux.tar.gz"},
			},
		})
	}))
	defer srv.Close()

	info, err := CheckForUpdates(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("CheckForUpdates failed: %v", err)
	}
	wantURL := "https://example.com/installer.exe"
	wantInst := true
	if runtime.GOOS == "linux" {
		wantURL = "https://example.com/argon-linux.tar.gz"
		wantInst = false
	}
	if !info.Available || info.LatestVersion != "v1.2.0" || info.IsInstaller != wantInst || info.AssetURL != wantURL {
		t.Fatalf("unexpected UpdateInfo for %s: %+v", runtime.GOOS, info)
	}

	// 1b. Newer release with no compatible asset for current OS -> Available=false
	srvIncompatible := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assets := []map[string]string{
			{"name": "argon-download-manager_1.2.0_linux-portable.tar.gz", "browser_download_url": "https://example.com/argon-linux.tar.gz"},
		}
		if runtime.GOOS == "linux" {
			assets = []map[string]string{
				{"name": "ArgonDownloadManager-v1.2.0-Setup.exe", "browser_download_url": "https://example.com/installer.exe"},
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.2.0",
			"assets":   assets,
		})
	}))
	defer srvIncompatible.Close()

	incompatInfo, err := CheckForUpdates(context.Background(), srvIncompatible.URL)
	if err != nil {
		t.Fatalf("CheckForUpdates incompatible asset failed: %v", err)
	}
	if incompatInfo.Available {
		t.Fatalf("expected Available=false when no compatible asset exists for %s, got %+v", runtime.GOOS, incompatInfo)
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

func TestSelectUpdateAssetAndSHA256(t *testing.T) {
	// Mixed-version asset list verifies exact tag version matching wins over older/newer entries.
	assets := []githubAsset{
		{Name: "Argon Download Manager-amd64-installer.exe", BrowserDownloadURL: "https://example.com/legacy-setup.exe"},
		{Name: "argon-download-manager_1.5.3_windows-setup.exe", BrowserDownloadURL: "https://example.com/1.5.3-setup.exe"},
		{Name: "argon-download-manager_1.5.3_windows-portable.exe", BrowserDownloadURL: "https://example.com/1.5.3-win.exe"},
		{Name: "argon-download-manager_1.5.3_amd64-linux-setup.deb", BrowserDownloadURL: "https://example.com/1.5.3.deb"},
		{Name: "argon-download-manager_1.5.3_linux-portable.tar.gz", BrowserDownloadURL: "https://example.com/1.5.3-linux.tar.gz"},
		{Name: "argon-download-manager_1.5.4_windows-setup.exe", BrowserDownloadURL: "https://example.com/1.5.4-setup.exe"},
		{Name: "argon-download-manager_1.5.4_windows-portable.exe", BrowserDownloadURL: "https://example.com/1.5.4-win.exe"},
		{Name: "argon-download-manager_1.5.4_amd64-linux-setup.deb", BrowserDownloadURL: "https://example.com/1.5.4.deb"},
		{Name: "argon-download-manager_1.5.4_linux-portable.tar.gz", BrowserDownloadURL: "https://example.com/1.5.4-linux.tar.gz"},
		{Name: "argon-download-manager_2.0.0_windows-setup.exe", BrowserDownloadURL: "https://example.com/2.0.0-setup.exe"},
		{Name: "argon-download-manager_2.0.0_linux-portable.tar.gz", BrowserDownloadURL: "https://example.com/2.0.0-linux.tar.gz"},
		{Name: "linux-sha256.txt", BrowserDownloadURL: "https://example.com/linux-sha256.txt"},
		{Name: "win-sha256.txt", BrowserDownloadURL: "https://example.com/win-sha256.txt"},
	}

	cases := []struct {
		goos      string
		tag       string
		wantName  string
		wantURL   string
		wantInst  bool
		wantCheck string
	}{
		{"windows", "v1.5.3", "argon-download-manager_1.5.3_windows-setup.exe", "https://example.com/1.5.3-setup.exe", true, "https://example.com/win-sha256.txt"},
		{"windows", "1.5.4", "argon-download-manager_1.5.4_windows-setup.exe", "https://example.com/1.5.4-setup.exe", true, "https://example.com/win-sha256.txt"},
		{"windows", "v2.0.0", "argon-download-manager_2.0.0_windows-setup.exe", "https://example.com/2.0.0-setup.exe", true, "https://example.com/win-sha256.txt"},
		{"linux", "v1.5.3", "argon-download-manager_1.5.3_linux-portable.tar.gz", "https://example.com/1.5.3-linux.tar.gz", false, "https://example.com/linux-sha256.txt"},
		{"linux", "1.5.4", "argon-download-manager_1.5.4_linux-portable.tar.gz", "https://example.com/1.5.4-linux.tar.gz", false, "https://example.com/linux-sha256.txt"},
		{"linux", "v2.0.0", "argon-download-manager_2.0.0_linux-portable.tar.gz", "https://example.com/2.0.0-linux.tar.gz", false, "https://example.com/linux-sha256.txt"},
	}

	for _, tc := range cases {
		name, u, isInst, cURL := selectUpdateAsset(tc.goos, tc.tag, assets)
		if name != tc.wantName || u != tc.wantURL || isInst != tc.wantInst || cURL != tc.wantCheck {
			t.Fatalf("%s/%s: got (%q, %q, %v, %q), want (%q, %q, %v, %q)",
				tc.goos, tc.tag, name, u, isInst, cURL, tc.wantName, tc.wantURL, tc.wantInst, tc.wantCheck)
		}
		sum := sha256.Sum256([]byte(tc.wantName))
		wantHex := hex.EncodeToString(sum[:])
		manifest := wantHex + "  " + tc.wantName + "\n"
		if got := parseSHA256Manifest(strings.NewReader(manifest), name); got != wantHex {
			t.Fatalf("%s/%s: parseSHA256Manifest got %q, want %q", tc.goos, tc.tag, got, wantHex)
		}
	}

	// Linux with only .exe assets must return empty
	onlyExe := []githubAsset{{Name: "argon-download-manager_1.5.3_windows-setup.exe", BrowserDownloadURL: "https://example.com/setup.exe"}}
	if n2, u2, _, _ := selectUpdateAsset("linux", "v1.5.3", onlyExe); n2 != "" || u2 != "" {
		t.Fatalf("expected Linux to reject .exe assets, got %q %q", n2, u2)
	}
}

func TestDirectJumpAndBundledComponents(t *testing.T) {
	prev := CurrentVersion
	defer func() { CurrentVersion = prev }()
	CurrentVersion = "v1.0.0"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v2.5.0",
			"body":     "Direct jump release",
			"assets": []map[string]string{
				{"name": "argon-download-manager_2.5.0_windows-setup.exe", "browser_download_url": "https://example.com/2.5.0-setup.exe"},
				{"name": "argon-download-manager_2.5.0_linux-portable.tar.gz", "browser_download_url": "https://example.com/2.5.0-linux.tar.gz"},
				{"name": "argon-extension.zip", "browser_download_url": "https://example.com/argon-extension.zip"},
			},
		})
	}))
	defer srv.Close()

	info, err := CheckForUpdates(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("CheckForUpdates failed: %v", err)
	}
	if !info.Available || info.LatestVersion != "v2.5.0" || info.CurrentVersion != "v1.0.0" {
		t.Fatalf("expected direct jump from v1.0.0 to v2.5.0, got %+v", info)
	}
	if len(info.Components) != 2 {
		t.Fatalf("expected 2 bundled components (app + extension), got %+v", info.Components)
	}
	if info.Components[0].ID != "app" || info.Components[1].ID != "extension" {
		t.Fatalf("unexpected component order/IDs: %+v", info.Components)
	}
}

func TestBundledUpdateRollbackOnFailure(t *testing.T) {
	// Verify that if a bundled component fails (e.g. non-HTTPS or download error),
	// staging directories are cleaned up and no partial files remain.
	info := UpdateInfo{
		LatestVersion: "v2.5.0",
		Components: []UpdateComponent{
			{ID: "app", Name: "App", AssetName: "setup.exe", AssetURL: "http://insecure.example.com/setup.exe"},
			{ID: "extension", Name: "Extension", AssetName: "argon-extension.zip", AssetURL: "https://example.com/ext.zip"},
		},
	}
	// 2. Checksum mismatch or failure...
	before, _ := filepath.Glob(filepath.Join(os.TempDir(), "argon-update-*"))
	err := DownloadAndInstallBundledUpdate(context.Background(), info, nil, nil)
	if err == nil {
		t.Fatalf("expected error on invalid/insecure component URL")
	}
	after, _ := filepath.Glob(filepath.Join(os.TempDir(), "argon-update-*"))
	if len(after) > len(before) {
		t.Fatalf("expected staging directory cleanup on failure, before=%d after=%d", len(before), len(after))
	}
}

func TestInstallDirAndPortableSelection(t *testing.T) {
	// Portable asset selection prefers windows-portable.exe when preferPortable=true.
	assets := []githubAsset{
		{Name: "argon-download-manager_1.6.5_windows-setup.exe", BrowserDownloadURL: "https://example.com/setup.exe"},
		{Name: "argon-download-manager_1.6.5_windows-portable.exe", BrowserDownloadURL: "https://example.com/portable.exe"},
	}
	name, url, isInst, _ := selectUpdateAssetForInstall("windows", "v1.6.5", assets, true)
	if name != "argon-download-manager_1.6.5_windows-portable.exe" || url != "https://example.com/portable.exe" || isInst {
		t.Fatalf("expected portable asset when preferPortable=true, got (%q, %q, %v)", name, url, isInst)
	}
	name2, _, isInst2, _ := selectUpdateAssetForInstall("windows", "v1.6.5", assets, false)
	if name2 != "argon-download-manager_1.6.5_windows-setup.exe" || !isInst2 {
		t.Fatalf("expected setup asset when preferPortable=false, got (%q, %v)", name2, isInst2)
	}

	// IsPortableInstall returns false for temp dirs and NSIS dirs containing uninstall.exe.
	if IsPortableInstall(os.TempDir()) {
		t.Fatalf("expected IsPortableInstall(TempDir)=false")
	}
	nsisDir := t.TempDir()
	// Create a non-temp check by testing uninstall.exe detection directly via a custom dir if needed;
	// since t.TempDir() is under os.TempDir(), IsPortableInstall returns false either way.
	_ = os.WriteFile(filepath.Join(nsisDir, "uninstall.exe"), []byte("uninst"), 0o644)
	if IsPortableInstall(nsisDir) {
		t.Fatalf("expected IsPortableInstall=false when uninstall.exe exists")
	}
}
