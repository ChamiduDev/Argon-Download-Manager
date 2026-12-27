package storage

import (
	"testing"

	"flashget-go/internal/types"
)

func TestTrayModeLegacyMigrationAndPersistence(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	// Default should be "ask".
	def, err := store.LoadSettings()
	if err != nil {
		t.Fatalf("load default settings: %v", err)
	}
	if def.TrayMode != "ask" {
		t.Fatalf("expected default TrayMode 'ask', got %q", def.TrayMode)
	}

	// Legacy boolean true -> "on"
	if _, err := store.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, settingsKey, `{"tray":true}`); err != nil {
		t.Fatalf("insert legacy true: %v", err)
	}
	sTrue, err := store.LoadSettings()
	if err != nil || sTrue.TrayMode != "on" || !sTrue.Tray {
		t.Fatalf("expected legacy tray=true to migrate to TrayMode='on', got %+v (err=%v)", sTrue, err)
	}

	// Legacy boolean false -> "off"
	if _, err := store.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, settingsKey, `{"tray":false}`); err != nil {
		t.Fatalf("insert legacy false: %v", err)
	}
	sFalse, err := store.LoadSettings()
	if err != nil || sFalse.TrayMode != "off" || sFalse.Tray {
		t.Fatalf("expected legacy tray=false to migrate to TrayMode='off', got %+v (err=%v)", sFalse, err)
	}

	// Persist all 3 explicit modes cleanly.
	for _, mode := range []string{"on", "off", "ask"} {
		cfg := types.DefaultSettings()
		cfg.TrayMode = mode
		if err := store.SaveSettings(cfg); err != nil {
			t.Fatalf("save TrayMode %s: %v", mode, err)
		}
		got, err := store.LoadSettings()
		if err != nil || got.TrayMode != mode || got.Tray != (mode == "on") {
			t.Fatalf("round-trip TrayMode %s failed: got %+v (err=%v)", mode, got, err)
		}
	}
}

func TestNotificationSettingsDefaultsAndPersistence(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	// Legacy JSON missing notification fields must populate safe true defaults.
	if _, err := store.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, settingsKey, `{"maxActive":3}`); err != nil {
		t.Fatalf("insert legacy json: %v", err)
	}
	loaded, err := store.LoadSettings()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if !loaded.NotificationsEnabled || !loaded.NotifyOnComplete || !loaded.NotifyOnFailed || !loaded.NotifyActionsEnabled {
		t.Fatalf("expected all notification defaults true, got %+v", loaded)
	}

	// Explicit false toggles must persist across SaveSettings -> LoadSettings.
	loaded.NotificationsEnabled = false
	loaded.NotifyOnComplete = false
	loaded.NotifyOnFailed = true
	loaded.NotifyActionsEnabled = false
	if err := store.SaveSettings(loaded); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	reloaded, err := store.LoadSettings()
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if reloaded.NotificationsEnabled || reloaded.NotifyOnComplete || !reloaded.NotifyOnFailed || reloaded.NotifyActionsEnabled {
		t.Fatalf("notification settings did not round-trip: %+v", reloaded)
	}
}
