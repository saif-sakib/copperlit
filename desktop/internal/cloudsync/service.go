package cloudsync

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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

	syncMu             sync.Mutex
	lastETag           string
	lastSyncedLocalSig string

	cacheMu     sync.Mutex
	cachedPair  string
	cachedQR    string
	lastError   string
}

func NewService(store *db.Store, dataDir string) *Service {
	s := &Service{
		store:       store,
		dataDir:     dataDir,
		client:      NewGistClient(),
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
		store:   store,
		dataDir: dataDir,
		client:  client,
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

func NormalizePWAURL(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "#"); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.Index(s, "?"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return model.DefaultCloudPWAURL
	}
	if !strings.HasSuffix(s, "/") && !strings.HasSuffix(strings.ToLower(s), ".html") {
		s += "/"
	}
	return s
}

func BuildPairURL(pwaURL, token, gistID string) string {
	base := NormalizePWAURL(pwaURL)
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
	if id, _ := s.store.GetMeta("device_id"); strings.TrimSpace(id) != "" {
		return strings.TrimSpace(id)
	}
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		id := "pc-" + hex.EncodeToString(b[:])
		_ = s.store.SetMeta("device_id", id)
		return id
	}
	id := fmt.Sprintf("pc-%x", time.Now().UnixNano())
	_ = s.store.SetMeta("device_id", id)
	return id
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
	pwaURL := NormalizePWAURL(cfg.CloudPWAURL)
	tok, tokErr := s.loadToken(s.dataDir)
	hasTok := tokErr == nil && strings.TrimSpace(tok) != ""
	connected := cfg.CloudSyncEnabled && strings.TrimSpace(cfg.CloudGistID) != "" && hasTok

	var gistURL, pairURL, qr string
	if cfg.CloudGistID != "" {
		gistURL = "https://gist.github.com/" + cfg.CloudGistID
	}
	if connected {
		pairURL = BuildPairURL(pwaURL, tok, cfg.CloudGistID)
		qr = s.renderPairQR(pairURL)
	}

	lastAt, _ := s.store.GetMeta("last_cloud_sync_at")
	lastSum, _ := s.store.GetMeta("last_cloud_sync_summary")
	s.cacheMu.Lock()
	lastErr := s.lastError
	s.cacheMu.Unlock()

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
	pwaURL = NormalizePWAURL(pwaURL)

	if token == "" {
		return s.Status(), errors.New("GitHub Personal Access Token (with gist scope) is required")
	}
	if err := s.client.ValidateToken(ctx, token); err != nil {
		s.setLastError(err.Error())
		return s.Status(), err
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
	s.syncMu.Lock()
	s.lastETag = ""
	s.lastSyncedLocalSig = ""
	s.syncMu.Unlock()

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
	cfg, err := s.store.GetSettings()
	if err != nil {
		return s.Status(), err
	}
	cfg.CloudPWAURL = NormalizePWAURL(pwaURL)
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

func snapshotSignature(snap SyncSnapshot) string {
	normalizeSnapshot(&snap)
	snap.UpdatedAt = ""
	snap.UpdatedBy = ""
	b, _ := json.Marshal(snap)
	return string(b)
}

func (s *Service) SyncNow(ctx context.Context) (model.CloudSyncResult, error) {
	return s.syncInternal(ctx, false)
}

// SyncPoll runs a lightweight conditional ETag poll when nothing changed locally.
func (s *Service) SyncPoll(ctx context.Context) (model.CloudSyncResult, error) {
	return s.syncInternal(ctx, true)
}

func (s *Service) syncInternal(ctx context.Context, pollOnly bool) (model.CloudSyncResult, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	preNow := s.ServerNow()
	preSnap, localCfg, err := s.buildLocalSnapshot(preNow)
	if err != nil {
		s.setLastError(err.Error())
		return model.CloudSyncResult{}, err
	}
	if !localCfg.CloudSyncEnabled || strings.TrimSpace(localCfg.CloudGistID) == "" {
		return model.CloudSyncResult{}, errors.New("cloud sync is not configured")
	}
	token, err := s.loadToken(s.dataDir)
	if err != nil || strings.TrimSpace(token) == "" {
		errMsg := "GitHub token missing — please reconnect Cloud Sync"
		s.setLastError(errMsg)
		return model.CloudSyncResult{}, errors.New(errMsg)
	}

	localSig := snapshotSignature(preSnap)
	condETag := ""
	if pollOnly && s.lastETag != "" && localSig == s.lastSyncedLocalSig {
		condETag = s.lastETag
	}

	rawRemote, remoteETag, notModified, err := s.client.FetchGistConditional(ctx, token, localCfg.CloudGistID, condETag)
	if err != nil {
		s.setLastError(err.Error())
		return model.CloudSyncResult{}, err
	}
	if notModified {
		s.setLastError("")
		return model.CloudSyncResult{
			NotModified: true,
			Summary:     "Up to date",
			LastSyncAt:  s.ServerNow().UTC().Format(time.RFC3339),
		}, nil
	}

	var remoteSnap SyncSnapshot
	remoteEmpty := len(strings.TrimSpace(string(rawRemote))) == 0
	if !remoteEmpty {
		if err := json.Unmarshal(rawRemote, &remoteSnap); err != nil {
			errMsg := fmt.Sprintf("invalid sync JSON in Gist: %v", err)
			s.setLastError(errMsg)
			return model.CloudSyncResult{}, errors.New(errMsg)
		}
		normalizeSnapshot(&remoteSnap)
	}

	now := s.ServerNow()
	localSnap, localCfg, err := s.buildLocalSnapshot(now)
	if err != nil {
		s.setLastError(err.Error())
		return model.CloudSyncResult{}, err
	}

	merged, mStats := MergeSnapshots(localSnap, remoteSnap, now)

	localChanged := !SnapshotsEquivalent(localSnap, merged)
	if localChanged {
		entitiesChanged := mStats.PulledProblems > 0 || mStats.PulledTopics > 0 || mStats.PulledSessions > 0 || mStats.DeletedItems > 0
		if entitiesChanged {
			if err := s.store.ApplyMergedSyncState(merged.Problems, merged.StudyTopics, merged.StudySessions, merged.Tombstones); err != nil {
				s.setLastError(err.Error())
				return model.CloudSyncResult{}, err
			}
		}
		if mStats.AdoptedSettings && merged.Settings != nil {
			nextCfg := ApplySyncSettings(localCfg, merged.Settings)
			if _, err := s.store.SaveSettingsPreserveTimestamp(nextCfg, merged.Settings.UpdatedAt); err != nil {
				s.setLastError(err.Error())
				return model.CloudSyncResult{}, err
			}
			if merged.Settings.ShuffleSeed != "" {
				_ = s.store.SetMeta("shuffle_seed", merged.Settings.ShuffleSeed)
			}
		} else if mStats.AdoptedShuffleSeed && merged.Settings != nil && merged.Settings.ShuffleSeed != "" {
			_ = s.store.SetMeta("shuffle_seed", merged.Settings.ShuffleSeed)
		}
		if mStats.AdoptedTimer {
			if latestTimer, lErr := s.store.GetTimerState(); lErr == nil && !timersEqual(latestTimer, localSnap.TimerState) &&
				latestTimer != nil && timerIsNewer(latestTimer, merged.TimerState) {
				merged.TimerState = normalizeTimerPtr(latestTimer)
				mStats.AdoptedTimer = false
			} else if merged.TimerState == nil {
				if err := s.store.ClearTimerState(); err != nil {
					s.setLastError(err.Error())
					return model.CloudSyncResult{}, err
				}
			} else if err := s.store.SaveTimerState(merged.TimerState); err != nil {
				s.setLastError(err.Error())
				return model.CloudSyncResult{}, err
			}
		}
	}

	pushed := false
	finalETag := remoteETag
	if remoteEmpty || !SnapshotsEquivalent(remoteSnap, merged) {
		payload, err := json.MarshalIndent(merged, "", "  ")
		if err != nil {
			s.setLastError(err.Error())
			return model.CloudSyncResult{}, err
		}
		newETag, err := s.client.UpdateGistWithETag(ctx, token, localCfg.CloudGistID, payload)
		if err != nil {
			s.setLastError(err.Error())
			return model.CloudSyncResult{}, err
		}
		finalETag = newETag
		pushed = true
	}

	s.lastETag = finalETag
	s.lastSyncedLocalSig = snapshotSignature(merged)

	lastAt := now.UTC().Format(time.RFC3339)
	summary := formatSyncSummary(mStats, pushed)
	_ = s.store.SetMeta("last_cloud_sync_at", lastAt)
	_ = s.store.SetMeta("last_cloud_sync_summary", summary)
	s.setLastError("")

	return model.CloudSyncResult{
		PulledProblems: mStats.PulledProblems,
		PulledTopics:   mStats.PulledTopics,
		PulledSessions: mStats.PulledSessions,
		PushedChanges:  pushed,
		DeletedItems:   mStats.DeletedItems,
		TimerUpdated:   mStats.AdoptedTimer,
		Summary:        summary,
		LastSyncAt:     lastAt,
	}, nil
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
