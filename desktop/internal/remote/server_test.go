package remote

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

type fakeBackend struct {
	snap       model.TimerSnapshot
	toggled    int
	pushedSess int
}

func (f *fakeBackend) RemoteState() (StatePayload, error) {
	return StatePayload{
		LiveState: f.RemoteLiveState(),
		Stats: model.DashboardStats{
			StudiedTodayMin: 45,
			GoalStudyMin:    120,
		},
		StudyTopics: []model.StudyTopic{
			{ID: "topic:backend", Name: "Backend Study", Category: "Engineering", Color: "#38bdf8"},
		},
		Problems:    []model.Problem{},
		ServerNowMs: 1700000000000,
	}, nil
}

func (f *fakeBackend) TimerToggle() (model.TimerSnapshot, error) {
	f.toggled++
	f.snap.Running = !f.snap.Running
	return f.snap, nil
}
func (f *fakeBackend) TimerReset() model.TimerSnapshot { return f.snap }
func (f *fakeBackend) TimerSetMode(mode string) model.TimerSnapshot {
	f.snap.Mode = mode
	return f.snap
}
func (f *fakeBackend) TimerSetLimit(limitMin int) model.TimerSnapshot {
	f.snap.LimitMin = limitMin
	return f.snap
}
func (f *fakeBackend) TimerSelect(key string) (model.TimerSnapshot, error) {
	f.snap.Kind = model.TimerKindProblem
	f.snap.Key = key
	return f.snap, nil
}
func (f *fakeBackend) TimerSelectTopic(topicID string) (model.TimerSnapshot, error) {
	f.snap.Kind = model.TimerKindTopic
	f.snap.Key = topicID
	return f.snap, nil
}
func (f *fakeBackend) TimerSaveCurrent(markSolved bool) (model.TimerSaveResult, error) {
	return model.TimerSaveResult{Kind: f.snap.Kind, MinutesSaved: 25, Title: f.snap.ProblemName}, nil
}
func (f *fakeBackend) CreateStudyTopic(name, category, color string) (model.StudyTopic, error) {
	return model.StudyTopic{ID: "topic:new", Name: name, Category: category, Color: color}, nil
}
func (f *fakeBackend) LogRemoteStudySession(sess model.StudySession) (model.StudySession, error) {
	sess.ID = 1
	return sess, nil
}
func (f *fakeBackend) RemoteLiveState() LiveState {
	return LiveState{TimerSnapshot: f.snap, DataVersion: "test-version"}
}
func (f *fakeBackend) GetRoutineDay(date string) (model.RoutineDay, error) {
	return model.RoutineDay{Date: date, Items: []model.RoutineItem{}}, nil
}
func (f *fakeBackend) SetRoutineCheckIn(id, date, action string) error      { return nil }
func (f *fakeBackend) SetRoutineMinimumDay(date string, enabled bool) error { return nil }
func (f *fakeBackend) StartRoutineFocus(kind, key string, minutes int) (model.TimerSnapshot, error) {
	return model.TimerSnapshot{Kind: kind, Key: key, LimitMin: minutes, Running: true}, nil
}
func (f *fakeBackend) PushOfflineBatch(batch OfflinePushBatch) (OfflinePushResult, error) {
	f.pushedSess += len(batch.Sessions)
	st, err := f.RemoteState()
	return OfflinePushResult{
		AppliedTopics:   len(batch.Topics),
		AppliedSessions: len(batch.Sessions),
		AppliedProblems: len(batch.ProblemStatuses),
		DeletedSessions: len(batch.DeletedSessionClientIDs),
		State:           st,
	}, err
}
func (f *fakeBackend) MergeRemoteSnapshot(snap model.SyncSnapshot) (SnapshotSyncResponse, error) {
	return SnapshotSyncResponse{
		Snapshot: snap,
		Result: model.CloudSyncResult{
			PulledSessions: len(snap.StudySessions),
			Summary:        "merged",
		},
		ServerNowMs: 1700000000000,
	}, nil
}
func (f *fakeBackend) SyncNow() (model.SyncResult, error) {
	return model.SyncResult{Summary: "All good"}, nil
}

func TestRemoteServerAuthAndLifecycle(t *testing.T) {
	fb := &fakeBackend{
		snap: model.TimerSnapshot{
			Kind:        model.TimerKindTopic,
			Key:         "topic:backend",
			ProblemName: "Backend Study",
			Mode:        "up",
			LimitMin:    30,
		},
	}
	srv := NewServer(fb, []byte("fakepng"))
	tok := GenerateToken()
	if len(tok) != 12 {
		t.Fatalf("expected 12-char token, got %q", tok)
	}
	if err := srv.Start(0, tok); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Stop()

	st := srv.Status()
	if !st.Running || st.Port <= 0 || !strings.HasPrefix(st.QRDataURL, "data:image/png;base64,") {
		t.Fatalf("unexpected status: %+v", st)
	}
	localBase := strings.Replace(st.URL, st.URL[len("http://"):strings.LastIndex(st.URL, ":")], "127.0.0.1", 1)

	// Missing token -> 401
	resp, err := http.Get(localBase + "/api/state")
	if err != nil {
		t.Fatalf("GET unauth: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	// Wrong token -> 401
	req, _ := http.NewRequest(http.MethodGet, localBase+"/api/state", nil)
	req.Header.Set("X-Copperlit-Token", "WRONGGGGGGGG")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET wrong token: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong token, got %d", resp.StatusCode)
	}

	// Previously paired phones can still send the legacy header.
	req, _ = http.NewRequest(http.MethodGet, localBase+"/api/state", nil)
	req.Header.Set("X-Upsolve-Token", tok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET valid state: %v", err)
	}
	var payload StatePayload
	err = json.NewDecoder(resp.Body).Decode(&payload)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || payload.Stats.StudiedTodayMin != 45 {
		t.Fatalf("unexpected GET state: code=%d err=%v payload=%+v", resp.StatusCode, err, payload)
	}

	// Toggle timer via POST
	req, _ = http.NewRequest(http.MethodPost, localBase+"/api/timer/toggle", nil)
	req.Header.Set("X-Copperlit-Token", tok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST toggle: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || fb.toggled != 1 || !fb.snap.Running {
		t.Fatalf("expected toggle count 1 and running=true, code=%d toggled=%d", resp.StatusCode, fb.toggled)
	}

	// Select problem & log session
	req, _ = http.NewRequest(http.MethodPost, localBase+"/api/timer/select", bytes.NewBufferString(`{"kind":"problem","key":"2042#C"}`))
	req.Header.Set("X-Copperlit-Token", tok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK || fb.snap.Key != "2042#C" {
		t.Fatalf("POST select failed: err=%v code=%d key=%q", err, resp.StatusCode, fb.snap.Key)
	}
	_ = resp.Body.Close()

	// Offline batch push
	pushBody := `{"sessions":[{"clientId":"offline-1","kind":"topic","refKey":"topic:backend","title":"Backend Study","studyDate":"2026-11-27","minutes":25}]}`
	req, _ = http.NewRequest(http.MethodPost, localBase+"/api/sync/push", bytes.NewBufferString(pushBody))
	req.Header.Set("X-Copperlit-Token", tok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK || fb.pushedSess != 1 {
		t.Fatalf("POST /api/sync/push failed: err=%v code=%d pushed=%d", err, resp.StatusCode, fb.pushedSess)
	}
	_ = resp.Body.Close()

	// Full snapshot LAN sync (unauthorized rejected, authorized returns SnapshotSyncResponse)
	snapBody := `{"schemaVersion":1,"updatedAt":"2026-12-01T10:00:00Z","updatedBy":"android-1","problems":[],"studyTopics":[],"studySessions":[{"clientId":"lan-2","kind":"topic","refKey":"topic:backend","title":"Backend Study","studyDate":"2026-12-01","minutes":30}]}`
	resp, err = http.Post(localBase+"/api/sync/snapshot", "application/json", bytes.NewBufferString(snapBody))
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated snapshot sync, got err=%v resp=%v", err, resp)
	}
	_ = resp.Body.Close()

	req, _ = http.NewRequest(http.MethodPost, localBase+"/api/sync/snapshot", bytes.NewBufferString(snapBody))
	req.Header.Set("X-Copperlit-Token", tok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/sync/snapshot failed: err=%v code=%v", err, resp)
	}
	var snapResp SnapshotSyncResponse
	if err := json.NewDecoder(resp.Body).Decode(&snapResp); err != nil {
		t.Fatalf("decode SnapshotSyncResponse: %v", err)
	}
	_ = resp.Body.Close()
	if snapResp.Result.PulledSessions != 1 || len(snapResp.Snapshot.StudySessions) != 1 || snapResp.ServerNowMs != 1700000000000 {
		t.Fatalf("unexpected SnapshotSyncResponse: %+v", snapResp)
	}

	// PWA shell assets and service worker script served without auth
	for _, path := range []string{"/", "/app.css", "/sync.js", "/app.js", "/sw.js"} {
		resp, err = http.Get(localBase + path)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s failed: err=%v code=%v", path, err, resp)
		}
		_ = resp.Body.Close()
	}

	resp, err = http.Get(localBase + "/manifest.webmanifest")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
		StartURL  string `json:"start_url"`
		Scope     string `json:"scope"`
	}
	err = json.NewDecoder(resp.Body).Decode(&manifest)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK ||
		manifest.Name != "Copperlit" || manifest.ShortName != "Copperlit" ||
		manifest.StartURL != "./" || manifest.Scope != "./" {
		t.Fatalf("unexpected phone manifest: status=%d manifest=%+v error=%v", resp.StatusCode, manifest, err)
	}

	srv.Stop()
	if srv.Status().Running {
		t.Fatal("expected Running=false after Stop()")
	}
}
