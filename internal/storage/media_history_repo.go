package storage

import (
	"database/sql"

	"flashget-go/internal/types"
)

func (s *Store) InsertMediaHistory(item types.MediaHistoryItem) error {
	_, err := s.db.Exec(`
		INSERT INTO media_history (
			id, title, url, thumbnail, format_label, file_path, file_size_bytes, duration_text, completed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			url = excluded.url,
			thumbnail = excluded.thumbnail,
			format_label = excluded.format_label,
			file_path = excluded.file_path,
			file_size_bytes = excluded.file_size_bytes,
			duration_text = excluded.duration_text,
			completed_at = excluded.completed_at`,
		item.ID, item.Title, item.URL, item.Thumbnail, item.FormatLabel,
		item.FilePath, item.FileSizeBytes, item.DurationText, item.CompletedAt,
	)
	return err
}

func (s *Store) ListMediaHistory() ([]types.MediaHistoryItem, error) {
	rows, err := s.db.Query(`
		SELECT id, title, url, thumbnail, format_label, file_path, file_size_bytes, duration_text, completed_at
		FROM media_history
		ORDER BY completed_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []types.MediaHistoryItem{}
	for rows.Next() {
		var it types.MediaHistoryItem
		if err := rows.Scan(
			&it.ID, &it.Title, &it.URL, &it.Thumbnail, &it.FormatLabel,
			&it.FilePath, &it.FileSizeBytes, &it.DurationText, &it.CompletedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) GetMediaHistoryItem(id string) (types.MediaHistoryItem, bool, error) {
	var it types.MediaHistoryItem
	err := s.db.QueryRow(`
		SELECT id, title, url, thumbnail, format_label, file_path, file_size_bytes, duration_text, completed_at
		FROM media_history WHERE id = ?`, id,
	).Scan(
		&it.ID, &it.Title, &it.URL, &it.Thumbnail, &it.FormatLabel,
		&it.FilePath, &it.FileSizeBytes, &it.DurationText, &it.CompletedAt,
	)
	if err == sql.ErrNoRows {
		return types.MediaHistoryItem{}, false, nil
	}
	if err != nil {
		return types.MediaHistoryItem{}, false, err
	}
	return it, true, nil
}

func (s *Store) DeleteMediaHistoryItem(id string) error {
	_, err := s.db.Exec(`DELETE FROM media_history WHERE id = ?`, id)
	return err
}

func (s *Store) ClearMediaHistory() error {
	_, err := s.db.Exec(`DELETE FROM media_history`)
	return err
}
