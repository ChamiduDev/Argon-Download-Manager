package types

import (
	"os"
	"path/filepath"
	"strings"
)

// Download status constants matching the frontend contract.
const (
	StatusQueued       = "queued"
	StatusDownloading  = "downloading"
	StatusReconnecting = "reconnecting"
	StatusPaused       = "paused"
	StatusCompleted    = "completed"
	StatusSeeding      = "seeding"
	StatusFailed       = "failed"
	StatusExpired      = "expired"
)

// Download type constants.
const (
	TypeHTTP    = "http"
	TypeTorrent = "torrent"
	TypeMagnet  = "magnet"
)

// Packet state constants for the FDM-style packet/block inspector.
const (
	PacketDone    = "done"
	PacketActive  = "active"
	PacketPending = "pending"
)

type Segment struct {
	Offset int64   `json:"-"`
	Size   float64 `json:"size"`
	Done   float64 `json:"done"`
}

type Packet struct {
	Index   int    `json:"index"`
	Segment int    `json:"segment"`
	Offset  int64  `json:"offset"`
	Size    int64  `json:"size"`
	Done    int64  `json:"done"`
	State   string `json:"state"`
}

type Download struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	URL          string    `json:"url"`
	MirrorURLs   []string  `json:"mirrorUrls,omitempty"`
	ActiveMirror string    `json:"activeMirror,omitempty"`
	Type         string    `json:"type"`
	Category     string    `json:"category"`
	Size         int64     `json:"size"`
	Downloaded   int64     `json:"downloaded"`
	Speed        float64   `json:"speed"`
	UpSpeed      float64   `json:"upSpeed"`
	Uploaded     int64     `json:"uploaded"`
	Status       string    `json:"status"`
	Error        string    `json:"error"`
	SavePath     string    `json:"savePath"`
	InfoHash     string    `json:"infoHash"`
	Seeds        int       `json:"seeds"`
	Peers        int       `json:"peers"`
	Sequential   bool      `json:"sequential"`
	AddedAt      int64     `json:"addedAt"`
	ScheduleMode string    `json:"scheduleMode"`
	ScheduleAt       int64     `json:"scheduleAt"`
	ScheduleStop     int64     `json:"scheduleStop"`
	VerifySHA256     bool      `json:"verifySha256,omitempty"`
	ExpectedSHA256   string    `json:"expectedSha256,omitempty"`
	AutoExtract      bool      `json:"autoExtract,omitempty"`
	PostCommand      string    `json:"postCommand,omitempty"`
	PostActionStatus string    `json:"postActionStatus,omitempty"`
	Segments         []Segment `json:"segments"`
	Packets      []Packet  `json:"packets"`

	// Internal persistence / resume metadata (excluded from JSON sent to UI).
	Priority      int    `json:"-"`
	SegmentCount  int    `json:"-"`
	TempPath      string `json:"-"`
	HeadersRaw    string `json:"-"`
	Cookies       string `json:"-"`
	ETag          string `json:"-"`
	LastModified  string `json:"-"`
	SelectedFiles []int  `json:"-"`
	TorrentData   string `json:"-"`
	TorrentName   string `json:"-"`
}

type Request struct {
	URL           string   `json:"url"`
	MirrorURLs    []string `json:"mirrorUrls,omitempty"`
	Name          string   `json:"name"`
	Dir           string `json:"dir"`
	Segments      int    `json:"segments"`
	Headers       string `json:"headers"`
	Cookies       string `json:"cookies"`
	Sequential    bool   `json:"sequential"`
	SelectedFiles []int  `json:"selectedFiles"`
	Size          int64  `json:"size"`
	TorrentName   string `json:"torrentName"`
	TorrentData   string `json:"torrentData"`
	OnDuplicate   string `json:"onDuplicate"`
	ScheduleMode  string `json:"scheduleMode"`
	ScheduleAt     int64  `json:"scheduleAt"`
	ScheduleStop   int64  `json:"scheduleStop"`
	VerifySHA256   bool   `json:"verifySha256,omitempty"`
	ExpectedSHA256 string `json:"expectedSha256,omitempty"`
	AutoExtract    bool   `json:"autoExtract,omitempty"`
	PostCommand    string `json:"postCommand,omitempty"`
	Force          bool   `json:"force"`
}

type DuplicateConflict struct {
	Request       Request `json:"request"`
	ExistingID    string  `json:"existingId"`
	ExistingName  string  `json:"existingName"`
	ExistingPath  string  `json:"existingPath"`
	SuggestedName string  `json:"suggestedName"`
	Reason        string  `json:"reason"`
}

type AddResult struct {
	Added      int                 `json:"added"`
	Duplicates []Request           `json:"duplicates"`
	Conflicts  []DuplicateConflict `json:"conflicts,omitempty"`
}

type InspectRequest struct {
	URL         string `json:"url"`
	TorrentName string `json:"torrentName"`
	TorrentData string `json:"torrentData"`
}

type InspectFile struct {
	Index int    `json:"index"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
}

type InspectResult struct {
	Name  string        `json:"name"`
	Files []InspectFile `json:"files"`
}

type MediaHistoryItem struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	URL           string `json:"url"`
	Thumbnail     string `json:"thumbnail"`
	FormatLabel   string `json:"formatLabel"`
	FilePath      string `json:"filePath"`
	FileSizeBytes int64  `json:"fileSizeBytes"`
	DurationText  string `json:"durationText"`
	CompletedAt   int64  `json:"completedAt"`
}

type ExtensionStatus struct {
	Connected bool `json:"connected"`
	Port      int  `json:"port"`
}

type ChecksumResult struct {
	Actual string `json:"actual"`
	Match  *bool  `json:"match"`
}

type Settings struct {
	Theme         string  `json:"theme"`
	AccentMode    string  `json:"accentMode"`
	AccentColor   string  `json:"accentColor"`
	Compact       bool    `json:"compact"`
	ShowSegments  bool    `json:"showSegments"`
	ShowSparkline bool    `json:"showSparkline"`
	SaveDir       string  `json:"saveDir"`
	Segments      int     `json:"segments"`
	Duplicate     string  `json:"duplicate"`
	Categorize    bool    `json:"categorize"`
	DownLimit     int     `json:"downLimit"`
	UpLimit       int     `json:"upLimit"`
	MaxActive     int     `json:"maxActive"`
	ScheduleOn    bool    `json:"scheduleOn"`
	ScheduleStart string  `json:"scheduleStart"`
	ScheduleStop  string  `json:"scheduleStop"`
	DayStart      string  `json:"dayStart"`
	DayEnd        string  `json:"dayEnd"`
	NightStart    string  `json:"nightStart"`
	NightEnd      string  `json:"nightEnd"`
	AutoShutdown  bool    `json:"autoShutdown"`
	StopSeeding   bool    `json:"stopSeeding"`
	SeedRatio     float64 `json:"seedRatio"`
	DHT           bool    `json:"dht"`
	PEX           bool    `json:"pex"`
	ExtPort         int     `json:"extPort"`
	Clipboard       bool    `json:"clipboard"`
	Tray            bool    `json:"tray"`
	TrayMode        string  `json:"trayMode"`
	LaunchAtStartup bool    `json:"launchAtStartup"`
	BoostSpeed            bool    `json:"boostSpeed"`
	SyncCookies           bool    `json:"syncCookies"`
	ConfirmBeforeDownload bool    `json:"confirmBeforeDownload"`
	AutoThrottle          bool    `json:"autoThrottle"`
	ThrottleLimitKBps     int     `json:"throttleLimitKBps"`
	DataCapGB             float64 `json:"dataCapGB"`
	CompanionEnabled      bool            `json:"companionEnabled"`
	CompanionPort         int             `json:"companionPort"`
	CompanionPinRequired  bool            `json:"companionPinRequired"`
	BandwidthRules        []BandwidthRule `json:"bandwidthRules,omitempty"`
	DefaultVerifySHA256   bool            `json:"defaultVerifySha256"`
	DefaultAutoExtract    bool            `json:"defaultAutoExtract"`
	DefaultPostCommand    string          `json:"defaultPostCommand"`
	NotificationsEnabled  bool            `json:"notificationsEnabled"`
	NotifyOnComplete      bool            `json:"notifyOnComplete"`
	NotifyOnFailed        bool            `json:"notifyOnFailed"`
	NotifyActionsEnabled  bool            `json:"notifyActionsEnabled"`
}

type BandwidthRule struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	Days      []int  `json:"days,omitempty"` // 0=Sun..6=Sat; empty means every day
	StartTime string `json:"startTime"`      // "HH:MM"
	EndTime   string `json:"endTime"`        // "HH:MM"
	CapBps    int64  `json:"capBps"`         // bytes/sec (0 = unlimited)
	Priority  int    `json:"priority"`       // higher wins on overlap
}

type BandwidthDay struct {
	Date       string `json:"date"`
	Downloaded int64  `json:"downloaded"`
	Uploaded   int64  `json:"uploaded"`
	BoostBytes int64  `json:"boostBytes"`
}

type BandwidthStats struct {
	Range      string         `json:"range"`
	TotalDown  int64          `json:"totalDown"`
	TotalUp    int64          `json:"totalUp"`
	TotalBoost int64          `json:"totalBoost"`
	MonthDown  int64          `json:"monthDown"`
	DataCapGB  float64        `json:"dataCapGB"`
	CapPct     float64        `json:"capPct"`
	Days       []BandwidthDay `json:"days"`
}

type ThrottleState struct {
	Active     bool   `json:"active"`
	Reason     string `json:"reason"`
	Overridden bool   `json:"overridden"`
}

func DefaultSettings() Settings {
	home, _ := os.UserHomeDir()
	saveDir := filepath.Join(home, "Downloads")
	if home == "" {
		saveDir = "."
	}
	return Settings{
		Theme:         "dark",
		AccentMode:    "system",
		AccentColor:   "#3b6cf6",
		Compact:       false,
		ShowSegments:  true,
		ShowSparkline: true,
		SaveDir:       saveDir,
		Segments:      8,
		Duplicate:     "rename",
		Categorize:    false,
		DownLimit:     0,
		UpLimit:       0,
		MaxActive:     4,
		ScheduleOn:    false,
		ScheduleStart: "01:00",
		ScheduleStop:  "07:00",
		DayStart:      "07:00",
		DayEnd:        "22:00",
		NightStart:    "22:00",
		NightEnd:      "07:00",
		AutoShutdown:  false,
		StopSeeding:   true,
		SeedRatio:     1.5,
		DHT:           true,
		PEX:           true,
		ExtPort:               6800,
		Clipboard:             true,
		Tray:                  false,
		TrayMode:              "ask",
		BoostSpeed:            false,
		SyncCookies:           false,
		ConfirmBeforeDownload: false,
		AutoThrottle:          false,
		ThrottleLimitKBps:     512,
		DataCapGB:             0,
		CompanionEnabled:      false,
		CompanionPort:         6890,
		CompanionPinRequired:  false,
		NotificationsEnabled:  true,
		NotifyOnComplete:      true,
		NotifyOnFailed:        true,
		NotifyActionsEnabled:  true,
	}
}

// NormalizeTrayMode resolves the 3-way tray close mode ("on", "off", "ask"),
// migrating legacy boolean tray values when trayMode is unset.
func NormalizeTrayMode(mode string, legacyTray *bool) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "on", "off", "ask":
		return strings.ToLower(strings.TrimSpace(mode))
	}
	if legacyTray != nil {
		if *legacyTray {
			return "on"
		}
		return "off"
	}
	return "ask"
}
