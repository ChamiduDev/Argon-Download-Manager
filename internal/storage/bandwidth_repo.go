package storage

import (
	"time"

	"flashget-go/internal/types"
)

func (s *Store) AddBandwidthSample(date string, downDelta, upDelta, boostDelta int64) error {
	if downDelta <= 0 && upDelta <= 0 && boostDelta <= 0 {
		return nil
	}
	_, err := s.db.Exec(`
		INSERT INTO bandwidth_usage(date, downloaded, uploaded, boost_bytes)
		VALUES(?, ?, ?, ?)
		ON CONFLICT(date) DO UPDATE SET
			downloaded  = downloaded + excluded.downloaded,
			uploaded    = uploaded + excluded.uploaded,
			boost_bytes = boost_bytes + excluded.boost_bytes`,
		date, downDelta, upDelta, boostDelta,
	)
	return err
}

func (s *Store) GetBandwidthStats(rangeStr string, dataCapGB float64) (types.BandwidthStats, error) {
	daysBack := 30
	switch rangeStr {
	case "7d":
		daysBack = 7
	case "90d":
		daysBack = 90
	default:
		rangeStr = "30d"
	}

	now := time.Now()
	since := now.AddDate(0, 0, -(daysBack - 1)).Format("2006-01-02")
	monthPrefix := now.Format("2006-01") + "%"

	var monthDown int64
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(downloaded), 0) FROM bandwidth_usage WHERE date LIKE ?`, monthPrefix).Scan(&monthDown)

	rows, err := s.db.Query(`
		SELECT date, downloaded, uploaded, boost_bytes
		FROM bandwidth_usage
		WHERE date >= ?
		ORDER BY date ASC`, since)
	if err != nil {
		return types.BandwidthStats{}, err
	}
	defer rows.Close()

	byDate := make(map[string]types.BandwidthDay)
	for rows.Next() {
		var d types.BandwidthDay
		if err := rows.Scan(&d.Date, &d.Downloaded, &d.Uploaded, &d.BoostBytes); err != nil {
			return types.BandwidthStats{}, err
		}
		byDate[d.Date] = d
	}
	if err := rows.Err(); err != nil {
		return types.BandwidthStats{}, err
	}

	stats := types.BandwidthStats{
		Range:     rangeStr,
		MonthDown: monthDown,
		DataCapGB: dataCapGB,
		Days:      make([]types.BandwidthDay, 0, daysBack),
	}
	if dataCapGB > 0 {
		capBytes := dataCapGB * 1024 * 1024 * 1024
		stats.CapPct = float64(monthDown) / capBytes * 100
	}

	for i := daysBack - 1; i >= 0; i-- {
		dt := now.AddDate(0, 0, -i).Format("2006-01-02")
		day, ok := byDate[dt]
		if !ok {
			day = types.BandwidthDay{Date: dt}
		}
		stats.TotalDown += day.Downloaded
		stats.TotalUp += day.Uploaded
		stats.TotalBoost += day.BoostBytes
		stats.Days = append(stats.Days, day)
	}
	return stats, nil
}
