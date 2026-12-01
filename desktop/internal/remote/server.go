package remote

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/skip2/go-qrcode"
)

//go:embed pwa/*
var pwaFS embed.FS

type OfflineProblemStatus struct {
	Key       string `json:"key"`
	Status    string `json:"status"`
	SolvedAt  string `json:"solvedAt,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

type OfflinePushBatch struct {
	Topics                  []model.StudyTopic     `json:"topics,omitempty"`
	Sessions                []model.StudySession   `json:"sessions,omitempty"`
	ProblemStatuses         []OfflineProblemStatus `json:"problemStatuses,omitempty"`
	DeletedSessionClientIDs []string               `json:"deletedSessionClientIds,omitempty"`
}

type OfflinePushResult struct {
	AppliedTopics   int          `json:"appliedTopics"`
	AppliedSessions int          `json:"appliedSessions"`
	AppliedProblems int          `json:"appliedProblems"`
	DeletedSessions int          `json:"deletedSessions"`
	State           StatePayload `json:"state"`
}

type SnapshotSyncResponse struct {
	Snapshot    model.SyncSnapshot    `json:"snapshot"`
	Result      model.CloudSyncResult `json:"result"`
	ServerNowMs int64                 `json:"serverNowMs"`
}

type LiveState struct {
	TimerState      *model.TimerState   `json:"timerState"`
	TimerSnapshot   model.TimerSnapshot `json:"timerSnapshot"`
	DataVersion     string              `json:"dataVersion"`
	RoutineRevision uint64              `json:"routineRevision"`
}

type StatePayload struct {
	LiveState
	Stats             model.DashboardStats `json:"stats"`
	StudyTopics       []model.StudyTopic   `json:"studyTopics"`
	Problems          []model.Problem      `json:"problems"`
	SessionTombstones []model.Tombstone    `json:"sessionTombstones,omitempty"`
	PlanOrder         string               `json:"planOrder"`
	ShuffleSeed       string               `json:"shuffleSeed"`
	LastSyncAt        string               `json:"lastSyncAt"`
	LastSyncSummary   string               `json:"lastSyncSummary"`
	ServerNowMs       int64                `json:"serverNowMs"`
}

type Backend interface {
	RemoteState() (StatePayload, error)
	RemoteLiveState() LiveState
	GetRoutineDay(date string) (model.RoutineDay, error)
	SetRoutineCheckIn(id, date, action string) error
	SetRoutineMinimumDay(date string, enabled bool) error
	StartRoutineFocus(kind, key string, minutes int) (model.TimerSnapshot, error)
	TimerToggle() (model.TimerSnapshot, error)
	TimerReset() model.TimerSnapshot
	TimerSetMode(mode string) model.TimerSnapshot
	TimerSetLimit(limitMin int) model.TimerSnapshot
	TimerSelect(key string) (model.TimerSnapshot, error)
	TimerSelectTopic(topicID string) (model.TimerSnapshot, error)
	TimerSaveCurrent(markSolved bool) (model.TimerSaveResult, error)
	CreateStudyTopic(name, category, color string) (model.StudyTopic, error)
	LogRemoteStudySession(model.StudySession) (model.StudySession, error)
	PushOfflineBatch(batch OfflinePushBatch) (OfflinePushResult, error)
	MergeRemoteSnapshot(snap model.SyncSnapshot) (SnapshotSyncResponse, error)
	SyncNow() (model.SyncResult, error)
}

type Server struct {
	backend Backend
	iconPNG []byte

	mu          sync.Mutex
	running     bool
	port        int
	token       string
	lastErr     string
	srv         *http.Server
	lastPairURL string
	cachedQR    string
}

func NewServer(backend Backend, iconPNG []byte) *Server {
	return &Server{
		backend: backend,
		iconPNG: iconPNG,
	}
}

func GenerateToken() string {
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	buf := make([]byte, 12)
	rnd := make([]byte, 12)
	if _, err := rand.Read(rnd); err != nil {
		now := time.Now().UnixNano()
		for i := range buf {
			buf[i] = alphabet[(int(now>>(uint(i)*3)) & 31)]
		}
		return string(buf)
	}
	for i, b := range rnd {
		buf[i] = alphabet[b&31]
	}
	return string(buf)
}

func (s *Server) SetToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token != "" && token != s.token {
		s.token = token
		s.lastPairURL = ""
		s.cachedQR = ""
	}
}

func (s *Server) Start(port int, token string) error {
	if token == "" {
		token = GenerateToken()
	}

	s.mu.Lock()
	if s.running && s.port == port && port != 0 {
		if token != s.token {
			s.token = token
			s.lastPairURL = ""
			s.cachedQR = ""
		}
		s.lastErr = ""
		s.mu.Unlock()
		return nil
	}
	oldSrv := s.srv
	s.srv = nil
	s.running = false
	s.token = token
	s.lastPairURL = ""
	s.cachedQR = ""
	s.mu.Unlock()

	if oldSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = oldSrv.Shutdown(ctx)
		cancel()
		_ = oldSrv.Close()
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		s.mu.Lock()
		s.port = port
		s.lastErr = err.Error()
		s.mu.Unlock()
		return err
	}

	actualPort := port
	if addr, ok := ln.Addr().(*net.TCPAddr); ok {
		actualPort = addr.Port
	}

	httpSrv := &http.Server{
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	s.mu.Lock()
	s.srv = httpSrv
	s.port = actualPort
	s.running = true
	s.lastErr = ""
	s.mu.Unlock()

	go func() {
		err := httpSrv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.mu.Lock()
			if s.srv == httpSrv {
				s.running = false
				s.lastErr = err.Error()
			}
			s.mu.Unlock()
		}
	}()

	return nil
}

func (s *Server) Stop() {
	s.mu.Lock()
	srv := s.srv
	s.srv = nil
	s.running = false
	s.lastErr = ""
	s.mu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
		_ = srv.Close()
	}
}

func (s *Server) Status() model.RemoteStatus {
	s.mu.Lock()
	running := s.running
	port := s.port
	token := s.token
	lastErr := s.lastErr
	cachedPair := s.lastPairURL
	cachedQR := s.cachedQR
	s.mu.Unlock()

	if port <= 0 {
		port = 18421
	}

	primary, alts := detectLANIPs()
	baseURL := fmt.Sprintf("http://%s:%d", primary, port)
	var pairURL string
	if token != "" {
		pairURL = fmt.Sprintf("%s/?token=%s", baseURL, token)
	} else {
		pairURL = baseURL
	}

	altURLs := make([]string, 0, len(alts))
	for _, ip := range alts {
		if token != "" {
			altURLs = append(altURLs, fmt.Sprintf("http://%s:%d/?token=%s", ip, port, token))
		} else {
			altURLs = append(altURLs, fmt.Sprintf("http://%s:%d", ip, port))
		}
	}

	qr := ""
	if running && pairURL != "" {
		if cachedPair == pairURL && cachedQR != "" {
			qr = cachedQR
		} else {
			qr = renderQRDataURL(pairURL)
			s.mu.Lock()
			if s.running && s.token == token {
				s.lastPairURL = pairURL
				s.cachedQR = qr
			}
			s.mu.Unlock()
		}
	}

	fwActive, fwName, fwHint, fwCmd := detectFirewall(port)

	return model.RemoteStatus{
		Running:        running,
		Port:           port,
		Token:          token,
		URL:            baseURL,
		PairURL:        pairURL,
		AltURLs:        altURLs,
		QRDataURL:      qr,
		LastError:      lastErr,
		FirewallActive: fwActive,
		FirewallName:   fwName,
		FirewallHint:   fwHint,
		FirewallCmd:    fwCmd,
	}
}

func renderQRDataURL(content string) string {
	pngBytes, err := qrcode.Encode(content, qrcode.Medium, 240)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.servePWAFile("pwa/index.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /index.html", s.servePWAFile("pwa/index.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /app.css", s.servePWAFile("pwa/app.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /sync.js", s.servePWAFile("pwa/sync.js", "application/javascript; charset=utf-8"))
	mux.HandleFunc("GET /app.js", s.servePWAFile("pwa/app.js", "application/javascript; charset=utf-8"))
	mux.HandleFunc("GET /sw.js", s.servePWAFile("pwa/sw.js", "application/javascript; charset=utf-8"))
	mux.HandleFunc("GET /manifest.webmanifest", s.servePWAFile("pwa/manifest.webmanifest", "application/manifest+json; charset=utf-8"))
	mux.HandleFunc("GET /icon-192.png", s.servePWAFile("pwa/icon-192.png", "image/png"))
	mux.HandleFunc("GET /icon-512.png", s.servePWAFile("pwa/icon-512.png", "image/png"))
	mux.HandleFunc("GET /icon.png", s.handleIcon)

	mux.HandleFunc("GET /api/state", s.requireAuth(s.handleGetState))
	mux.HandleFunc("GET /api/live", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.backend.RemoteLiveState())
	}))
	mux.HandleFunc("GET /api/routine", s.requireAuth(s.handleGetRoutine))
	mux.HandleFunc("POST /api/routine/check-in", s.requireAuth(s.handleRoutineCheckIn))
	mux.HandleFunc("POST /api/routine/minimum", s.requireAuth(s.handleRoutineMinimum))
	mux.HandleFunc("POST /api/routine/focus", s.requireAuth(s.handleRoutineFocus))
	mux.HandleFunc("POST /api/timer/toggle", s.requireAuth(s.handleTimerToggle))
	mux.HandleFunc("POST /api/timer/reset", s.requireAuth(s.handleTimerReset))
	mux.HandleFunc("POST /api/timer/save", s.requireAuth(s.handleTimerSave))
	mux.HandleFunc("POST /api/timer/mode", s.requireAuth(s.handleTimerMode))
	mux.HandleFunc("POST /api/timer/limit", s.requireAuth(s.handleTimerLimit))
	mux.HandleFunc("POST /api/timer/select", s.requireAuth(s.handleTimerSelect))
	mux.HandleFunc("POST /api/topics", s.requireAuth(s.handleCreateTopic))
	mux.HandleFunc("POST /api/sessions", s.requireAuth(s.handleLogSession))
	mux.HandleFunc("POST /api/sync/push", s.requireAuth(s.handleSyncPush))
	mux.HandleFunc("POST /api/sync/snapshot", s.requireAuth(s.handleSyncSnapshot))
	mux.HandleFunc("POST /api/sync", s.requireAuth(s.handleSync))
	return mux
}

func (s *Server) currentToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		expected := s.currentToken()
		provided := strings.TrimSpace(r.Header.Get("X-Copperlit-Token"))
		if provided == "" {
			provided = strings.TrimSpace(r.Header.Get("X-Upsolve-Token"))
		}
		if provided == "" {
			provided = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		if expected == "" || len(provided) != len(expected) ||
			subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized: invalid or missing pairing token")
			return
		}
		next(w, r)
	}
}

func (s *Server) servePWAFile(file, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := pwaFS.ReadFile(file)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
}

func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	if len(s.iconPNG) == 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(s.iconPNG)
}

func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	st, err := s.backend.RemoteState()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleTimerToggle(w http.ResponseWriter, r *http.Request) {
	snap, err := s.backend.TimerToggle()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleTimerReset(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.backend.TimerReset())
}

func (s *Server) handleTimerSave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MarkSolved bool `json:"markSolved"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	}
	res, err := s.backend.TimerSaveCurrent(body.MarkSolved)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTimerMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	writeJSON(w, http.StatusOK, s.backend.TimerSetMode(body.Mode))
}

func (s *Server) handleTimerLimit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LimitMin int `json:"limitMin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	writeJSON(w, http.StatusOK, s.backend.TimerSetLimit(body.LimitMin))
}

func (s *Server) handleTimerSelect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind string `json:"kind"`
		Key  string `json:"key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	var snap model.TimerSnapshot
	var err error
	if body.Kind == model.TimerKindTopic {
		snap, err = s.backend.TimerSelectTopic(body.Key)
	} else {
		snap, err = s.backend.TimerSelect(body.Key)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleCreateTopic(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Category string `json:"category"`
		Color    string `json:"color"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	t, err := s.backend.CreateStudyTopic(body.Name, body.Category, body.Color)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleLogSession(w http.ResponseWriter, r *http.Request) {
	var session model.StudySession
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&session); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	session.ID = 0
	session.CreatedAt = ""
	sess, err := s.backend.LogRemoteStudySession(session)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleSyncPush(w http.ResponseWriter, r *http.Request) {
	var batch OfflinePushBatch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&batch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON push batch")
		return
	}
	res, err := s.backend.PushOfflineBatch(batch)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSyncSnapshot(w http.ResponseWriter, r *http.Request) {
	var snap model.SyncSnapshot
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&snap); err != nil {
		writeError(w, http.StatusBadRequest, "invalid sync snapshot JSON")
		return
	}
	res, err := s.backend.MergeRemoteSnapshot(snap)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	res, err := s.backend.SyncNow()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

type scoredIP struct {
	ip    string
	score int
}

func detectLANIPs() (string, []string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1", []string{}
	}

	var candidates []scoredIP
	for _, iface := range ifaces {
		if (iface.Flags&net.FlagUp) == 0 || (iface.Flags&net.FlagLoopback) != 0 {
			continue
		}
		ifName := strings.ToLower(iface.Name)
		isVirtual := strings.HasPrefix(ifName, "docker") ||
			strings.HasPrefix(ifName, "br-") ||
			strings.HasPrefix(ifName, "veth") ||
			strings.HasPrefix(ifName, "virbr") ||
			strings.HasPrefix(ifName, "vmnet")

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() {
				continue
			}
			score := 2
			if isVirtual {
				score = 1
			} else if isTailscaleCGNAT(v4) {
				score = 3
			} else if isRFC1918(v4) {
				score = 4
				if v4[0] == 192 && v4[1] == 168 {
					score = 5
				}
			}
			candidates = append(candidates, scoredIP{ip: v4.String(), score: score})
		}
	}

	if len(candidates) == 0 {
		return "127.0.0.1", []string{}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].ip < candidates[j].ip
	})

	primary := candidates[0].ip
	seen := map[string]bool{primary: true}
	alts := make([]string, 0)
	for _, c := range candidates[1:] {
		if !seen[c.ip] {
			seen[c.ip] = true
			alts = append(alts, c.ip)
		}
	}
	return primary, alts
}

func isRFC1918(ip net.IP) bool {
	if ip[0] == 10 {
		return true
	}
	if ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31 {
		return true
	}
	if ip[0] == 192 && ip[1] == 168 {
		return true
	}
	return false
}

func isTailscaleCGNAT(ip net.IP) bool {
	return ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127
}
