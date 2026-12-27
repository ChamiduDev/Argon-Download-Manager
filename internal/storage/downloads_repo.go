package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"flashget-go/internal/types"
)

// RecoverInterrupted resets any tasks left in "downloading" from an unclean exit
// back to "paused" (and resets "active" packets to "pending") so they can resume cleanly.
func (s *Store) RecoverInterrupted() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`UPDATE downloads SET status = ? WHERE status IN (?, ?)`, types.StatusPaused, types.StatusDownloading, types.StatusReconnecting); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE packets SET state = ? WHERE state = ?`, types.PacketPending, types.PacketActive); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListDownloads() ([]types.Download, error) {
	rows, err := s.db.Query(`
		SELECT id, priority, segment_count, name, url, mirror_urls, type, category, size, downloaded, uploaded, status, error,
		       save_path, temp_path, info_hash, sequential, headers_raw, cookies, etag, last_modified,
		       selected_files, torrent_name, torrent_data, added_at, schedule_mode, schedule_at, schedule_stop,
		       verify_sha256, expected_sha256, auto_extract, post_command, post_action_status
		FROM downloads
		ORDER BY priority ASC, added_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []types.Download
	byID := make(map[string]int)
	for rows.Next() {
		var d types.Download
		var seqInt, verifyInt, extractInt int
		var selFilesRaw string
		var mirrorsRaw string
		err := rows.Scan(
			&d.ID, &d.Priority, &d.SegmentCount, &d.Name, &d.URL, &mirrorsRaw, &d.Type, &d.Category, &d.Size, &d.Downloaded, &d.Uploaded,
			&d.Status, &d.Error, &d.SavePath, &d.TempPath, &d.InfoHash, &seqInt, &d.HeadersRaw, &d.Cookies,
			&d.ETag, &d.LastModified, &selFilesRaw, &d.TorrentName, &d.TorrentData,
			&d.AddedAt, &d.ScheduleMode, &d.ScheduleAt, &d.ScheduleStop,
			&verifyInt, &d.ExpectedSHA256, &extractInt, &d.PostCommand, &d.PostActionStatus,
		)
		if err != nil {
			return nil, err
		}
		d.Sequential = seqInt != 0
		d.VerifySHA256 = verifyInt != 0
		d.AutoExtract = extractInt != 0
		if selFilesRaw != "" {
			_ = json.Unmarshal([]byte(selFilesRaw), &d.SelectedFiles)
		}
		if mirrorsRaw != "" {
			_ = json.Unmarshal([]byte(mirrorsRaw), &d.MirrorURLs)
		}
		d.Segments = []types.Segment{}
		d.Packets = []types.Packet{}
		byID[d.ID] = len(list)
		list = append(list, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(list) == 0 {
		return []types.Download{}, nil
	}

	segRows, err := s.db.Query(`SELECT download_id, offset, size, done FROM segments ORDER BY download_id, seg_index ASC`)
	if err != nil {
		return nil, err
	}
	defer segRows.Close()
	for segRows.Next() {
		var dlID string
		var seg types.Segment
		if err := segRows.Scan(&dlID, &seg.Offset, &seg.Size, &seg.Done); err != nil {
			return nil, err
		}
		if idx, ok := byID[dlID]; ok {
			list[idx].Segments = append(list[idx].Segments, seg)
		}
	}
	if err := segRows.Err(); err != nil {
		return nil, err
	}

	pktRows, err := s.db.Query(`SELECT download_id, pkt_index, seg_index, offset, size, done, state FROM packets ORDER BY download_id, pkt_index ASC`)
	if err != nil {
		return nil, err
	}
	defer pktRows.Close()
	for pktRows.Next() {
		var dlID string
		var pkt types.Packet
		if err := pktRows.Scan(&dlID, &pkt.Index, &pkt.Segment, &pkt.Offset, &pkt.Size, &pkt.Done, &pkt.State); err != nil {
			return nil, err
		}
		if idx, ok := byID[dlID]; ok {
			list[idx].Packets = append(list[idx].Packets, pkt)
		}
	}
	return list, pktRows.Err()
}

func (s *Store) InsertDownload(d *types.Download) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	selRaw, _ := json.Marshal(d.SelectedFiles)
	mirrorsRaw, _ := json.Marshal(d.MirrorURLs)
	if len(d.MirrorURLs) == 0 {
		mirrorsRaw = []byte("[]")
	}
	seqInt, verifyInt, extractInt := 0, 0, 0
	if d.Sequential {
		seqInt = 1
	}
	if d.VerifySHA256 {
		verifyInt = 1
	}
	if d.AutoExtract {
		extractInt = 1
	}
	_, err = tx.Exec(`
		INSERT INTO downloads (
			id, priority, segment_count, name, url, mirror_urls, type, category, size, downloaded, uploaded, status, error,
			save_path, temp_path, info_hash, sequential, headers_raw, cookies, etag, last_modified,
			selected_files, torrent_name, torrent_data, added_at, schedule_mode, schedule_at, schedule_stop,
			verify_sha256, expected_sha256, auto_extract, post_command, post_action_status
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		d.ID, d.Priority, d.SegmentCount, d.Name, d.URL, string(mirrorsRaw), d.Type, d.Category, d.Size, d.Downloaded, d.Uploaded, d.Status, d.Error,
		d.SavePath, d.TempPath, d.InfoHash, seqInt, d.HeadersRaw, d.Cookies, d.ETag, d.LastModified,
		string(selRaw), d.TorrentName, d.TorrentData, d.AddedAt, d.ScheduleMode, d.ScheduleAt, d.ScheduleStop,
		verifyInt, d.ExpectedSHA256, extractInt, d.PostCommand, d.PostActionStatus,
	)
	if err != nil {
		return fmt.Errorf("insert download: %w", err)
	}

	if err := insertSegmentsAndPacketsTx(tx, d.ID, d.Segments, d.Packets); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UpdateDownloadMeta(d *types.Download) error {
	mirrorsRaw, _ := json.Marshal(d.MirrorURLs)
	if len(d.MirrorURLs) == 0 {
		mirrorsRaw = []byte("[]")
	}
	verifyInt, extractInt := 0, 0
	if d.VerifySHA256 {
		verifyInt = 1
	}
	if d.AutoExtract {
		extractInt = 1
	}
	_, err := s.db.Exec(`
		UPDATE downloads
		SET url = ?, mirror_urls = ?, name = ?, category = ?, size = ?, downloaded = ?, uploaded = ?, status = ?, error = ?,
		    save_path = ?, temp_path = ?, info_hash = ?, etag = ?, last_modified = ?,
		    schedule_mode = ?, schedule_at = ?, schedule_stop = ?,
		    verify_sha256 = ?, expected_sha256 = ?, auto_extract = ?, post_command = ?, post_action_status = ?
		WHERE id = ?`,
		d.URL, string(mirrorsRaw), d.Name, d.Category, d.Size, d.Downloaded, d.Uploaded, d.Status, d.Error,
		d.SavePath, d.TempPath, d.InfoHash, d.ETag, d.LastModified,
		d.ScheduleMode, d.ScheduleAt, d.ScheduleStop,
		verifyInt, d.ExpectedSHA256, extractInt, d.PostCommand, d.PostActionStatus, d.ID,
	)
	return err
}

func (s *Store) ReplaceSegmentsAndPackets(d *types.Download) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`UPDATE downloads SET size = ?, downloaded = ?, etag = ?, last_modified = ? WHERE id = ?`,
		d.Size, d.Downloaded, d.ETag, d.LastModified, d.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM segments WHERE download_id = ?`, d.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM packets WHERE download_id = ?`, d.ID); err != nil {
		return err
	}
	if err := insertSegmentsAndPacketsTx(tx, d.ID, d.Segments, d.Packets); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveProgress(d *types.Download) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`UPDATE downloads SET downloaded = ?, uploaded = ?, status = ?, error = ?, schedule_mode = ?, schedule_at = ?, schedule_stop = ? WHERE id = ?`,
		d.Downloaded, d.Uploaded, d.Status, d.Error, d.ScheduleMode, d.ScheduleAt, d.ScheduleStop, d.ID); err != nil {
		return err
	}

	segStmt, err := tx.Prepare(`UPDATE segments SET done = ? WHERE download_id = ? AND seg_index = ?`)
	if err != nil {
		return err
	}
	defer segStmt.Close()
	for i, seg := range d.Segments {
		if _, err := segStmt.Exec(seg.Done, d.ID, i); err != nil {
			return err
		}
	}

	pktStmt, err := tx.Prepare(`UPDATE packets SET done = ?, state = ? WHERE download_id = ? AND pkt_index = ?`)
	if err != nil {
		return err
	}
	defer pktStmt.Close()
	for _, p := range d.Packets {
		if _, err := pktStmt.Exec(p.Done, p.State, d.ID, p.Index); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) UpdatePriorities(orderedIDs []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`UPDATE downloads SET priority = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for idx, id := range orderedIDs {
		if _, err := stmt.Exec(idx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteDownload(id string) error {
	_, err := s.db.Exec(`DELETE FROM downloads WHERE id = ?`, id)
	return err
}

func insertSegmentsAndPacketsTx(tx *sql.Tx, dlID string, segs []types.Segment, pkts []types.Packet) error {
	if len(segs) > 0 {
		segStmt, err := tx.Prepare(`INSERT INTO segments(download_id, seg_index, offset, size, done) VALUES(?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer segStmt.Close()
		for i, seg := range segs {
			if _, err := segStmt.Exec(dlID, i, seg.Offset, seg.Size, seg.Done); err != nil {
				return err
			}
		}
	}
	if len(pkts) > 0 {
		pktStmt, err := tx.Prepare(`INSERT INTO packets(download_id, pkt_index, seg_index, offset, size, done, state) VALUES(?,?,?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer pktStmt.Close()
		for _, p := range pkts {
			if _, err := pktStmt.Exec(dlID, p.Index, p.Segment, p.Offset, p.Size, p.Done, p.State); err != nil {
				return err
			}
		}
	}
	return nil
}
