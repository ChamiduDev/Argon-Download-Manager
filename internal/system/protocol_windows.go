//go:build windows

package system

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	magnetProgID  = "ArgonDownloadManager.magnet"
	torrentProgID = "Argon.Torrent"
	magnetCapKey  = `Software\ArgonDownloadManager\Capabilities`
)

// RegisterMagnetHandler registers Argon Download Manager as a magnet: protocol handler
// and Windows "Open with" / Default Apps candidate under HKCU.
func RegisterMagnetHandler() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := fmt.Sprintf(`"%s" "%%1"`, exePath)
	iconVal := fmt.Sprintf(`"%s",0`, exePath)

	// 1. ProgID class for Default Apps / Open with
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\`+magnetProgID, map[string]string{
		"":             "URL:Magnet Protocol",
		"URL Protocol": "",
	}); err != nil {
		return err
	}
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\`+magnetProgID+`\DefaultIcon`, map[string]string{
		"": iconVal,
	}); err != nil {
		return err
	}
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\`+magnetProgID+`\shell\open\command`, map[string]string{
		"": cmd,
	}); err != nil {
		return err
	}

	// 2. Direct HKCU\Software\Classes\magnet fallback
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\magnet`, map[string]string{
		"":             "URL:Magnet Protocol",
		"URL Protocol": "",
	}); err != nil {
		return err
	}
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\magnet\DefaultIcon`, map[string]string{
		"": iconVal,
	}); err != nil {
		return err
	}
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\magnet\shell\open\command`, map[string]string{
		"": cmd,
	}); err != nil {
		return err
	}

	// 3. .torrent ProgID & OpenWithProgids
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\`+torrentProgID, map[string]string{
		"": "Torrent File",
	}); err != nil {
		return err
	}
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\`+torrentProgID+`\DefaultIcon`, map[string]string{
		"": iconVal,
	}); err != nil {
		return err
	}
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\`+torrentProgID+`\shell\open\command`, map[string]string{
		"": cmd,
	}); err != nil {
		return err
	}
	if err := setRegKeyValues(registry.CURRENT_USER, `Software\Classes\.torrent\OpenWithProgids`, map[string]string{
		torrentProgID: "",
	}); err != nil {
		return err
	}

	// 4. Capabilities + RegisteredApplications for Windows Default Apps picker
	if err := setRegKeyValues(registry.CURRENT_USER, magnetCapKey, map[string]string{
		"ApplicationName":        "Argon Download Manager",
		"ApplicationDescription": "Fast multi-segment HTTP and BitTorrent download manager",
	}); err != nil {
		return err
	}
	if err := setRegKeyValues(registry.CURRENT_USER, magnetCapKey+`\URLAssociations`, map[string]string{
		"magnet": magnetProgID,
	}); err != nil {
		return err
	}
	if err := setRegKeyValues(registry.CURRENT_USER, magnetCapKey+`\FileAssociations`, map[string]string{
		".torrent": torrentProgID,
	}); err != nil {
		return err
	}
	return setRegKeyValues(registry.CURRENT_USER, `Software\RegisteredApplications`, map[string]string{
		"ArgonDownloadManager": magnetCapKey,
	})
}

// UnregisterMagnetHandler removes HKCU magnet protocol & .torrent Default Apps registrations.
func UnregisterMagnetHandler() error {
	deleteRegTree(registry.CURRENT_USER, `Software\Classes\`+magnetProgID)
	deleteRegTree(registry.CURRENT_USER, `Software\Classes\magnet`)
	deleteRegTree(registry.CURRENT_USER, `Software\Classes\`+torrentProgID)
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\.torrent\OpenWithProgids`, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue(torrentProgID)
		_ = k.Close()
	}
	deleteRegTree(registry.CURRENT_USER, `Software\ArgonDownloadManager`)
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\RegisteredApplications`, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue("ArgonDownloadManager")
		_ = k.Close()
	}
	return nil
}

// IsMagnetHandlerRegistered reports whether the HKCU magnet protocol command points to an Argon executable.
func IsMagnetHandlerRegistered() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\`+magnetProgID+`\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue("")
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(val), "argon")
}

func setRegKeyValues(root registry.Key, path string, values map[string]string) error {
	k, _, err := registry.CreateKey(root, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, val := range values {
		if err := k.SetStringValue(name, val); err != nil {
			return err
		}
	}
	return nil
}

func deleteRegTree(root registry.Key, path string) {
	k, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return
	}
	subkeys, _ := k.ReadSubKeyNames(-1)
	_ = k.Close()
	for _, sub := range subkeys {
		deleteRegTree(root, path+`\`+sub)
	}
	_ = registry.DeleteKey(root, path)
}
