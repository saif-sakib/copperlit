package cloudsync

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/secrets"
	"github.com/skip2/go-qrcode"
)

type Service struct {
	store   *db.Store
	dataDir string
	client  *GistClient

	saveToken   func(dataDir, token string) error
	loadToken   func(dataDir string) (string, error)
	deleteToken func(dataDir string)

	clockOffsetMs atomic.Int64

	syncGate        chan struct{}
	lastETag        string
	lastGistID      string
	lastSyncVersion db.ChangeVersion
	deviceOnce      sync.Once
	deviceID        string

	cacheMu    sync.Mutex
	cachedPair string
	cachedQR   string
	lastError  string
}

func NewService(store *db.Store, dataDir string) *Service {
	s := &Service{
		store:       store,
		dataDir:     dataDir,
		client:      NewGistClient(),
		syncGate:    make(chan struct{}, 1),
		saveToken:   secrets.SaveGitHubToken,
		loadToken:   secrets.LoadGitHubToken,
		deleteToken: secrets.DeleteGitHubToken,
	}
	s.client.OnServerTime = s.observeServerTime
	s.loadClockOffset()
	return s
}

// NewServiceForTest constructs an isolated Service for tests (never touching the OS keyring).
func NewServiceForTest(store *db.Store, dataDir string, client *GistClient, tokenPtr *string) *Service {
	if client == nil {
		client = NewGistClient()
	}
	s := &Service{
		store:    store,
		dataDir:  dataDir,
		client:   client,
		syncGate: make(chan struct{}, 1),
		saveToken: func(_ string, tok string) error {
			*tokenPtr = tok
			return nil
		},
		loadToken: func(_ string) (string, error) {
			if *tokenPtr == "" {
				return "", errors.New("no token")
			}
			return *tokenPtr, nil
		},
		deleteToken: func(_ string) {
			*tokenPtr = ""
		},
	}
	s.client.OnServerTime = s.observeServerTime
	s.loadClockOffset()
	return s
}

type pairPayload struct {
	Token  string `json:"t"`
	GistID string `json:"g"`
}

func normalizePWAURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return model.DefaultCloudPWAURL, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return "", errors.New("enter an HTTPS mobile app URL")
	}
	u.RawQuery, u.ForceQuery = "", false
	u.Fragment, u.RawFragment = "", ""
	if !strings.HasSuffix(u.Path, "/") && !strings.HasSuffix(strings.ToLower(u.Path), ".html") {
		u.Path += "/"
		if u.RawPath != "" {
			u.RawPath += "/"
		}
	}
	if u.String() == model.LegacyCloudPWAURL {
		return model.DefaultCloudPWAURL, nil
	}
	return u.String(), nil
}

func buildPairURL(base, token, gistID string) string {
	tok := strings.TrimSpace(token)
	gid := strings.TrimSpace(gistID)
	if tok == "" || gid == "" {
		return base
	}
	raw, err := json.Marshal(pairPayload{Token: tok, GistID: gid})
	if err != nil {
		return base
	}
	return base + "#cloud=" + base64.RawURLEncoding.EncodeToString(raw)
}

func (s *Service) EnsureDeviceID() string {
	s.deviceOnce.Do(func() {
		if id, _ := s.store.GetMeta("device_id"); strings.TrimSpace(id) != "" {
			s.deviceID = strings.TrimSpace(id)
			return
		}
		var random [4]byte
		if _, err := rand.Read(random[:]); err == nil {
			s.deviceID = "pc-" + hex.EncodeToString(random[:])
		} else {
			s.deviceID = fmt.Sprintf("pc-%x", time.Now().UnixNano())
		}
		_ = s.store.SetMeta("device_id", s.deviceID)
	})
	return s.deviceID
}

func (s *Service) loadClockOffset() {
	if s.store == nil {
		return
	}
	if raw, err := s.store.GetMeta("cloud_clock_offset_ms"); err == nil && strings.TrimSpace(raw) != "" {
		if v, pErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); pErr == nil {
			s.clockOffsetMs.Store(v)
		}
	}
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func (s *Service) observeServerTime(serverTime time.Time, reqStart, reqEnd time.Time) {
	rtt := reqEnd.Sub(reqStart)
	cur := s.clockOffsetMs.Load()
	if rtt < 0 || (rtt > 5*time.Second && cur != 0) {
		return
	}
	mid := reqStart.Add(rtt / 2)
	serverCenter := serverTime.Add(500 * time.Millisecond)
	rawMs := serverCenter.Sub(mid).Milliseconds()
	if abs64(rawMs) < 1500 {
		if cur != 0 {
			s.clockOffsetMs.Store(0)
			if s.store != nil {
				_ = s.store.SetMeta("cloud_clock_offset_ms", "0")
			}
		}
		return
	}
	if cur == 0 || abs64(rawMs-cur) >= 2000 {
		s.clockOffsetMs.Store(rawMs)
		if s.store != nil {
			_ = s.store.SetMeta("cloud_clock_offset_ms", strconv.FormatInt(rawMs, 10))
		}
	}
}

// ServerNow returns local wall time adjusted by the observed GitHub server Date offset.
func (s *Service) ServerNow() time.Time {
	return time.Now().Add(time.Duration(s.clockOffsetMs.Load()) * time.Millisecond)
}

func (s *Service) setLastError(msg string) {
	s.cacheMu.Lock()
	s.lastError = msg
	s.cacheMu.Unlock()
}

func (s *Service) invalidateQR() {
	s.cacheMu.Lock()
	s.cachedPair = ""
	s.cachedQR = ""
	s.cacheMu.Unlock()
}

func (s *Service) renderPairQR(pairURL string) string {
	if pairURL == "" {
		return ""
	}
	s.cacheMu.Lock()
	if s.cachedPair == pairURL && s.cachedQR != "" {
		qr := s.cachedQR
		s.cacheMu.Unlock()
		return qr
	}
	s.cacheMu.Unlock()

	pngBytes, err := qrcode.Encode(pairURL, qrcode.Medium, 260)
	if err != nil {
		return ""
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)

	s.cacheMu.Lock()
	s.cachedPair = pairURL
	s.cachedQR = dataURL
	s.cacheMu.Unlock()
	return dataURL
}

func (s *Service) Status() model.CloudSyncStatus {
	cfg, err := s.store.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	pwaURL, pwaErr := normalizePWAURL(cfg.CloudPWAURL)
	if pwaErr != nil {
		pwaURL = cfg.CloudPWAURL
	}

	var connected bool
	var gistURL, pairURL, qr string
	if cfg.CloudGistID != "" {
		gistURL = "https://gist.github.com/" + cfg.CloudGistID
	}
	if cfg.CloudSyncEnabled && strings.TrimSpace(cfg.CloudGistID) != "" {
		token, err := s.loadToken(s.dataDir)
		connected = err == nil && strings.TrimSpace(token) != ""
		if connected && pwaErr == nil {
			pairURL = buildPairURL(pwaURL, token, cfg.CloudGistID)
			qr = s.renderPairQR(pairURL)
		}
	}

	lastAt, _ := s.store.GetMeta("last_cloud_sync_at")
	lastSum, _ := s.store.GetMeta("last_cloud_sync_summary")
	s.cacheMu.Lock()
	lastErr := s.lastError
	s.cacheMu.Unlock()
	if lastErr == "" && pwaErr != nil {
		lastErr = pwaErr.Error()
	}

	return model.CloudSyncStatus{
		Connected:       connected,
		Enabled:         cfg.CloudSyncEnabled,
		GistID:          cfg.CloudGistID,
		GistURL:         gistURL,
		PWAURL:          pwaURL,
		PairURL:         pairURL,
		QRDataURL:       qr,
		LastSyncAt:      lastAt,
		LastSyncSummary: lastSum,
		LastError:       lastErr,
	}
}

func (s *Service) Connect(ctx context.Context, token, gistID, pwaURL string) (model.CloudSyncStatus, error) {
	token = strings.TrimSpace(token)
	gistID = strings.TrimSpace(gistID)
	pwaURL, err := normalizePWAURL(pwaURL)
	if err != nil {
		return s.Status(), err
	}

	if token == "" {
		return s.Status(), errors.New("GitHub Personal Access Token (with gist scope) is required")
	}
	if err := s.client.ValidateToken(ctx, token); err != nil {
		s.setLastError(err.Error())
		return s.Status(), err
	}

	if gistID != "" {
		if _, err := s.client.FetchGist(ctx, token, gistID); err != nil {
			s.setLastError(err.Error())
			return s.Status(), err
		}
	}

	if gistID == "" {
		found, err := s.client.FindExistingSyncGist(ctx, token)
		if err != nil {
			s.setLastError(err.Error())
			return s.Status(), err
		}
		gistID = found
	}

	if gistID == "" {
		snap, _, err := s.buildLocalSnapshot(s.ServerNow())
		if err != nil {
			s.setLastError(err.Error())
			return s.Status(), err
		}
		raw, err := json.MarshalIndent(snap, "", "  ")
		if err != nil {
			s.setLastError(err.Error())
			return s.Status(), err
		}
		createdID, err := s.client.CreateSyncGist(ctx, token, raw)
		if err != nil {
			s.setLastError(err.Error())
			return s.Status(), err
		}
		gistID = createdID
	}

	if err := s.saveToken(s.dataDir, token); err != nil {
		s.setLastError(err.Error())
		return s.Status(), err
	}

	cfg, err := s.store.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	cfg.CloudSyncEnabled = true
	cfg.CloudGistID = gistID
	cfg.CloudPWAURL = pwaURL
	if _, err := s.store.SaveSettingsPreserveTimestamp(cfg, ""); err != nil {
		s.setLastError(err.Error())
		return s.Status(), err
	}
	s.invalidateQR()
	s.setLastError("")

	if _, err := s.SyncNow(ctx); err != nil {
		return s.Status(), err
	}
	return s.Status(), nil
}

func (s *Service) Disconnect() (model.CloudSyncStatus, error) {
	s.syncGate <- struct{}{}
	defer func() { <-s.syncGate }()
	s.lastETag = ""
	s.lastGistID = ""

	s.deleteToken(s.dataDir)
	cfg, err := s.store.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	cfg.CloudSyncEnabled = false
	if _, err := s.store.SaveSettingsPreserveTimestamp(cfg, ""); err != nil {
		return s.Status(), err
	}
	s.invalidateQR()
	s.setLastError("")
	return s.Status(), nil
}

func (s *Service) UpdatePWAURL(pwaURL string) (model.CloudSyncStatus, error) {
	pwaURL, err := normalizePWAURL(pwaURL)
	if err != nil {
		return s.Status(), err
	}
	cfg, err := s.store.GetSettings()
	if err != nil {
		return s.Status(), err
	}
	cfg.CloudPWAURL = pwaURL
	if _, err := s.store.SaveSettingsPreserveTimestamp(cfg, ""); err != nil {
		return s.Status(), err
	}
	s.invalidateQR()
	return s.Status(), nil
}

func (s *Service) buildLocalSnapshot(now time.Time) (SyncSnapshot, model.Settings, error) {
	cfg, err := s.store.GetSettings()
	if err != nil {
		return SyncSnapshot{}, cfg, err
	}
	problems, err := s.store.ListProblems()
	if err != nil {
		return SyncSnapshot{}, cfg, err
	}
	topics, err := s.store.ListAllStudyTopics()
	if err != nil {
		return SyncSnapshot{}, cfg, err
	}
	sessions, err := s.store.ListStudySessions()
	if err != nil {
		return SyncSnapshot{}, cfg, err
	}
	tombstones, err := s.store.ListTombstones()
	if err != nil {
		return SyncSnapshot{}, cfg, err
	}
	settingsUpdatedAt, _ := s.store.GetMeta("settings_updated_at")
	shuffleSeed, _ := s.store.GetMeta("shuffle_seed")
	timerSt, _ := s.store.GetTimerState()
	snap := SyncSnapshot{
		SchemaVersion: SchemaVersion,
		UpdatedAt:     now.UTC().Format(time.RFC3339),
		UpdatedBy:     s.EnsureDeviceID(),
		Settings:      SettingsToSync(cfg, strings.TrimSpace(settingsUpdatedAt), shuffleSeed),
		TimerState:    timerSt,
		Problems:      problems,
		StudyTopics:   topics,
		StudySessions: sessions,
		Tombstones:    tombstones,
	}
	normalizeSnapshot(&snap)
	return snap, cfg, nil
}

func (s *Service) SyncNow(ctx context.Context) (model.CloudSyncResult, error) {
	return s.syncInternal(ctx, false)
}

// SyncPoll runs a lightweight conditional ETag poll when nothing changed locally.
func (s *Service) SyncPoll(ctx context.Context) (model.CloudSyncResult, error) {
	return s.syncInternal(ctx, true)
}

func (s *Service) syncInternal(ctx context.Context, pollOnly bool) (model.CloudSyncResult, error) {
	select {
	case s.syncGate <- struct{}{}:
	case <-ctx.Done():
		return model.CloudSyncResult{}, ctx.Err()
	}
	defer func() { <-s.syncGate }()

	result, err := s.sync(ctx, pollOnly)
	if err != nil {
		s.setLastError(err.Error())
	} else {
		s.setLastError("")
	}
	return result, err
}

func (s *Service) sync(ctx context.Context, pollOnly bool) (model.CloudSyncResult, error) {
	cfg, err := s.store.GetSettings()
	if err != nil {
		return model.CloudSyncResult{}, err
	}
	if !cfg.CloudSyncEnabled || cfg.CloudGistID == "" {
		return model.CloudSyncResult{}, errors.New("cloud sync is not configured")
	}
	token, err := s.loadToken(s.dataDir)
	if err != nil || strings.TrimSpace(token) == "" {
		return model.CloudSyncResult{}, errors.New("GitHub token missing — please reconnect Cloud Sync")
	}

	etag := ""
	if pollOnly && s.lastETag != "" && cfg.CloudGistID == s.lastGistID {
		if version, err := s.store.ChangeVersion(); err == nil && version == s.lastSyncVersion {
			etag = s.lastETag
		}
	}
	rawRemote, remoteETag, notModified, err := s.client.FetchGistConditional(ctx, token, cfg.CloudGistID, etag)
	if err != nil {
		return model.CloudSyncResult{}, err
	}
	if notModified {
		return model.CloudSyncResult{
			NotModified: true, Summary: "Up to date", LastSyncAt: s.ServerNow().UTC().Format(time.RFC3339),
		}, nil
	}

	var remote SyncSnapshot
	remoteEmpty := len(bytes.TrimSpace(rawRemote)) == 0
	if !remoteEmpty {
		if err := json.Unmarshal(rawRemote, &remote); err != nil {
			return model.CloudSyncResult{}, fmt.Errorf("invalid sync JSON in Gist: %w", err)
		}
		normalizeSnapshot(&remote)
	}

	now := s.ServerNow()
	merged, changes, version, err := s.mergeWithLocal(remote, cfg.CloudGistID, now)
	if err != nil {
		return model.CloudSyncResult{}, err
	}
	result := model.CloudSyncResult{
		PulledProblems: changes.PulledProblems, PulledTopics: changes.PulledTopics,
		PulledSessions: changes.PulledSessions, DeletedItems: changes.DeletedItems,
		TimerUpdated:    changes.AdoptedTimer,
		SettingsUpdated: changes.AdoptedSettings || changes.AdoptedShuffleSeed,
	}
	finalETag := remoteETag
	if remoteEmpty || !SnapshotsEquivalent(remote, merged) {
		payload, err := json.Marshal(merged)
		if err != nil {
			return result, err
		}
		finalETag, err = s.client.UpdateGistWithETag(ctx, token, cfg.CloudGistID, payload)
		if err != nil {
			return result, err
		}
		result.PushedChanges = true
	}

	result.LastSyncAt = now.UTC().Format(time.RFC3339)
	result.Summary = formatSyncSummary(changes, result.PushedChanges)
	current, unchanged, err := s.store.SaveCloudSyncSummary(version, result.LastSyncAt, result.Summary)
	s.lastETag = ""
	if err == nil && unchanged {
		s.lastETag, s.lastGistID, s.lastSyncVersion = finalETag, cfg.CloudGistID, current
	}
	return result, err
}

func (s *Service) mergeWithLocal(remote SyncSnapshot, gistID string, now time.Time) (SyncSnapshot, MergeStats, db.ChangeVersion, error) {
	for range 4 {
		version, err := s.store.ChangeVersion()
		if err != nil {
			return SyncSnapshot{}, MergeStats{}, version, err
		}
		local, cfg, err := s.buildLocalSnapshot(now)
		if err != nil {
			return SyncSnapshot{}, MergeStats{}, version, err
		}
		if !cfg.CloudSyncEnabled || cfg.CloudGistID != gistID {
			return SyncSnapshot{}, MergeStats{}, version, errors.New("cloud sync connection changed")
		}
		merged, changes := MergeSnapshots(local, remote, now)
		update := db.CloudMerge{
			EntitiesChanged: changes.PulledProblems+changes.PulledTopics+changes.PulledSessions+changes.DeletedItems > 0,
			Problems:        merged.Problems, Topics: merged.StudyTopics, Sessions: merged.StudySessions, Tombstones: merged.Tombstones,
			TimerChanged: changes.AdoptedTimer, Timer: merged.TimerState,
		}
		if changes.AdoptedSettings && merged.Settings != nil {
			settings := ApplySyncSettings(cfg, merged.Settings)
			update.Settings, update.SettingsTime = &settings, merged.Settings.UpdatedAt
		}
		if (changes.AdoptedSettings || changes.AdoptedShuffleSeed) && merged.Settings != nil {
			update.ShuffleSeed = &merged.Settings.ShuffleSeed
		}
		next, applied, err := s.store.ApplyCloudMerge(version, update)
		if err != nil || applied {
			return merged, changes, next, err
		}
	}
	return SyncSnapshot{}, MergeStats{}, db.ChangeVersion{}, errors.New("local data changed during cloud sync; the next sync will retry")
}

func formatSyncSummary(st MergeStats, pushed bool) string {
	var parts []string
	if st.PulledSessions > 0 {
		parts = append(parts, fmt.Sprintf("+%d sessions", st.PulledSessions))
	}
	if st.PulledTopics > 0 {
		parts = append(parts, fmt.Sprintf("%d topics", st.PulledTopics))
	}
	if st.PulledProblems > 0 {
		parts = append(parts, fmt.Sprintf("%d problems", st.PulledProblems))
	}
	if st.DeletedItems > 0 {
		parts = append(parts, fmt.Sprintf("-%d deleted", st.DeletedItems))
	}
	if st.AdoptedTimer {
		parts = append(parts, "timer synced")
	}
	if pushed {
		parts = append(parts, "pushed to cloud")
	}
	if len(parts) == 0 {
		return "Up to date"
	}
	return strings.Join(parts, " · ")
}
