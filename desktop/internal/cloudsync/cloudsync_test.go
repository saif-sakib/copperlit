package cloudsync

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestDisconnectedStatusSkipsKeyring(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewService(store, store.DataDir())
	service.loadToken = func(string) (string, error) {
		t.Fatal("disconnected status should not access the keyring")
		return "", nil
	}
	if status := service.Status(); status.Enabled || status.Connected || status.PairURL != "" {
		t.Fatalf("unexpected disconnected status: %+v", status)
	}
}

func TestMergeSnapshotsConcurrentSessionsAndLegacyNoDoubleCount(t *testing.T) {
	now := time.Date(2026, 11, 27, 18, 0, 0, 0, time.UTC)

	local := SyncSnapshot{
		UpdatedBy: "pc-1",
		Problems: []model.Problem{
			{
				Key:         "2042#C",
				ContestID:   2042,
				Index:       "C",
				Name:        "Competitive Fishing",
				Rating:      1800,
				TimeMinutes: 45, // 30m legacy + 15m session
				Status:      model.StatusDoing,
				UpdatedAt:   "2026-11-27T17:00:00Z",
			},
		},
		StudyTopics: []model.StudyTopic{
			{
				ID:           "topic:backend",
				Name:         "Backend Study",
				Category:     "Engineering",
				Color:        "#38bdf8",
				TotalMinutes: 60, // 20m base + 40m sess-pc-1
				UpdatedAt:    "2026-11-27T17:00:00Z",
			},
		},
		StudySessions: []model.StudySession{
			{ClientID: "sess-prob-1", Kind: model.TimerKindProblem, RefKey: "2042#C", Title: "Competitive Fishing", StudyDate: "2026-11-27", Minutes: 15, CreatedAt: "2026-11-27T16:30:00Z"},
			{ClientID: "sess-pc-1", Kind: model.TimerKindTopic, RefKey: "topic:backend", Title: "Backend Study", StudyDate: "2026-11-27", Minutes: 40, CreatedAt: "2026-11-27T17:00:00Z"},
		},
	}

	remote := SyncSnapshot{
		UpdatedBy: "phone-1",
		Problems: []model.Problem{
			{
				Key:         "2042#C",
				ContestID:   2042,
				Index:       "C",
				Name:        "Competitive Fishing",
				Rating:      1800,
				TimeMinutes: 55, // 30m legacy + 25m phone session (hadn't seen pc's 15m session)
				Status:      model.StatusSolved,
				SolvedAt:    "2026-11-27T17:30:00Z",
				UpdatedAt:   "2026-11-27T17:30:00Z",
			},
		},
		StudyTopics: []model.StudyTopic{
			{
				ID:           "topic:backend",
				Name:         "Backend Study",
				Category:     "Engineering",
				Color:        "#38bdf8",
				TotalMinutes: 50, // 20m base + 30m sess-phone-1
				UpdatedAt:    "2026-11-27T17:20:00Z",
			},
		},
		StudySessions: []model.StudySession{
			{ClientID: "sess-prob-2", Kind: model.TimerKindProblem, RefKey: "2042#C", Title: "Competitive Fishing", StudyDate: "2026-11-27", Minutes: 25, CreatedAt: "2026-11-27T17:30:00Z"},
			{ClientID: "sess-phone-1", Kind: model.TimerKindTopic, RefKey: "topic:backend", Title: "Backend Study", StudyDate: "2026-11-27", Minutes: 30, CreatedAt: "2026-11-27T17:20:00Z"},
		},
	}

	merged, stats := MergeSnapshots(local, remote, now)
	if stats.PulledSessions != 2 {
		t.Fatalf("expected 2 pulled sessions, got %+v", stats)
	}
	if len(merged.StudySessions) != 4 {
		t.Fatalf("expected 4 sessions, got %d", len(merged.StudySessions))
	}
	// Problem: 30m legacy base + 15m + 25m = 70m
	if merged.Problems[0].TimeMinutes != 70 || merged.Problems[0].Status != model.StatusSolved {
		t.Fatalf("unexpected merged problem: %+v", merged.Problems[0])
	}
	// Topic: 20m base + 40m + 30m = 90m
	if merged.StudyTopics[0].TotalMinutes != 90 {
		t.Fatalf("expected topic TotalMinutes=90, got %+v", merged.StudyTopics[0])
	}
}

func TestMergeSnapshotsTombstonesAndSettings(t *testing.T) {
	now := time.Date(2026, 11, 27, 18, 0, 0, 0, time.UTC)

	local := SyncSnapshot{
		Settings: &SyncSettings{
			Handle:       "saif",
			GoalStudyMin: 120,
			UpdatedAt:    "2026-11-27T10:00:00Z",
		},
		Problems: []model.Problem{
			{Key: "100#A", ContestID: 100, Index: "A", Name: "Old", UpdatedAt: "2026-11-27T10:00:00Z"},
			{Key: "200#B", ContestID: 200, Index: "B", Name: "Recreated", UpdatedAt: "2026-11-27T16:00:00Z"},
		},
		StudySessions: []model.StudySession{
			{ClientID: "sess-del", Kind: model.TimerKindTopic, RefKey: "topic:a", Title: "A", StudyDate: "2026-11-27", Minutes: 30},
		},
		Tombstones: []model.Tombstone{
			{EntityType: "problem", EntityKey: "200#B", DeletedAt: "2026-11-27T12:00:00Z"}, // older than local UpdatedAt -> resurrected!
		},
	}

	remote := SyncSnapshot{
		Settings: &SyncSettings{
			Handle:       "saif",
			GoalStudyMin: 180,
			UpdatedAt:    "2026-11-27T15:00:00Z",
		},
		Tombstones: []model.Tombstone{
			{EntityType: "problem", EntityKey: "100#A", DeletedAt: "2026-11-27T14:00:00Z"},
			{EntityType: "session", EntityKey: "sess-del", DeletedAt: "2026-11-27T14:00:00Z"},
		},
	}

	merged, stats := MergeSnapshots(local, remote, now)
	if !stats.AdoptedSettings || merged.Settings == nil || merged.Settings.GoalStudyMin != 180 {
		t.Fatalf("expected remote newer settings adopted, got %+v stats=%+v", merged.Settings, stats)
	}
	if len(merged.Problems) != 1 || merged.Problems[0].Key != "200#B" {
		t.Fatalf("expected 100#A tombstoned and 200#B resurrected, got %+v", merged.Problems)
	}
	if len(merged.StudySessions) != 0 {
		t.Fatalf("expected sess-del tombstoned, got %+v", merged.StudySessions)
	}
	for _, tb := range merged.Tombstones {
		if tb.EntityType == "problem" && tb.EntityKey == "200#B" {
			t.Fatalf("expected resurrected tombstone cleared, still got %+v", tb)
		}
	}
	if !SnapshotsEquivalent(merged, merged) {
		t.Fatal("SnapshotsEquivalent should be reflexive")
	}
}

func TestGistClientAndServiceRoundTrip(t *testing.T) {
	const testToken = "ghp_testtoken1234567890"
	const testGistID = "gist1234567890"

	var mu sync.Mutex
	var patchCount int
	var truncateRaw bool
	var etagSeq int
	currentETag := `"etag-1"`
	storedContent := ""

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expectedAuth := "Bearer " + testToken
		if r.URL.Path == "/raw/"+testGistID {
			expectedAuth = ""
		}
		if r.Header.Get("Authorization") != expectedAuth {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Bad credentials"}`))
			return
		}
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/gists":
			perPage := r.URL.Query().Get("per_page")
			if perPage == "1" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`[]`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPost && r.URL.Path == "/gists":
			raw, _ := io.ReadAll(r.Body)
			var body gistPayload
			_ = json.Unmarshal(raw, &body)
			if body.Public {
				t.Fatalf("expected private gist, got public=true")
			}
			storedContent = body.Files[SyncFilename].Content
			etagSeq++
			currentETag = `"etag-created"`
			w.Header().Set("ETag", currentETag)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(gistPayload{ID: testGistID, Public: false, Files: body.Files})
		case r.Method == http.MethodGet && r.URL.Path == "/gists/"+testGistID:
			if inm := r.Header.Get("If-None-Match"); inm != "" && inm == currentETag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", currentETag)
			file := gistFile{Content: storedContent}
			if truncateRaw {
				file = gistFile{Content: "{", Truncated: true, RawURL: srv.URL + "/raw/" + testGistID}
			}
			_ = json.NewEncoder(w).Encode(gistPayload{
				ID: testGistID,
				Files: map[string]gistFile{
					SyncFilename: file,
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/raw/"+testGistID:
			_, _ = w.Write([]byte(storedContent))
		case r.Method == http.MethodPatch && r.URL.Path == "/gists/"+testGistID:
			patchCount++
			etagSeq++
			currentETag = `"etag-p` + string(rune('0'+etagSeq)) + `"`
			raw, _ := io.ReadAll(r.Body)
			var body struct {
				Files map[string]struct {
					Content string `json:"content"`
				} `json:"files"`
			}
			_ = json.Unmarshal(raw, &body)
			storedContent = body.Files[SyncFilename].Content
			w.Header().Set("ETag", currentETag)
			_ = json.NewEncoder(w).Encode(gistPayload{ID: testGistID})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dir1 := t.TempDir()
	store1, err := db.Open(dir1)
	if err != nil {
		t.Fatalf("Open store1: %v", err)
	}
	defer store1.Close()

	cfg1, _ := store1.GetSettings()
	cfg1.UIZoom = 1.4 // machine-local, must NOT be overwritten
	cfg1.Handle = "saif_test"
	_, _ = store1.SaveSettings(cfg1)

	client := NewGistClient()
	client.BaseURL = srv.URL
	memTok := ""
	svc1 := NewServiceForTest(store1, dir1, client, &memTok)

	ctx := context.Background()
	st, err := svc1.Connect(ctx, testToken, "", "https://saif-sakib.github.io/upsolve_tracker")
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if !st.Connected || st.GistID != testGistID || !strings.HasPrefix(st.PairURL, model.DefaultCloudPWAURL+"#cloud=") || !strings.HasPrefix(st.QRDataURL, "data:image/png;base64,") {
		t.Fatalf("unexpected CloudSyncStatus: %+v", st)
	}
	st, err = svc1.UpdatePWAURL("http://example.com/phone/")
	if err == nil || st.PWAURL != model.DefaultCloudPWAURL {
		t.Fatal("an insecure URL must leave the hosted pairing URL unchanged")
	}

	// Second sync immediately -> should be no-op and NOT push to Gist
	patchesBefore := patchCount
	res2, err := svc1.SyncNow(ctx)
	if err != nil || res2.PushedChanges || patchCount != patchesBefore {
		t.Fatalf("expected idempotent second sync (no PATCH), res=%+v err=%v patchDelta=%d", res2, err, patchCount-patchesBefore)
	}

	// Simulate phone adding a session, topic, shuffleSeed, and active TimerState
	var remoteSnap SyncSnapshot
	if err := json.Unmarshal([]byte(storedContent), &remoteSnap); err != nil {
		t.Fatalf("unmarshal stored gist: %v", err)
	}
	remoteSnap.Settings.ShuffleSeed = "seedXYZ"
	startMs := int64(1700000000000)
	remoteSnap.TimerState = &model.TimerState{
		Kind:      model.TimerKindTopic,
		Key:       "topic:mobile",
		ElapsedMs: 12000,
		StartedAt: &startMs,
		Mode:      "down",
		LimitMin:  45,
		UpdatedAt: "2026-11-27T17:55:00Z",
		UpdatedBy: "mobile-1",
	}
	remoteSnap.StudyTopics = append(remoteSnap.StudyTopics, model.StudyTopic{
		ID:           "topic:mobile",
		Name:         "Mobile Offline Study",
		Category:     "Engineering",
		Color:        "#ec4899",
		TotalMinutes: 45,
		CreatedAt:    "2026-11-27T17:50:00Z",
		UpdatedAt:    "2026-11-27T17:50:00Z",
	})
	remoteSnap.StudySessions = append(remoteSnap.StudySessions, model.StudySession{
		ClientID:  "phone-sess-999",
		Kind:      model.TimerKindTopic,
		RefKey:    "topic:mobile",
		Title:     "Mobile Offline Study",
		Category:  "Engineering",
		Color:     "#ec4899",
		StudyDate: "2026-11-27",
		Minutes:   45,
		Notes:     "Studied on bus offline",
		CreatedAt: "2026-11-27T17:50:00Z",
	})
	updatedBytes, _ := json.Marshal(remoteSnap)
	mu.Lock()
	storedContent = string(updatedBytes)
	currentETag = `"etag-remote-2"`
	truncateRaw = true // Also verify truncated raw_url path!
	mu.Unlock()

	// Conditional SyncPoll should pick up new ETag and adopt TimerState + ShuffleSeed
	res3, err := svc1.SyncPoll(ctx)
	if err != nil || res3.NotModified || res3.PulledSessions != 1 || res3.PulledTopics < 1 || !res3.TimerUpdated {
		t.Fatalf("expected SyncPoll to pull session/topic/timer, res=%+v err=%v", res3, err)
	}
	sessions, err := store1.ListStudySessions()
	if err != nil || len(sessions) != 1 || sessions[0].ClientID != "phone-sess-999" {
		t.Fatalf("expected synced phone session in SQLite, got %+v err=%v", sessions, err)
	}
	syncedTimer, err := store1.GetTimerState()
	if err != nil || syncedTimer == nil || syncedTimer.Key != "topic:mobile" || syncedTimer.LimitMin != 45 || syncedTimer.StartedAt == nil {
		t.Fatalf("expected synced TimerState, got %+v err=%v", syncedTimer, err)
	}
	syncedSeed, _ := store1.GetMeta("shuffle_seed")
	if syncedSeed != "seedXYZ" {
		t.Fatalf("expected synced shuffle_seed=seedXYZ, got %q", syncedSeed)
	}
	// Immediate SyncPoll when unchanged -> HTTP 304 NotModified
	res4, err := svc1.SyncPoll(ctx)
	if err != nil || !res4.NotModified {
		t.Fatalf("expected 304 NotModified on idle SyncPoll, got %+v err=%v", res4, err)
	}
	// Machine-local zoom must stay 1.4
	cfgAfter, _ := store1.GetSettings()
	if cfgAfter.UIZoom != 1.4 {
		t.Fatalf("expected local UIZoom 1.4 preserved, got %v", cfgAfter.UIZoom)
	}
}

func TestMergeTimerStateConflictAndTombstone(t *testing.T) {
	now := time.Date(2026, 11, 27, 19, 0, 0, 0, time.UTC)
	startMs := int64(1700000000000)

	// Older / empty UpdatedAt loses to newer explicit pause timestamp
	local := SyncSnapshot{
		StudyTopics: []model.StudyTopic{{ID: "topic:backend", Name: "Backend", UpdatedAt: "2026-11-27T18:00:00Z"}},
		TimerState: &model.TimerState{
			Kind:      model.TimerKindTopic,
			Key:       "topic:backend",
			ElapsedMs: 5000,
			StartedAt: &startMs,
			Mode:      "up",
			LimitMin:  30,
			UpdatedAt: "2026-11-27T18:00:00Z",
		},
	}
	remote := SyncSnapshot{
		StudyTopics: []model.StudyTopic{{ID: "topic:backend", Name: "Backend", UpdatedAt: "2026-11-27T18:00:00Z"}},
		TimerState: &model.TimerState{
			Kind:      model.TimerKindTopic,
			Key:       "topic:backend",
			ElapsedMs: 65000,
			StartedAt: nil,
			Mode:      "up",
			LimitMin:  30,
			UpdatedAt: "2026-11-27T18:02:00Z",
		},
	}
	merged, mStats := MergeSnapshots(local, remote, now)
	if !mStats.AdoptedTimer || merged.TimerState == nil || merged.TimerState.StartedAt != nil || merged.TimerState.ElapsedMs != 65000 {
		t.Fatalf("expected newer paused timer to win, got %+v stats=%+v", merged.TimerState, mStats)
	}

	// Tombstoned timer topic clears timer state
	remote.Tombstones = []model.Tombstone{{EntityType: "topic", EntityKey: "topic:backend", DeletedAt: "2026-11-27T18:05:00Z"}}
	mergedDel, _ := MergeSnapshots(local, remote, now)
	if mergedDel.TimerState != nil {
		t.Fatalf("expected tombstoned topic to clear TimerState, got %+v", mergedDel.TimerState)
	}
}

func TestClockSkewCalibrationAndPersistence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate server UTC being 30s behind local wall clock
		w.Header().Set("Date", time.Now().UTC().Add(-30*time.Second).Format(http.TimeFormat))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	store, err := db.Open(dir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	client := NewGistClient()
	client.BaseURL = srv.URL
	tok := "ghp_clocktest"
	svc := NewServiceForTest(store, dir, client, &tok)

	if err := client.ValidateToken(context.Background(), tok); err != nil {
		t.Fatalf("ValidateToken: %v", err)
	}
	skew := time.Since(svc.ServerNow())
	if skew < 27*time.Second || skew > 33*time.Second {
		t.Fatalf("expected ServerNow calibrated ~30s behind local clock, got skew=%v", skew)
	}
	persisted, _ := store.GetMeta("cloud_clock_offset_ms")
	if persisted == "" || persisted == "0" {
		t.Fatalf("expected persisted cloud_clock_offset_ms, got %q", persisted)
	}

	// Reloading service must restore persisted clock offset before any HTTP request
	svc2 := NewServiceForTest(store, dir, NewGistClient(), &tok)
	skew2 := time.Since(svc2.ServerNow())
	if skew2 < 27*time.Second || skew2 > 33*time.Second {
		t.Fatalf("expected reloaded Service to restore offset ~30s, got skew=%v", skew2)
	}
}

func TestMergeTimerStateRevBeatsSkewedClock(t *testing.T) {
	now := time.Date(2026, 11, 27, 19, 0, 0, 0, time.UTC)
	startMs := now.Add(-1 * time.Minute).UnixMilli()

	// Higher Rev wins even when lower-Rev timer carries a +5m future timestamp from a skewed clock
	local := SyncSnapshot{
		StudyTopics: []model.StudyTopic{{ID: "topic:backend", Name: "Backend", UpdatedAt: "2026-11-27T18:00:00Z"}},
		TimerState: &model.TimerState{
			Kind:      model.TimerKindTopic,
			Key:       "topic:backend",
			ElapsedMs: 12000,
			Mode:      "up",
			LimitMin:  30,
			Rev:       2,
			UpdatedAt: "2026-11-27T18:00:00Z",
			UpdatedBy: "mobile-1",
		},
	}
	remote := SyncSnapshot{
		StudyTopics: []model.StudyTopic{{ID: "topic:backend", Name: "Backend", UpdatedAt: "2026-11-27T18:00:00Z"}},
		TimerState: &model.TimerState{
			Kind:      model.TimerKindTopic,
			Key:       "topic:backend",
			ElapsedMs: 5000,
			StartedAt: &startMs,
			Mode:      "up",
			LimitMin:  30,
			Rev:       1,
			UpdatedAt: "2026-11-27T18:05:00Z",
			UpdatedBy: "pc-1",
		},
	}
	merged, stats := MergeSnapshots(local, remote, now)
	if stats.AdoptedTimer || merged.TimerState == nil || merged.TimerState.Rev != 2 || merged.TimerState.ElapsedMs != 12000 {
		t.Fatalf("expected Rev=2 to beat skewed future UpdatedAt with Rev=1, got %+v stats=%+v", merged.TimerState, stats)
	}

	// Legacy TimerState with empty UpdatedAt synthesizes timestamp from StartedAt
	legacyLocal := SyncSnapshot{
		StudyTopics: local.StudyTopics,
		TimerState: &model.TimerState{
			Kind:      model.TimerKindTopic,
			Key:       "topic:backend",
			ElapsedMs: 1000,
			StartedAt: &startMs,
			Mode:      "up",
			LimitMin:  30,
		},
	}
	olderIdleRemote := SyncSnapshot{
		StudyTopics: local.StudyTopics,
		TimerState: &model.TimerState{
			Kind:      model.TimerKindTopic,
			Key:       "topic:backend",
			ElapsedMs: 0,
			Mode:      "up",
			LimitMin:  30,
			UpdatedAt: now.Add(-10 * time.Minute).UTC().Format(time.RFC3339),
		},
	}
	mergedLegacy, _ := MergeSnapshots(legacyLocal, olderIdleRemote, now)
	if mergedLegacy.TimerState == nil || mergedLegacy.TimerState.StartedAt == nil || mergedLegacy.TimerState.ElapsedMs != 1000 {
		t.Fatalf("expected legacy timer with StartedAt to synthesize UpdatedAt and win over older idle timer, got %+v", mergedLegacy.TimerState)
	}
}

func TestSyncPollDoesNotClobberInFlightTimerMutation(t *testing.T) {
	const testGistID = "gist_inflight_1"
	const testToken = "ghp_inflight"

	dir := t.TempDir()
	store, err := db.Open(dir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	_ = store.SaveTimerState(&model.TimerState{
		Kind:      model.TimerKindTopic,
		Key:       "topic:backend",
		ElapsedMs: 5000,
		Mode:      "up",
		LimitMin:  30,
		Rev:       1,
		UpdatedAt: "2026-11-27T18:00:00Z",
		UpdatedBy: "pc-1",
	})
	cfg, _ := store.GetSettings()
	cfg.CloudSyncEnabled = true
	cfg.CloudGistID = testGistID
	_, _ = store.SaveSettings(cfg)

	remoteSnap := SyncSnapshot{
		SchemaVersion: SchemaVersion,
		StudyTopics: []model.StudyTopic{
			{ID: "topic:backend", Name: "Backend Study", Category: "Engineering", Color: "#38bdf8", UpdatedAt: "2026-11-27T18:00:00Z"},
		},
		TimerState: &model.TimerState{
			Kind:      model.TimerKindTopic,
			Key:       "topic:backend",
			ElapsedMs: 10000,
			Mode:      "up",
			LimitMin:  30,
			Rev:       1,
			UpdatedAt: "2026-11-27T18:01:00Z",
			UpdatedBy: "mobile-1",
		},
	}
	remoteRaw, _ := json.Marshal(remoteSnap)

	var patchedSnap SyncSnapshot
	var patchCount int
	var mu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/gists/"+testGistID:
			// Simulate user clicking Pause on PC WHILE GET is in flight!
			_ = store.SaveTimerState(&model.TimerState{
				Kind:      model.TimerKindTopic,
				Key:       "topic:backend",
				ElapsedMs: 99000,
				Mode:      "up",
				LimitMin:  30,
				Rev:       2,
				UpdatedAt: "2026-11-27T18:02:00Z",
				UpdatedBy: "pc-1",
			})
			w.Header().Set("ETag", `"etag-get-1"`)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(gistPayload{
				ID: testGistID,
				Files: map[string]gistFile{
					SyncFilename: {Content: string(remoteRaw)},
				},
			})
		case r.Method == http.MethodPatch && r.URL.Path == "/gists/"+testGistID:
			patchCount++
			body, _ := io.ReadAll(r.Body)
			var req struct {
				Files map[string]struct {
					Content string `json:"content"`
				} `json:"files"`
			}
			_ = json.Unmarshal(body, &req)
			_ = json.Unmarshal([]byte(req.Files[SyncFilename].Content), &patchedSnap)
			w.Header().Set("ETag", `"etag-patch-2"`)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(gistPayload{ID: testGistID})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewGistClient()
	client.BaseURL = srv.URL
	tok := testToken
	svc := NewServiceForTest(store, dir, client, &tok)

	res, err := svc.SyncPoll(context.Background())
	if err != nil {
		t.Fatalf("SyncPoll: %v", err)
	}
	if res.TimerUpdated {
		t.Fatalf("expected local Rev=2 click NOT to be clobbered by remote Rev=1, res=%+v", res)
	}
	got, err := store.GetTimerState()
	if err != nil || got == nil || got.Rev != 2 || got.ElapsedMs != 99000 {
		t.Fatalf("expected SQLite timer Rev=2 ElapsedMs=99000 preserved, got %+v err=%v", got, err)
	}
	if patchCount != 1 || patchedSnap.TimerState == nil || patchedSnap.TimerState.Rev != 2 || patchedSnap.TimerState.ElapsedMs != 99000 {
		t.Fatalf("expected Rev=2 timer pushed to Gist, patchCount=%d patched=%+v", patchCount, patchedSnap.TimerState)
	}
}
