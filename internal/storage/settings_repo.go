package storage

import (
	"database/sql"
	"encoding/json"

	"flashget-go/internal/types"
)

const settingsKey = "app_settings"

func (s *Store) LoadSettings() (types.Settings, error) {
	def := types.DefaultSettings()
	var raw string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, settingsKey).Scan(&raw)
	if err == sql.ErrNoRows {
		return def, nil
	}
	if err != nil {
		return def, err
	}
	if err := json.Unmarshal([]byte(raw), &def); err != nil {
		return types.DefaultSettings(), err
	}
	var legacy struct {
		Tray     *bool  `json:"tray"`
		TrayMode string `json:"trayMode"`
	}
	_ = json.Unmarshal([]byte(raw), &legacy)
	def.TrayMode = types.NormalizeTrayMode(legacy.TrayMode, legacy.Tray)
	def.Tray = def.TrayMode == "on"
	return def, nil
}

func (s *Store) SaveSettings(cfg types.Settings) error {
	cfg.TrayMode = types.NormalizeTrayMode(cfg.TrayMode, &cfg.Tray)
	cfg.Tray = cfg.TrayMode == "on"
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		settingsKey, string(raw),
	)
	return err
}
