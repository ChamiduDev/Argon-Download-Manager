package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at dbPath and runs schema migrations.
func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite handles concurrent readers best with a single writer connection in-process.
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA synchronous=NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %s: %w", p, err)
		}
	}

	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func migrate(db *sql.DB) error {
	const schema = `
CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS downloads (
	id             TEXT PRIMARY KEY,
	priority       INTEGER NOT NULL,
	name           TEXT NOT NULL,
	url            TEXT NOT NULL,
	mirror_urls    TEXT NOT NULL DEFAULT '[]',
	type           TEXT NOT NULL,
	category       TEXT NOT NULL,
	size           INTEGER NOT NULL,
	downloaded     INTEGER NOT NULL DEFAULT 0,
	uploaded       INTEGER NOT NULL DEFAULT 0,
	status         TEXT NOT NULL,
	error          TEXT NOT NULL DEFAULT '',
	save_path      TEXT NOT NULL,
	temp_path      TEXT NOT NULL DEFAULT '',
	info_hash      TEXT NOT NULL DEFAULT '',
	sequential     INTEGER NOT NULL DEFAULT 0,
	headers_raw    TEXT NOT NULL DEFAULT '',
	cookies        TEXT NOT NULL DEFAULT '',
	etag           TEXT NOT NULL DEFAULT '',
	last_modified  TEXT NOT NULL DEFAULT '',
	selected_files TEXT NOT NULL DEFAULT '',
	torrent_name   TEXT NOT NULL DEFAULT '',
	torrent_data   TEXT NOT NULL DEFAULT '',
	segment_count  INTEGER NOT NULL DEFAULT 8,
	added_at       INTEGER NOT NULL,
	schedule_mode  TEXT NOT NULL DEFAULT 'none',
	schedule_at    INTEGER NOT NULL DEFAULT 0,
	schedule_stop  INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_downloads_priority ON downloads(priority ASC, added_at DESC);

CREATE TABLE IF NOT EXISTS segments (
	download_id TEXT NOT NULL REFERENCES downloads(id) ON DELETE CASCADE,
	seg_index   INTEGER NOT NULL,
	offset      INTEGER NOT NULL,
	size        REAL NOT NULL,
	done        REAL NOT NULL DEFAULT 0,
	PRIMARY KEY (download_id, seg_index)
);

CREATE TABLE IF NOT EXISTS packets (
	download_id TEXT NOT NULL REFERENCES downloads(id) ON DELETE CASCADE,
	pkt_index   INTEGER NOT NULL,
	seg_index   INTEGER NOT NULL,
	offset      INTEGER NOT NULL,
	size        INTEGER NOT NULL,
	done        INTEGER NOT NULL DEFAULT 0,
	state       TEXT NOT NULL DEFAULT 'pending',
	PRIMARY KEY (download_id, pkt_index)
);

CREATE TABLE IF NOT EXISTS bandwidth_usage (
	date        TEXT PRIMARY KEY,
	downloaded  INTEGER NOT NULL DEFAULT 0,
	uploaded    INTEGER NOT NULL DEFAULT 0,
	boost_bytes INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS media_history (
	id              TEXT PRIMARY KEY,
	title           TEXT NOT NULL,
	url             TEXT NOT NULL,
	thumbnail       TEXT NOT NULL DEFAULT '',
	format_label    TEXT NOT NULL DEFAULT '',
	file_path       TEXT NOT NULL,
	file_size_bytes INTEGER NOT NULL DEFAULT 0,
	duration_text   TEXT NOT NULL DEFAULT '',
	completed_at    INTEGER NOT NULL
);
`
	_, err := db.Exec(schema)
	if err != nil {
		return err
	}
	_, _ = db.Exec(`ALTER TABLE downloads ADD COLUMN segment_count INTEGER NOT NULL DEFAULT 8;`)
	_, _ = db.Exec(`ALTER TABLE downloads ADD COLUMN schedule_mode TEXT NOT NULL DEFAULT 'none';`)
	_, _ = db.Exec(`ALTER TABLE downloads ADD COLUMN mirror_urls TEXT NOT NULL DEFAULT '[]';`)
	_, _ = db.Exec(`ALTER TABLE downloads ADD COLUMN verify_sha256 INTEGER NOT NULL DEFAULT 0;`)
	_, _ = db.Exec(`ALTER TABLE downloads ADD COLUMN expected_sha256 TEXT NOT NULL DEFAULT '';`)
	_, _ = db.Exec(`ALTER TABLE downloads ADD COLUMN auto_extract INTEGER NOT NULL DEFAULT 0;`)
	_, _ = db.Exec(`ALTER TABLE downloads ADD COLUMN post_command TEXT NOT NULL DEFAULT '';`)
	_, _ = db.Exec(`ALTER TABLE downloads ADD COLUMN post_action_status TEXT NOT NULL DEFAULT '';`)
	return nil
}
