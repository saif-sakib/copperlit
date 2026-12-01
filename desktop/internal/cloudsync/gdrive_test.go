package cloudsync

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/secrets"
)

func TestResolveGoogleCredentials(t *testing.T) {
	prevID, prevSec := DefaultGoogleClientID, DefaultGoogleClientSecret
	defer func() {
		DefaultGoogleClientID, DefaultGoogleClientSecret = prevID, prevSec
	}()
	DefaultGoogleClientID = "builtin-id"
	DefaultGoogleClientSecret = "builtin-sec"

	if id, sec := ResolveGoogleCredentials("", "", "", ""); id != "builtin-id" || sec != "builtin-sec" {
		t.Fatalf("expected builtin creds, got id=%q sec=%q", id, sec)
	}
	if id, sec := ResolveGoogleCredentials("", "", "saved-id", "saved-sec"); id != "saved-id" || sec != "saved-sec" {
		t.Fatalf("expected saved creds, got id=%q sec=%q", id, sec)
	}
	if id, sec := ResolveGoogleCredentials("saved-id", "", "saved-id", "saved-sec"); id != "saved-id" || sec != "saved-sec" {
		t.Fatalf("expected matching saved secret reused, got id=%q sec=%q", id, sec)
	}
	if id, sec := ResolveGoogleCredentials("new-id", "", "saved-id", "saved-sec"); id != "new-id" || sec != "" {
		t.Fatalf("new client ID must not inherit old secret, got id=%q sec=%q", id, sec)
	}
}

func TestGoogleDriveConnectAndSyncRoundTrip(t *testing.T) {
	const driveFileID = "drive_file_001"
	const wantEmail = "learner@example.com"

	var mu sync.Mutex
	fileExists := false
	storedContent := []byte{}
	storedMD5 := ""
	activeAccess := "access_1"
	refreshCount := 0
	var lastChallenge string

	updateChecksum := func() {
		sum := md5.Sum(storedContent)
		storedMD5 = hex.EncodeToString(sum[:])
	}

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/token":
			body, _ := io.ReadAll(r.Body)
			q, _ := url.ParseQuery(string(body))
			grant := q.Get("grant_type")
			w.Header().Set("Content-Type", "application/json")
			switch grant {
			case "authorization_code":
				if q.Get("code") != "code_ok" || q.Get("code_verifier") == "" || lastChallenge == "" {
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token":  activeAccess,
					"refresh_token": "refresh_1",
					"expires_in":    3600,
				})
			case "refresh_token":
				mu.Lock()
				refreshCount++
				activeAccess = "access_2"
				mu.Unlock()
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token": "access_2",
					"expires_in":   3600,
				})
			default:
				w.WriteHeader(http.StatusBadRequest)
			}

		case r.Method == http.MethodGet && r.URL.Path == "/drive/v3/about":
			if r.Header.Get("Authorization") != "Bearer "+activeAccess {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"user": map[string]any{"emailAddress": wantEmail},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/drive/v3/files":
			if r.Header.Get("Authorization") != "Bearer "+activeAccess {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			mu.Lock()
			exists := fileExists
			csum := storedMD5
			mu.Unlock()
			files := []map[string]any{}
			if exists {
				files = append(files, map[string]any{
					"id":          driveFileID,
					"name":        DriveSyncFilename,
					"md5Checksum": csum,
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"files": files})

		case r.Method == http.MethodPost && r.URL.Path == "/upload/drive/v3/files":
			if r.Header.Get("Authorization") != "Bearer "+activeAccess {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil {
				t.Fatalf("bad content-type: %v", err)
			}
			mr := multipart.NewReader(r.Body, params["boundary"])
			part1, err := mr.NextPart()
			if err != nil {
				t.Fatalf("missing meta part: %v", err)
			}
			metaRaw, _ := io.ReadAll(part1)
			var meta struct {
				Name    string   `json:"name"`
				Parents []string `json:"parents"`
			}
			_ = json.Unmarshal(metaRaw, &meta)
			if meta.Name != DriveSyncFilename || len(meta.Parents) != 1 || meta.Parents[0] != "appDataFolder" {
				t.Fatalf("unexpected Drive create metadata: %+v", meta)
			}
			part2, err := mr.NextPart()
			if err != nil {
				t.Fatalf("missing media part: %v", err)
			}
			mediaRaw, _ := io.ReadAll(part2)
			mu.Lock()
			storedContent = mediaRaw
			fileExists = true
			updateChecksum()
			csum := storedMD5
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":          driveFileID,
				"md5Checksum": csum,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/drive/v3/files/"+driveFileID:
			mu.Lock()
			expectedAuth := "Bearer " + activeAccess
			exists := fileExists
			contentCopy := append([]byte(nil), storedContent...)
			csum := storedMD5
			mu.Unlock()
			if r.Header.Get("Authorization") != expectedAuth {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if r.URL.Query().Get("alt") == "media" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(contentCopy)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":          driveFileID,
				"md5Checksum": csum,
				"trashed":     false,
			})

		case r.Method == http.MethodPatch && r.URL.Path == "/upload/drive/v3/files/"+driveFileID:
			mu.Lock()
			expectedAuth := "Bearer " + activeAccess
			mu.Unlock()
			if r.Header.Get("Authorization") != expectedAuth {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			mediaRaw, _ := io.ReadAll(r.Body)
			mu.Lock()
			storedContent = mediaRaw
			updateChecksum()
			csum := storedMD5
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":          driveFileID,
				"md5Checksum": csum,
			})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	newClient := func() *GoogleDriveClient {
		return &GoogleDriveClient{
			AuthURL:       srv.URL + "/auth",
			TokenURL:      srv.URL + "/token",
			APIBaseURL:    srv.URL + "/drive/v3",
			UploadBaseURL: srv.URL + "/upload/drive/v3",
			HTTPClient:    srv.Client(),
		}
	}

	simulateBrowser := func(authURL string) {
		u, err := url.Parse(authURL)
		if err != nil {
			t.Errorf("parse authURL: %v", err)
			return
		}
		q := u.Query()
		lastChallenge = q.Get("code_challenge")
		if q.Get("scope") != GoogleDriveScope || q.Get("code_challenge_method") != "S256" {
			t.Errorf("unexpected OAuth query params: %v", q)
		}
		cbURL := q.Get("redirect_uri") + "?code=code_ok&state=" + url.QueryEscape(q.Get("state"))
		go func() {
			resp, gErr := http.Get(cbURL)
			if gErr == nil {
				_ = resp.Body.Close()
			}
		}()
	}

	// Device A
	dir1 := t.TempDir()
	store1, err := db.Open(dir1)
	if err != nil {
		t.Fatal(err)
	}
	defer store1.Close()

	topic, err := store1.CreateStudyTopic("Distributed Systems", "Engineering", "#38bdf8")
	if err != nil {
		t.Fatal(err)
	}
	_, err = store1.AddStudySession(model.StudySession{
		ClientID:  "devA-s1",
		Kind:      model.TimerKindTopic,
		RefKey:    topic.ID,
		Title:     topic.Name,
		Category:  topic.Category,
		Color:     topic.Color,
		StudyDate: "2026-12-01",
		Minutes:   45,
	})
	if err != nil {
		t.Fatal(err)
	}

	var tok1 secrets.GoogleDriveToken
	svc1 := NewDriveServiceForTest(store1, dir1, newClient(), &tok1)
	ctx := context.Background()
	st1, err := svc1.ConnectGoogleDrive(ctx, "test-client-id", "test-secret", simulateBrowser)
	if err != nil {
		t.Fatalf("ConnectGoogleDrive device 1: %v", err)
	}
	if !st1.Connected || st1.Provider != model.CloudProviderGoogleDrive || st1.AccountEmail != wantEmail || st1.DriveFileID != driveFileID {
		t.Fatalf("unexpected Drive status: %+v", st1)
	}

	// Device B connects to the same Google Drive appDataFolder file
	dir2 := t.TempDir()
	store2, err := db.Open(dir2)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()

	var tok2 secrets.GoogleDriveToken
	svc2 := NewDriveServiceForTest(store2, dir2, newClient(), &tok2)
	if _, err := svc2.ConnectGoogleDrive(ctx, "test-client-id", "test-secret", simulateBrowser); err != nil {
		t.Fatalf("ConnectGoogleDrive device 2: %v", err)
	}
	sessions2, err := store2.ListStudySessions()
	if err != nil || len(sessions2) != 1 || sessions2[0].Minutes != 45 {
		t.Fatalf("device 2 did not pull device 1 session: %+v, err=%v", sessions2, err)
	}

	// Device B adds a second session and pushes
	_, err = store2.AddStudySession(model.StudySession{
		ClientID:  "devB-s1",
		Kind:      model.TimerKindTopic,
		RefKey:    topic.ID,
		Title:     topic.Name,
		Category:  topic.Category,
		Color:     topic.Color,
		StudyDate: "2026-12-01",
		Minutes:   20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := svc2.SyncNow(ctx); err != nil || !res.PushedChanges {
		t.Fatalf("device 2 push failed: %+v, err=%v", res, err)
	}

	// Device A expires its token -> SyncPoll auto-refreshes via RefreshToken and pulls devB-s1
	tok1.AccessToken = "stale_access"
	tok1.Expiry = time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	resPoll, err := svc1.SyncPoll(ctx)
	if err != nil || resPoll.PulledSessions != 1 || refreshCount == 0 {
		t.Fatalf("expected SyncPoll refresh + pull 1 session, got %+v, refresh=%d, err=%v", resPoll, refreshCount, err)
	}

	// Immediate follow-up poll with matching md5Checksum returns NotModified=true
	resIdle, err := svc1.SyncPoll(ctx)
	if err != nil || !resIdle.NotModified {
		t.Fatalf("expected NotModified=true on idle poll, got %+v, err=%v", resIdle, err)
	}

	// Server invalidates activeAccess (401 on request) while local Expiry thinks it's still fresh -> retries after refresh
	tok1.Expiry = time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	tok1.AccessToken = "revoked_token"
	if resRetry, err := svc1.SyncNow(ctx); err != nil || !strings.Contains(resRetry.Summary, "Up to date") {
		t.Fatalf("expected 401 refresh retry to succeed, got %+v, err=%v", resRetry, err)
	}

	// Disconnect clears Drive token and status
	stOff, err := svc1.Disconnect()
	if err != nil || stOff.Connected || stOff.Enabled || stOff.Provider != "" {
		t.Fatalf("unexpected status after Disconnect: %+v, err=%v", stOff, err)
	}
}

func TestGoogleDriveNoPingPongOnDifferentCreatedAt(t *testing.T) {
	dirA := t.TempDir()
	storeA, err := db.Open(dirA)
	if err != nil {
		t.Fatal(err)
	}
	defer storeA.Close()

	dirB := t.TempDir()
	storeB, err := db.Open(dirB)
	if err != nil {
		t.Fatal(err)
	}
	defer storeB.Close()

	// Simulate starter topics created 1 day apart on two independent devices.
	if err := storeA.UpsertStudyTopic(model.StudyTopic{
		ID:        "topic:backend",
		Name:      "Backend Study",
		Category:  "Engineering",
		Color:     "#38bdf8",
		CreatedAt: "2026-11-30T08:00:00Z",
		UpdatedAt: "2026-11-30T08:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := storeB.UpsertStudyTopic(model.StudyTopic{
		ID:        "topic:backend",
		Name:      "Backend Study",
		Category:  "Engineering",
		Color:     "#38bdf8",
		CreatedAt: "2026-12-01T08:00:00Z",
		UpdatedAt: "2026-12-01T08:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var cloudRaw []byte
	md5Of := func(b []byte) string {
		sum := md5.Sum(b)
		return hex.EncodeToString(sum[:])
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/drive/v3/files/f1":
			mu.Lock()
			data := append([]byte(nil), cloudRaw...)
			mu.Unlock()
			if r.URL.Query().Get("alt") == "media" {
				_, _ = w.Write(data)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "f1", "md5Checksum": md5Of(data)})
		case r.Method == http.MethodPatch && r.URL.Path == "/upload/drive/v3/files/f1":
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			cloudRaw = body
			csum := md5Of(cloudRaw)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "f1", "md5Checksum": csum})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	makeSvc := func(st *db.Store, dir string, tok *secrets.GoogleDriveToken) *Service {
		cli := &GoogleDriveClient{
			APIBaseURL:    srv.URL + "/drive/v3",
			UploadBaseURL: srv.URL + "/upload/drive/v3",
			HTTPClient:    srv.Client(),
		}
		cfg := model.DefaultSettings()
		cfg.CloudSyncEnabled = true
		cfg.CloudProvider = model.CloudProviderGoogleDrive
		cfg.CloudDriveFileID = "f1"
		_, _ = st.SaveSettingsPreserveTimestamp(cfg, "")
		return NewDriveServiceForTest(st, dir, cli, tok)
	}

	tokA := secrets.GoogleDriveToken{AccessToken: "ok", RefreshToken: "r", Expiry: time.Now().UTC().Add(time.Hour).Format(time.RFC3339)}
	tokB := secrets.GoogleDriveToken{AccessToken: "ok", RefreshToken: "r", Expiry: time.Now().UTC().Add(time.Hour).Format(time.RFC3339)}
	svcA := makeSvc(storeA, dirA, &tokA)
	svcB := makeSvc(storeB, dirB, &tokB)

	ctx := context.Background()
	if _, err := svcA.SyncNow(ctx); err != nil {
		t.Fatalf("svcA initial SyncNow: %v", err)
	}
	if _, err := svcB.SyncNow(ctx); err != nil {
		t.Fatalf("svcB initial SyncNow: %v", err)
	}
	// After A syncs once to pull B's newer UpdatedAt (while keeping earliest CreatedAt), both A and B must converge with zero further pushes.
	if _, err := svcA.SyncNow(ctx); err != nil {
		t.Fatalf("svcA converge SyncNow: %v", err)
	}
	resA, err := svcA.SyncNow(ctx)
	if err != nil || resA.PushedChanges || !strings.Contains(resA.Summary, "Up to date") {
		t.Fatalf("expected svcA Up to date with no ping-pong push, got %+v, err=%v", resA, err)
	}
	resB, err := svcB.SyncNow(ctx)
	if err != nil || resB.PushedChanges || !strings.Contains(resB.Summary, "Up to date") {
		t.Fatalf("expected svcB Up to date with no ping-pong push, got %+v, err=%v", resB, err)
	}
}
