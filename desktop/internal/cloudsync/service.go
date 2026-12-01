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
	"net/http"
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
	store       *db.Store
	dataDir     string
	client      *GistClient
	driveClient *GoogleDriveClient

	saveToken        func(dataDir, token string) error
	loadToken        func(dataDir string) (string, error)
	deleteToken      func(dataDir string)
	saveDriveToken   func(dataDir string, tok secrets.GoogleDriveToken) error
	loadDriveToken   func(dataDir string) (secrets.GoogleDriveToken, error)
	deleteDriveToken func(dataDir string)

	clockOffsetMs atomic.Int64

	syncGate          chan struct{}
	lastETag          string
	lastGistID        string
	lastDriveFileID   string
	lastDriveChecksum string
	lastSyncVersion   db.ChangeVersion
	deviceOnce        sync.Once
	deviceID          string

	cacheMu    sync.Mutex
	cachedPair string
	cachedQR   string
	lastError  string
}

func NewService(store *db.Store, dataDir string) *Service {
	s := &Service{
		store:            store,
		dataDir:          dataDir,
		client:           NewGistClient(),
		driveClient:      NewGoogleDriveClient(),
		syncGate:         make(chan struct{}, 1),
		saveToken:        secrets.SaveGitHubToken,
		loadToken:        secrets.LoadGitHubToken,
		deleteToken:      secrets.DeleteGitHubToken,
		saveDriveToken:   secrets.SaveGoogleDriveToken,
		loadDriveToken:   secrets.LoadGoogleDriveToken,
		deleteDriveToken: secrets.DeleteGoogleDriveToken,
	}
	s.client.OnServerTime = s.observeServerTime
	s.driveClient.OnServerTime = s.observeServerTime
	s.loadClockOffset()
	return s
}

// NewServiceForTest constructs an isolated Service for tests (never touching the OS keyring).
func NewServiceForTest(store *db.Store, dataDir string, client *GistClient, tokenPtr *string) *Service {
	if client == nil {
		client = NewGistClient()
	}
	var unusedDrive secrets.GoogleDriveToken
	s := &Service{
		store:       store,
		dataDir:     dataDir,
		client:      client,
		driveClient: NewGoogleDriveClient(),
		syncGate:    make(chan struct{}, 1),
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
		saveDriveToken: func(_ string, tok secrets.GoogleDriveToken) error {
			unusedDrive = tok
			return nil
		},
		loadDriveToken: func(_ string) (secrets.GoogleDriveToken, error) {
			if unusedDrive.AccessToken == "" && unusedDrive.RefreshToken == "" {
				return secrets.GoogleDriveToken{}, errors.New("no token")
			}
			return unusedDrive, nil
		},
		deleteDriveToken: func(_ string) {
			unusedDrive = secrets.GoogleDriveToken{}
		},
	}
	s.client.OnServerTime = s.observeServerTime
	s.driveClient.OnServerTime = s.observeServerTime
	s.loadClockOffset()
	return s
}

// NewDriveServiceForTest constructs an isolated Google Drive Service for tests (never touching OS keyring).
func NewDriveServiceForTest(
	store *db.Store,
	dataDir string,
	driveClient *GoogleDriveClient,
	driveTokPtr *secrets.GoogleDriveToken,
) *Service {
	if driveClient == nil {
		driveClient = NewGoogleDriveClient()
	}
	var unusedGH string
	s := NewServiceForTest(store, dataDir, NewGistClient(), &unusedGH)
	s.driveClient = driveClient
	s.driveClient.OnServerTime = s.observeServerTime
	s.saveDriveToken = func(_ string, tok secrets.GoogleDriveToken) error {
		*driveTokPtr = tok
		return nil
	}
	s.loadDriveToken = func(_ string) (secrets.GoogleDriveToken, error) {
		if driveTokPtr.AccessToken == "" && driveTokPtr.RefreshToken == "" {
			return secrets.GoogleDriveToken{}, errors.New("no google drive token")
		}
		return *driveTokPtr, nil
	}
	s.deleteDriveToken = func(_ string) {
		*driveTokPtr = secrets.GoogleDriveToken{}
	}
	return s
}

// ActiveProvider returns the enabled and configured cloud sync backend ("gdrive", "gist", or "").
func ActiveProvider(cfg model.Settings) string {
	if !cfg.CloudSyncEnabled {
		return ""
	}
	switch strings.TrimSpace(cfg.CloudProvider) {
	case model.CloudProviderGoogleDrive:
		if strings.TrimSpace(cfg.CloudDriveFileID) != "" {
			return model.CloudProviderGoogleDrive
		}
		return ""
	case model.CloudProviderGist:
		if strings.TrimSpace(cfg.CloudGistID) != "" {
			return model.CloudProviderGist
		}
		return ""
	default:
		if strings.TrimSpace(cfg.CloudGistID) != "" {
			return model.CloudProviderGist
		}
		if strings.TrimSpace(cfg.CloudDriveFileID) != "" {
			return model.CloudProviderGoogleDrive
		}
		return ""
	}
}

// IsConfigured reports whether Cloud Sync has an active provider configuration.
func IsConfigured(cfg model.Settings) bool {
	return ActiveProvider(cfg) != ""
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

	provider := ActiveProvider(cfg)
	var connected bool
	var gistURL, pairURL, qr, accountEmail string
	if cfg.CloudGistID != "" {
		gistURL = "https://gist.github.com/" + cfg.CloudGistID
	}
	switch provider {
	case model.CloudProviderGoogleDrive:
		tok, tErr := s.loadDriveToken(s.dataDir)
		connected = tErr == nil && (strings.TrimSpace(tok.AccessToken) != "" || strings.TrimSpace(tok.RefreshToken) != "")
		accountEmail = tok.Email
	case model.CloudProviderGist:
		token, tErr := s.loadToken(s.dataDir)
		connected = tErr == nil && strings.TrimSpace(token) != ""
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
		Connected:            connected,
		Enabled:              cfg.CloudSyncEnabled,
		Provider:             provider,
		AccountEmail:         accountEmail,
		GistID:               cfg.CloudGistID,
		GistURL:              gistURL,
		DriveFileID:          cfg.CloudDriveFileID,
		GoogleClientID:       cfg.GoogleClientID,
		HasBuiltinGoogleAuth: HasBuiltinGoogleAuth(),
		PWAURL:               pwaURL,
		PairURL:              pairURL,
		QRDataURL:            qr,
		LastSyncAt:           lastAt,
		LastSyncSummary:      lastSum,
		LastError:            lastErr,
	}
}

// ConnectGoogleDrive runs browser OAuth 2.0 + PKCE, finds/creates copperlit-sync.json in Drive appDataFolder, and syncs.
func (s *Service) ConnectGoogleDrive(
	ctx context.Context,
	clientID, clientSecret string,
	openBrowser func(string),
) (model.CloudSyncStatus, error) {
	cfg, err := s.store.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	resolvedID, resolvedSecret := ResolveGoogleCredentials(clientID, clientSecret, cfg.GoogleClientID, cfg.GoogleClientSecret)
	if resolvedID == "" {
		return s.Status(), errors.New("enter a Google OAuth Client ID first (see Google Drive Sync guide)")
	}

	tok, err := s.driveClient.AuthorizeLoopback(ctx, resolvedID, resolvedSecret, openBrowser)
	if err != nil {
		s.setLastError(err.Error())
		return s.Status(), err
	}

	fileID, _, err := s.driveClient.FindSyncFile(ctx, tok.AccessToken)
	if err != nil {
		s.setLastError(err.Error())
		return s.Status(), err
	}
	if fileID == "" {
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
		createdID, _, err := s.driveClient.CreateSyncFile(ctx, tok.AccessToken, raw)
		if err != nil {
			s.setLastError(err.Error())
			return s.Status(), err
		}
		fileID = createdID
	}

	if err := s.saveDriveToken(s.dataDir, tok); err != nil {
		s.setLastError(err.Error())
		return s.Status(), err
	}
	s.deleteToken(s.dataDir)

	// Re-read settings before persisting so concurrent edits are not clobbered.
	cfg, err = s.store.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	cfg.CloudSyncEnabled = true
	cfg.CloudProvider = model.CloudProviderGoogleDrive
	cfg.CloudDriveFileID = fileID
	if strings.TrimSpace(clientID) != "" || strings.TrimSpace(cfg.GoogleClientID) != "" {
		cfg.GoogleClientID = resolvedID
		cfg.GoogleClientSecret = resolvedSecret
	}
	if _, err := s.store.SaveSettingsPreserveTimestamp(cfg, ""); err != nil {
		s.setLastError(err.Error())
		return s.Status(), err
	}
	s.lastETag = ""
	s.lastGistID = ""
	s.lastDriveFileID = ""
	s.lastDriveChecksum = ""
	s.invalidateQR()
	s.setLastError("")

	if _, err := s.SyncNow(ctx); err != nil {
		return s.Status(), err
	}
	return s.Status(), nil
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
	s.deleteDriveToken(s.dataDir)

	cfg, err := s.store.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	cfg.CloudSyncEnabled = true
	cfg.CloudProvider = model.CloudProviderGist
	cfg.CloudGistID = gistID
	cfg.CloudPWAURL = pwaURL
	if _, err := s.store.SaveSettingsPreserveTimestamp(cfg, ""); err != nil {
		s.setLastError(err.Error())
		return s.Status(), err
	}
	s.lastDriveFileID = ""
	s.lastDriveChecksum = ""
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
	s.lastDriveFileID = ""
	s.lastDriveChecksum = ""

	s.deleteToken(s.dataDir)
	s.deleteDriveToken(s.dataDir)
	cfg, err := s.store.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	cfg.CloudSyncEnabled = false
	cfg.CloudProvider = ""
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
	switch ActiveProvider(cfg) {
	case model.CloudProviderGoogleDrive:
		return s.syncGoogleDrive(ctx, cfg, pollOnly)
	case model.CloudProviderGist:
		return s.syncGist(ctx, cfg, pollOnly)
	default:
		return model.CloudSyncResult{}, errors.New("cloud sync is not configured")
	}
}

func (s *Service) syncGist(ctx context.Context, cfg model.Settings, pollOnly bool) (model.CloudSyncResult, error) {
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
	merged, changes, version, err := s.mergeWithLocal(remote, model.CloudProviderGist, cfg.CloudGistID, now)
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

func (s *Service) validDriveToken(ctx context.Context, cfg model.Settings, forceRefresh bool) (secrets.GoogleDriveToken, error) {
	tok, err := s.loadDriveToken(s.dataDir)
	if err != nil {
		return secrets.GoogleDriveToken{}, errors.New("Google Drive session missing — please sign in again")
	}
	needsRefresh := forceRefresh || strings.TrimSpace(tok.AccessToken) == ""
	if !needsRefresh && strings.TrimSpace(tok.Expiry) != "" {
		if exp, ok := parseRFC3339Any(tok.Expiry); ok && time.Now().UTC().Add(90*time.Second).After(exp) {
			needsRefresh = true
		}
	}
	if !needsRefresh {
		return tok, nil
	}
	if strings.TrimSpace(tok.RefreshToken) == "" {
		return secrets.GoogleDriveToken{}, errors.New("Google Drive token expired — please sign in again")
	}
	cid, csec := ResolveGoogleCredentials("", "", cfg.GoogleClientID, cfg.GoogleClientSecret)
	refreshed, err := s.driveClient.RefreshToken(ctx, cid, csec, tok.RefreshToken)
	if err != nil {
		return secrets.GoogleDriveToken{}, err
	}
	refreshed.Email = tok.Email
	if refreshed.Email == "" {
		if email, eErr := s.driveClient.FetchAccountEmail(ctx, refreshed.AccessToken); eErr == nil {
			refreshed.Email = email
		}
	}
	_ = s.saveDriveToken(s.dataDir, refreshed)
	return refreshed, nil
}

func (s *Service) syncGoogleDrive(ctx context.Context, cfg model.Settings, pollOnly bool) (model.CloudSyncResult, error) {
	tok, err := s.validDriveToken(ctx, cfg, false)
	if err != nil {
		return model.CloudSyncResult{}, err
	}
	withAuth := func(fn func(accessToken string) error) error {
		callErr := fn(tok.AccessToken)
		if isGoogleStatus(callErr, http.StatusUnauthorized) && strings.TrimSpace(tok.RefreshToken) != "" {
			refreshed, rErr := s.validDriveToken(ctx, cfg, true)
			if rErr != nil {
				return rErr
			}
			tok = refreshed
			return fn(tok.AccessToken)
		}
		return callErr
	}

	knownChecksum := ""
	if pollOnly && s.lastDriveChecksum != "" && cfg.CloudDriveFileID == s.lastDriveFileID {
		if version, err := s.store.ChangeVersion(); err == nil && version == s.lastSyncVersion {
			knownChecksum = s.lastDriveChecksum
		}
	}

	fileID := cfg.CloudDriveFileID
	expectedFileID := cfg.CloudDriveFileID
	var rawRemote []byte
	var remoteChecksum string
	var notModified bool

	err = withAuth(func(accessToken string) error {
		var fErr error
		rawRemote, remoteChecksum, notModified, fErr = s.driveClient.FetchFileConditional(ctx, accessToken, fileID, knownChecksum)
		if isGoogleStatus(fErr, http.StatusNotFound) {
			foundID, _, findErr := s.driveClient.FindSyncFile(ctx, accessToken)
			if findErr != nil {
				return findErr
			}
			fileID = foundID
			if fileID == "" {
				rawRemote, remoteChecksum, notModified = nil, "", false
				return nil
			}
			rawRemote, remoteChecksum, notModified, fErr = s.driveClient.FetchFileConditional(ctx, accessToken, fileID, "")
		}
		return fErr
	})
	if err != nil {
		return model.CloudSyncResult{}, err
	}
	if fileID != "" && fileID != cfg.CloudDriveFileID {
		cfg.CloudDriveFileID = fileID
		_, _ = s.store.SaveSettingsPreserveTimestamp(cfg, "")
		expectedFileID = fileID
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
			return model.CloudSyncResult{}, fmt.Errorf("invalid sync JSON in Google Drive: %w", err)
		}
		normalizeSnapshot(&remote)
	}

	now := s.ServerNow()
	merged, changes, version, err := s.mergeWithLocal(remote, model.CloudProviderGoogleDrive, expectedFileID, now)
	if err != nil {
		return model.CloudSyncResult{}, err
	}
	result := model.CloudSyncResult{
		PulledProblems: changes.PulledProblems, PulledTopics: changes.PulledTopics,
		PulledSessions: changes.PulledSessions, DeletedItems: changes.DeletedItems,
		TimerUpdated:    changes.AdoptedTimer,
		SettingsUpdated: changes.AdoptedSettings || changes.AdoptedShuffleSeed,
	}

	finalChecksum := remoteChecksum
	if fileID == "" || remoteEmpty || !SnapshotsEquivalent(remote, merged) {
		payload, err := json.Marshal(merged)
		if err != nil {
			return result, err
		}
		err = withAuth(func(accessToken string) error {
			if fileID == "" {
				createdID, csum, cErr := s.driveClient.CreateSyncFile(ctx, accessToken, payload)
				if cErr != nil {
					return cErr
				}
				fileID = createdID
				finalChecksum = csum
				return nil
			}
			csum, uErr := s.driveClient.UpdateFile(ctx, accessToken, fileID, payload)
			if uErr != nil {
				return uErr
			}
			finalChecksum = csum
			return nil
		})
		if err != nil {
			return result, err
		}
		if fileID != cfg.CloudDriveFileID {
			if latestCfg, cErr := s.store.GetSettings(); cErr == nil && ActiveProvider(latestCfg) == model.CloudProviderGoogleDrive {
				latestCfg.CloudDriveFileID = fileID
				_, _ = s.store.SaveSettingsPreserveTimestamp(latestCfg, "")
			}
		}
		result.PushedChanges = true
	}

	result.LastSyncAt = now.UTC().Format(time.RFC3339)
	result.Summary = formatSyncSummary(changes, result.PushedChanges)
	current, unchanged, err := s.store.SaveCloudSyncSummary(version, result.LastSyncAt, result.Summary)
	s.lastDriveChecksum = ""
	if err == nil && unchanged && fileID != "" {
		s.lastDriveChecksum, s.lastDriveFileID, s.lastSyncVersion = finalChecksum, fileID, current
	}
	return result, err
}

// MergeRemoteSnapshot merges an incoming full snapshot (e.g. over LAN/Tailscale)
// with the local store and returns the converged snapshot plus change counts.
func (s *Service) MergeRemoteSnapshot(remote model.SyncSnapshot) (model.SyncSnapshot, model.CloudSyncResult, error) {
	s.syncGate <- struct{}{}
	defer func() { <-s.syncGate }()

	normalizeSnapshot(&remote)
	now := s.ServerNow()

	for range 4 {
		version, err := s.store.ChangeVersion()
		if err != nil {
			return model.SyncSnapshot{}, model.CloudSyncResult{}, err
		}
		local, cfg, err := s.buildLocalSnapshot(now)
		if err != nil {
			return model.SyncSnapshot{}, model.CloudSyncResult{}, err
		}
		merged, changes := MergeSnapshots(local, remote, now)
		update := buildCloudMergeUpdate(cfg, merged, changes)
		if _, applied, err := s.store.ApplyCloudMerge(version, update); err != nil {
			return model.SyncSnapshot{}, model.CloudSyncResult{}, err
		} else if !applied {
			continue
		}
		res := model.CloudSyncResult{
			PulledProblems:  changes.PulledProblems,
			PulledTopics:    changes.PulledTopics,
			PulledSessions:  changes.PulledSessions,
			DeletedItems:    changes.DeletedItems,
			TimerUpdated:    changes.AdoptedTimer,
			SettingsUpdated: changes.AdoptedSettings || changes.AdoptedShuffleSeed,
			PushedChanges:   !SnapshotsEquivalent(remote, merged),
			LastSyncAt:      now.UTC().Format(time.RFC3339),
		}
		res.Summary = formatSyncSummary(changes, res.PushedChanges)
		return merged, res, nil
	}
	return model.SyncSnapshot{}, model.CloudSyncResult{}, errors.New("local data changed during LAN snapshot merge; please retry")
}

func buildCloudMergeUpdate(cfg model.Settings, merged SyncSnapshot, changes MergeStats) db.CloudMerge {
	update := db.CloudMerge{
		EntitiesChanged: changes.PulledProblems+changes.PulledTopics+changes.PulledSessions+changes.DeletedItems > 0,
		Problems:        merged.Problems,
		Topics:          merged.StudyTopics,
		Sessions:        merged.StudySessions,
		Tombstones:      merged.Tombstones,
		TimerChanged:    changes.AdoptedTimer,
		Timer:           merged.TimerState,
	}
	if changes.AdoptedSettings && merged.Settings != nil {
		settings := ApplySyncSettings(cfg, merged.Settings)
		update.Settings, update.SettingsTime = &settings, merged.Settings.UpdatedAt
	}
	if (changes.AdoptedSettings || changes.AdoptedShuffleSeed) && merged.Settings != nil {
		update.ShuffleSeed = &merged.Settings.ShuffleSeed
	}
	return update
}

func (s *Service) mergeWithLocal(remote SyncSnapshot, provider, targetID string, now time.Time) (SyncSnapshot, MergeStats, db.ChangeVersion, error) {
	for range 4 {
		version, err := s.store.ChangeVersion()
		if err != nil {
			return SyncSnapshot{}, MergeStats{}, version, err
		}
		local, cfg, err := s.buildLocalSnapshot(now)
		if err != nil {
			return SyncSnapshot{}, MergeStats{}, version, err
		}
		currentID := cfg.CloudGistID
		if provider == model.CloudProviderGoogleDrive {
			currentID = cfg.CloudDriveFileID
		}
		if ActiveProvider(cfg) != provider || currentID != targetID {
			return SyncSnapshot{}, MergeStats{}, version, errors.New("cloud sync connection changed")
		}
		merged, changes := MergeSnapshots(local, remote, now)
		update := buildCloudMergeUpdate(cfg, merged, changes)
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
