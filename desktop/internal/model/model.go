package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

var AppVersion = "1.0.0" // The release build sets this from the Git tag.
const CFBaseURL = "https://codeforces.com"
const (
	DefaultCloudPWAURL = "https://saif-sakib.github.io/copperlit/"
	LegacyCloudPWAURL  = "https://saif-sakib.github.io/upsolve_tracker/"
)

// LegacyStudySessionID identifies a session created before client IDs were stored.
func LegacyStudySessionID(s StudySession) string {
	key := fmt.Sprintf("%s|%s|%s|%d|%s", s.Kind, s.RefKey, s.StudyDate, s.Minutes, s.CreatedAt)
	sum := sha256.Sum256([]byte(key))
	return "legacy-" + hex.EncodeToString(sum[:8])
}

const (
	StatusTodo    = "Todo"
	StatusDoing   = "In Progress"
	StatusSolved  = "Solved"
	StatusSkipped = "Skipped"
)

var StatusRank = map[string]int{
	StatusDoing:   0,
	StatusTodo:    1,
	StatusSkipped: 2,
	StatusSolved:  3,
}

const (
	PlanModeNewOnly   = "new_only"
	PlanModeReplanAll = "replan_all"
)

const (
	PlanOrderNewest = "newest"
	PlanOrderHard   = "hard"
	PlanOrderEasy   = "easy"
	PlanOrderRandom = "random"
)

const (
	SortPriority   = "priority"
	SortDeadline   = "deadline"
	SortRatingAsc  = "rating_asc"
	SortRatingDesc = "rating_desc"
	SortNewest     = "newest"
)

const (
	TimerKindProblem = "problem"
	TimerKindTopic   = "topic"
)

const (
	TrayClickToggleWindow = "toggle_window"
	TrayClickToggleTimer  = "toggle_timer"
)

const (
	PillPosTopCenter = "top_center"
	PillPosTopLeft   = "top_left"
	PillPosTopRight  = "top_right"
)

const (
	CloudProviderGist        = "gist"
	CloudProviderGoogleDrive = "gdrive"
)

type RatingBand struct {
	Min          int    `json:"min"`
	MaxExclusive int    `json:"maxExclusive"`
	Color        string `json:"color"`
	Label        string `json:"label"`
}

var RatingBands = []RatingBand{
	{0, 1200, "#808080", "Under 1200"},
	{1200, 1400, "#008000", "1200 – 1399"},
	{1400, 1600, "#03A89E", "1400 – 1599"},
	{1600, 1900, "#0000FF", "1600 – 1899"},
	{1900, 2100, "#AA00AA", "1900 – 2099"},
	{2100, 2400, "#FF8C00", "2100 – 2399"},
	{2400, 3000, "#FF0000", "2400 – 2999"},
	{3000, 99999, "#000000", "3000 and up"},
}

type Problem struct {
	Key         string   `json:"key"`
	ContestID   int      `json:"contestId"`
	Index       string   `json:"index"`
	Name        string   `json:"name"`
	Rating      int      `json:"rating"`
	ContestName string   `json:"contestName"`
	ContestDate string   `json:"contestDate"` // YYYY-MM-DD
	Deadline    string   `json:"deadline"`    // YYYY-MM-DD or ""
	Status      string   `json:"status"`
	SolvedAt    string   `json:"solvedAt"` // RFC3339 or ""
	TimeMinutes int      `json:"timeMinutes"`
	Source      string   `json:"source"`
	Tags        []string `json:"tags"`
	Notes       string   `json:"notes"`
	ProblemURL  string   `json:"problemUrl"`
	ContestURL  string   `json:"contestUrl"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`

	DeadlineAuto bool `json:"-"` // Assigned by this device's planner
}

type Settings struct {
	Handle               string  `json:"handle"`
	TrackFrom            string  `json:"trackFrom"`
	Indices              string  `json:"indices"`
	IncludeContests      string  `json:"includeContests"`
	ExcludeContests      string  `json:"excludeContests"`
	GoalDay              int     `json:"goalDay"`
	GoalWeek             int     `json:"goalWeek"`
	GoalStudyMin         int     `json:"goalStudyMin"`
	PlanMode             string  `json:"planMode"`
	PlanOrder            string  `json:"planOrder"`
	AutoSolve            bool    `json:"autoSolve"`
	ImportTried          bool    `json:"importTried"`
	TriedMinRating       int     `json:"triedMinRating"`
	HideSolved           bool    `json:"hideSolved"`
	Theme                string  `json:"theme"`
	AutoSyncOnLaunch     bool    `json:"autoSyncOnLaunch"`
	AutoSyncMinutes      int     `json:"autoSyncMinutes"`
	NotificationsEnabled bool    `json:"notificationsEnabled"`
	SoundEnabled         bool    `json:"soundEnabled"`
	CelebrationsEnabled  bool    `json:"celebrationsEnabled"`
	MinimizeToTray       bool    `json:"minimizeToTray"`
	TrayClickAction      string  `json:"trayClickAction"`
	GlassPillEnabled     bool    `json:"glassPillEnabled"`
	GlassPillPosition    string  `json:"glassPillPosition"`
	RemoteEnabled        bool    `json:"remoteEnabled"`
	RemotePort           int     `json:"remotePort"`
	CloudSyncEnabled     bool    `json:"cloudSyncEnabled"`
	CloudProvider        string  `json:"cloudProvider"`
	CloudGistID          string  `json:"cloudGistId"`
	CloudDriveFileID     string  `json:"cloudDriveFileId"`
	GoogleClientID       string  `json:"googleClientId"`
	GoogleClientSecret   string  `json:"googleClientSecret"`
	CloudPWAURL          string  `json:"cloudPwaUrl"`
	UIZoom               float64 `json:"uiZoom"`
}

type RemoteStatus struct {
	Running        bool     `json:"running"`
	Port           int      `json:"port"`
	Token          string   `json:"token"`
	URL            string   `json:"url"`
	PairURL        string   `json:"pairUrl"`
	AltURLs        []string `json:"altUrls"`
	QRDataURL      string   `json:"qrDataUrl"`
	LastError      string   `json:"lastError"`
	FirewallActive bool     `json:"firewallActive"`
	FirewallName   string   `json:"firewallName"`
	FirewallHint   string   `json:"firewallHint"`
	FirewallCmd    string   `json:"firewallCmd"`
}

type CloudSyncStatus struct {
	Connected            bool   `json:"connected"`
	Enabled              bool   `json:"enabled"`
	Provider             string `json:"provider"`
	AccountEmail         string `json:"accountEmail,omitempty"`
	GistID               string `json:"gistId"`
	GistURL              string `json:"gistUrl"`
	DriveFileID          string `json:"driveFileId,omitempty"`
	GoogleClientID       string `json:"googleClientId,omitempty"`
	HasBuiltinGoogleAuth bool   `json:"hasBuiltinGoogleAuth"`
	PWAURL               string `json:"pwaUrl"`
	PairURL              string `json:"pairUrl"`
	QRDataURL            string `json:"qrDataUrl"`
	LastSyncAt           string `json:"lastSyncAt"`
	LastSyncSummary      string `json:"lastSyncSummary"`
	LastError            string `json:"lastError"`
}

type CloudSyncResult struct {
	PulledProblems  int    `json:"pulledProblems"`
	PulledTopics    int    `json:"pulledTopics"`
	PulledSessions  int    `json:"pulledSessions"`
	PushedChanges   bool   `json:"pushedChanges"`
	DeletedItems    int    `json:"deletedItems"`
	TimerUpdated    bool   `json:"timerUpdated"`
	SettingsUpdated bool   `json:"settingsUpdated"`
	NotModified     bool   `json:"notModified,omitempty"`
	Summary         string `json:"summary"`
	LastSyncAt      string `json:"lastSyncAt"`
}

type Tombstone struct {
	EntityType string `json:"entityType"` // "problem", "topic", "session"
	EntityKey  string `json:"entityKey"`
	DeletedAt  string `json:"deletedAt"` // RFC3339 UTC
}

type SyncSettings struct {
	Handle          string `json:"handle"`
	TrackFrom       string `json:"trackFrom"`
	Indices         string `json:"indices"`
	IncludeContests string `json:"includeContests"`
	ExcludeContests string `json:"excludeContests"`
	GoalDay         int    `json:"goalDay"`
	GoalWeek        int    `json:"goalWeek"`
	GoalStudyMin    int    `json:"goalStudyMin"`
	PlanMode        string `json:"planMode"`
	PlanOrder       string `json:"planOrder"`
	ShuffleSeed     string `json:"shuffleSeed,omitempty"`
	AutoSolve       bool   `json:"autoSolve"`
	ImportTried     bool   `json:"importTried"`
	TriedMinRating  int    `json:"triedMinRating"`
	UpdatedAt       string `json:"updatedAt"`
}

type SyncSnapshot struct {
	SchemaVersion int            `json:"schemaVersion"`
	UpdatedAt     string         `json:"updatedAt"`
	UpdatedBy     string         `json:"updatedBy"`
	Settings      *SyncSettings  `json:"settings,omitempty"`
	TimerState    *TimerState    `json:"timerState,omitempty"`
	Problems      []Problem      `json:"problems"`
	StudyTopics   []StudyTopic   `json:"studyTopics"`
	StudySessions []StudySession `json:"studySessions"`
	Tombstones    []Tombstone    `json:"tombstones,omitempty"`
}

func DefaultSettings() Settings {
	return Settings{
		Handle:               "",
		TrackFrom:            "2025-01-01",
		Indices:              "C, C1, C2, D, D1, D2",
		IncludeContests:      "Div. 2, Div. 1 + Div. 2, Educational",
		ExcludeContests:      "Div. 3, Div. 4",
		GoalDay:              2,
		GoalWeek:             10,
		GoalStudyMin:         120,
		PlanMode:             PlanModeNewOnly,
		PlanOrder:            PlanOrderNewest,
		AutoSolve:            true,
		ImportTried:          false,
		TriedMinRating:       1400,
		HideSolved:           false,
		Theme:                "dark",
		AutoSyncOnLaunch:     true,
		AutoSyncMinutes:      60,
		NotificationsEnabled: true,
		SoundEnabled:         true,
		CelebrationsEnabled:  true,
		MinimizeToTray:       true,
		TrayClickAction:      TrayClickToggleWindow,
		GlassPillEnabled:     false,
		GlassPillPosition:    PillPosTopCenter,
		RemoteEnabled:        false,
		RemotePort:           18421,
		CloudSyncEnabled:     false,
		CloudGistID:          "",
		CloudPWAURL:          DefaultCloudPWAURL,
		UIZoom:               1.0,
	}
}

type StudyTopic struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Category     string `json:"category"`
	Color        string `json:"color"`
	TotalMinutes int    `json:"totalMinutes"`
	Archived     bool   `json:"archived"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type StudySession struct {
	ID        int64  `json:"id"`
	ClientID  string `json:"clientId,omitempty"`
	Kind      string `json:"kind"` // "problem" or "topic"
	RefKey    string `json:"refKey"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Color     string `json:"color"`
	StudyDate string `json:"studyDate"` // YYYY-MM-DD
	Minutes   int    `json:"minutes"`
	Notes     string `json:"notes"`
	CreatedAt string `json:"createdAt"` // RFC3339
}

type CategoryTimeStat struct {
	Key      string  `json:"key"`
	Label    string  `json:"label"`
	Category string  `json:"category"`
	Kind     string  `json:"kind"`
	Color    string  `json:"color"`
	Minutes  int     `json:"minutes"`
	Percent  float64 `json:"percent"`
}

type TimerSaveResult struct {
	Kind         string        `json:"kind"`
	MinutesSaved int           `json:"minutesSaved"`
	TotalMinutes int           `json:"totalMinutes"`
	Title        string        `json:"title"`
	MarkedSolved bool          `json:"markedSolved"`
	Problem      *Problem      `json:"problem,omitempty"`
	Topic        *StudyTopic   `json:"topic,omitempty"`
	Session      *StudySession `json:"session,omitempty"`
}

type TimerState struct {
	Kind      string `json:"kind"` // "problem" or "topic"
	Key       string `json:"key"`
	ElapsedMs int64  `json:"elapsedMs"`
	StartedAt *int64 `json:"startedAt"` // unix ms when running, nil when paused
	Mode      string `json:"mode"`      // "up" or "down"
	LimitMin  int    `json:"limitMin"`
	Rev       int64  `json:"rev,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	UpdatedBy string `json:"updatedBy,omitempty"`
}

type TimerSnapshot struct {
	Kind          string  `json:"kind"`
	Key           string  `json:"key"`
	ProblemName   string  `json:"problemName"`
	Category      string  `json:"category"`
	Color         string  `json:"color"`
	ProblemRating int     `json:"problemRating"`
	ElapsedMs     int64   `json:"elapsedMs"`
	StartedAt     *int64  `json:"startedAt"`
	Mode          string  `json:"mode"`
	LimitMin      int     `json:"limitMin"`
	Running       bool    `json:"running"`
	TotalMs       int64   `json:"totalMs"`
	DisplayMs     int64   `json:"displayMs"`
	Overtime      bool    `json:"overtime"`
	Progress      float64 `json:"progress"`
	ClockText     string  `json:"clockText"`
}

type SyncProgress struct {
	Stage   string `json:"stage"`
	Message string `json:"message"`
}

type SolvedProblemSummary struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Rating      int    `json:"rating"`
	TimeMinutes int    `json:"timeMinutes"`
	SolvedAt    string `json:"solvedAt,omitempty"`
}

type SolveCelebration struct {
	Problems      []SolvedProblemSummary `json:"problems"`
	MinutesSaved  int                    `json:"minutesSaved,omitempty"`
	SolvedToday   int                    `json:"solvedToday"`
	GoalDay       int                    `json:"goalDay"`
	GoalJustMet   bool                   `json:"goalJustMet"`
	CurrentStreak int                    `json:"currentStreak"`
	SolvedAllTime int                    `json:"solvedAllTime"`
	Source        string                 `json:"source"` // "manual", "timer", "sync"
}

type SyncResult struct {
	Added              int                    `json:"added"`
	Tried              int                    `json:"tried"`
	Refreshed          int                    `json:"refreshed"`
	AutoSolved         int                    `json:"autoSolved"`
	AutoSolvedProblems []SolvedProblemSummary `json:"autoSolvedProblems,omitempty"`
	Reverted           int                    `json:"reverted"`
	Scheduled          int                    `json:"scheduled"`
	Warnings           []string               `json:"warnings"`
	Summary            string                 `json:"summary"`
	LastSyncAt         string                 `json:"lastSyncAt"`
}

type RatingBandStat struct {
	Label   string `json:"label"`
	Color   string `json:"color"`
	Min     int    `json:"min"`
	Max     int    `json:"max"`
	Pending int    `json:"pending"`
	Solved  int    `json:"solved"`
}

type DaySolveStat struct {
	Date          string `json:"date"`  // YYYY-MM-DD
	Label         string `json:"label"` // dd MMM
	Count         int    `json:"count"`
	StudyMinutes  int    `json:"studyMinutes"`
	CFMinutes     int    `json:"cfMinutes"`
	CustomMinutes int    `json:"customMinutes"`
}

type DashboardStats struct {
	Pending            int                `json:"pending"`
	InProgress         int                `json:"inProgress"`
	BehindSchedule     int                `json:"behindSchedule"`
	DueToday           int                `json:"dueToday"`
	DueWithin3Days     int                `json:"dueWithin3Days"`
	SolvedAllTime      int                `json:"solvedAllTime"`
	Skipped            int                `json:"skipped"`
	TotalTracked       int                `json:"totalTracked"`
	SolveRate          float64            `json:"solveRate"`
	CurrentStreak      int                `json:"currentStreak"`
	BestStreak         int                `json:"bestStreak"`
	HoursInvested      float64            `json:"hoursInvested"`
	AvgMinutesPerSolve int                `json:"avgMinutesPerSolve"`
	BacklogClearsOn    string             `json:"backlogClearsOn"`
	SolvedToday        int                `json:"solvedToday"`
	SolvedThisWeek     int                `json:"solvedThisWeek"`
	SolvedLast30d      int                `json:"solvedLast30d"`
	GoalDay            int                `json:"goalDay"`
	GoalWeek           int                `json:"goalWeek"`
	StudiedTodayMin    int                `json:"studiedTodayMin"`
	StudiedWeekMin     int                `json:"studiedWeekMin"`
	StudiedLast30dMin  int                `json:"studiedLast30dMin"`
	AvgDailyStudyMin   int                `json:"avgDailyStudyMin"`
	GoalStudyMin       int                `json:"goalStudyMin"`
	StudyStreak        int                `json:"studyStreak"`
	BestStudyStreak    int                `json:"bestStudyStreak"`
	TodayBreakdown     []CategoryTimeStat `json:"todayBreakdown"`
	WeekBreakdown      []CategoryTimeStat `json:"weekBreakdown"`
	RecentSessions     []StudySession     `json:"recentSessions"`
	SolveNext          []Problem          `json:"solveNext"`
	RatingBands        []RatingBandStat   `json:"ratingBands"`
	Last14Days         []DaySolveStat     `json:"last14Days"`
	Last84Days         []DaySolveStat     `json:"last84Days"`
}

type Workspace struct {
	Problems    []Problem    `json:"problems"`
	StudyTopics []StudyTopic `json:"studyTopics"`
}

type Bootstrap struct {
	Workspace
	AppVersion         string        `json:"appVersion"`
	GlassPillSupported bool          `json:"glassPillSupported"`
	Settings           Settings      `json:"settings"`
	TimerSnapshot      TimerSnapshot `json:"timerSnapshot"`
	LastSyncAt         string        `json:"lastSyncAt"`
	LastSyncSummary    string        `json:"lastSyncSummary"`
}

type ImportResult struct {
	Imported         int      `json:"imported"`
	Skipped          int      `json:"skipped"`
	Warnings         []string `json:"warnings"`
	SettingsRestored bool     `json:"settingsRestored,omitempty"`
}

func CFProblemURL(contestID int, index string) string {
	if contestID <= 0 || index == "" {
		return CFBaseURL
	}
	return fmt.Sprintf("%s/contest/%d/problem/%s", CFBaseURL, contestID, strings.ToUpper(index))
}

func CFContestURL(contestID int) string {
	if contestID <= 0 {
		return CFBaseURL
	}
	return fmt.Sprintf("%s/contest/%d", CFBaseURL, contestID)
}

func SplitList(csv string) []string {
	parts := strings.Split(csv, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func IsValidStatus(status string) bool {
	switch status {
	case StatusTodo, StatusDoing, StatusSolved, StatusSkipped:
		return true
	default:
		return false
	}
}
