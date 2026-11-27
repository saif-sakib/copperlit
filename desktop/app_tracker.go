package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/codeforces"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/export"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/secrets"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/stats"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) GetBootstrap() (model.Bootstrap, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return model.Bootstrap{}, err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return model.Bootstrap{}, err
	}
	topics, err := a.store.ListStudyTopics()
	if err != nil {
		return model.Bootstrap{}, err
	}
	sessions, err := a.store.ListStudySessions()
	if err != nil {
		return model.Bootstrap{}, err
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, model.SortPriority, cfg.PlanOrder, seed)
	now := a.syncedNow()
	st := stats.Compute(problems, sessions, topics, cfg, seed, now)

	a.ensureDefaultTimerSelection()
	snap := a.timerEngine.Snapshot(now)
	tState := a.timerEngine.State()
	var tStatePtr *model.TimerState
	if tState.Key != "" {
		tStatePtr = &tState
	}

	vjUser, _ := a.store.GetMeta("vjudge_user")
	lastAt, _ := a.store.GetMeta("last_sync_at")
	lastSum, _ := a.store.GetMeta("last_sync_summary")

	return model.Bootstrap{
		AppVersion:      model.AppVersion,
		Settings:        cfg,
		Problems:        problems,
		StudyTopics:     topics,
		Stats:           st,
		TimerState:      tStatePtr,
		TimerSnapshot:   snap,
		Vjudge:          model.VjudgeStatus{Connected: vjUser != "", Username: vjUser},
		CloudSync:       a.cloudSync.Status(),
		LastSyncAt:      lastAt,
		LastSyncSummary: lastSum,
	}, nil
}

func (a *App) ListProblems(sortBy string) ([]model.Problem, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return nil, err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return nil, err
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, sortBy, cfg.PlanOrder, seed)
	return problems, nil
}

func (a *App) GetDashboardStats() (model.DashboardStats, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return model.DashboardStats{}, err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return model.DashboardStats{}, err
	}
	topics, err := a.store.ListStudyTopics()
	if err != nil {
		return model.DashboardStats{}, err
	}
	sessions, err := a.store.ListStudySessions()
	if err != nil {
		return model.DashboardStats{}, err
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	return stats.Compute(problems, sessions, topics, cfg, seed, time.Now()), nil
}

func (a *App) SyncNow() (model.SyncResult, error) {
	res, err := a.syncer.SyncNow(func(stage, message string) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "sync:progress", model.SyncProgress{Stage: stage, Message: message})
		}
	})
	if err == nil {
		a.syncCloudAfterCFSync(&res)
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
	}
	return res, err
}

func (a *App) Replan(order string, reshuffle bool) (int, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return 0, err
	}
	if order != "" {
		cfg.PlanOrder = order
		cfg, err = a.store.SaveSettings(cfg)
		if err != nil {
			return 0, err
		}
	}
	if reshuffle {
		newSeed := strconv.FormatInt(time.Now().UnixNano(), 36)
		if err := a.store.SetMeta("shuffle_seed", newSeed); err != nil {
			return 0, err
		}
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	problems, err := a.store.ListProblems()
	if err != nil {
		return 0, err
	}
	updates := planner.PlanDeadlines(problems, cfg, seed, true, time.Now())
	if err := a.store.BulkUpdateDeadlines(updates); err != nil {
		return 0, err
	}
	a.scheduleCloudSync()
	return len(updates), nil
}

func (a *App) UpdateProblemStatus(key, status string) (model.Problem, error) {
	p, err := a.store.SetProblemStatus(key, status)
	if err == nil {
		a.timerEngine.UpdateProblemMeta(p.Key, p.Name, p.Rating)
		a.refreshTray(false)
		a.scheduleCloudSync()
	}
	return p, err
}

func (a *App) UpdateProblemDetails(key, notes, deadline string, timeMinutes int, status string) (model.Problem, error) {
	prev, prevErr := a.store.GetProblem(key)
	p, err := a.store.UpdateProblemDetails(key, notes, deadline, timeMinutes, status)
	if err == nil {
		if prevErr == nil && p.TimeMinutes > prev.TimeMinutes {
			delta := p.TimeMinutes - prev.TimeMinutes
			_, _ = a.store.AddStudySession(model.StudySession{
				Kind:      model.TimerKindProblem,
				RefKey:    p.Key,
				Title:     p.Name,
				Category:  "Codeforces",
				Color:     "#f59e0b",
				StudyDate: time.Now().In(time.Local).Format("2006-01-02"),
				Minutes:   delta,
				Notes:     "Problem time update",
			})
		}
		a.timerEngine.UpdateProblemMeta(p.Key, p.Name, p.Rating)
		a.refreshTray(false)
		a.scheduleCloudSync()
	}
	return p, err
}

func (a *App) AddManualProblem(input string) (model.Problem, error) {
	cid, idx, ok := codeforces.ParseProblemInput(input)
	if !ok {
		return model.Problem{}, fmt.Errorf("enter a Codeforces URL or problem key like 2042C or 2042#C")
	}
	key := fmt.Sprintf("%d#%s", cid, idx)
	if existing, err := a.store.GetProblem(key); err == nil {
		return existing, nil
	}

	name := fmt.Sprintf("Problem %d%s", cid, idx)
	rating := 0
	contestName := fmt.Sprintf("Contest %d", cid)
	contestDate := ""
	tags := []string{}

	if pset, err := a.cf.GetProblemset(); err == nil {
		for _, p := range pset {
			if p.ContestID == cid && strings.EqualFold(p.Index, idx) {
				name = p.Name
				rating = p.Rating
				if p.Tags != nil {
					tags = p.Tags
				}
				break
			}
		}
	}
	if contests, err := a.cf.GetContests(); err == nil {
		for _, c := range contests {
			if c.ID == cid {
				contestName = c.Name
				if c.StartTimeSeconds > 0 {
					contestDate = time.Unix(c.StartTimeSeconds, 0).In(time.Local).Format("2006-01-02")
				}
				break
			}
		}
	}

	p := model.Problem{
		Key:         key,
		ContestID:   cid,
		Index:       idx,
		Name:        name,
		Rating:      rating,
		ContestName: contestName,
		ContestDate: contestDate,
		Deadline:    time.Now().AddDate(0, 0, 1).Format("2006-01-02"),
		Status:      model.StatusTodo,
		Source:      "Manual",
		Tags:        tags,
	}
	if err := a.store.UpsertProblem(p); err != nil {
		return model.Problem{}, err
	}
	created, err := a.store.GetProblem(key)
	if err == nil {
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
		a.scheduleCloudSync()
	}
	return created, err
}

func (a *App) DeleteProblem(key string) error {
	if err := a.store.DeleteProblem(key); err != nil {
		return err
	}
	st := a.timerEngine.State()
	if st.Kind != model.TimerKindTopic && st.Key == key {
		a.timerEngine.Reset()
		_ = a.timerEngine.Select("", "", 0)
		_ = a.store.ClearTimerState()
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
	}
	a.scheduleCloudSync()
	return nil
}

func (a *App) GetSettings() (model.Settings, error) {
	return a.store.GetSettings()
}

func (a *App) SaveSettings(cfg model.Settings) (model.Settings, error) {
	if prev, err := a.store.GetSettings(); err == nil {
		cfg.CloudSyncEnabled = prev.CloudSyncEnabled
		cfg.CloudGistID = prev.CloudGistID
		cfg.CloudPWAURL = prev.CloudPWAURL
		cfg.RemoteEnabled = prev.RemoteEnabled
		cfg.RemotePort = prev.RemotePort
	}
	saved, err := a.store.SaveSettings(cfg)
	if err == nil {
		a.scheduleCloudSync()
	}
	return saved, err
}

func (a *App) ConnectVjudge(username, password string) (model.VjudgeStatus, error) {
	user := strings.TrimSpace(username)
	if user == "" || password == "" {
		return model.VjudgeStatus{}, fmt.Errorf("both username and password are required")
	}
	if _, err := a.vj.Login(user, password); err != nil {
		return model.VjudgeStatus{}, err
	}
	if err := secrets.SaveVjudgePassword(a.store.DataDir(), user, password); err != nil {
		return model.VjudgeStatus{}, err
	}
	if err := a.store.SetMeta("vjudge_user", user); err != nil {
		return model.VjudgeStatus{}, err
	}
	return model.VjudgeStatus{Connected: true, Username: user}, nil
}

func (a *App) DisconnectVjudge() error {
	user, _ := a.store.GetMeta("vjudge_user")
	secrets.DeleteVjudgePassword(a.store.DataDir(), user)
	return a.store.DeleteMeta("vjudge_user")
}

func (a *App) ExportBackupJSON() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("window not ready")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Export Upsolve Tracker Backup (JSON)",
		DefaultFilename: "upsolve-tracker-backup-" + time.Now().Format("2006-01-02") + ".json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON Files", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := export.ExportJSON(a.store)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (a *App) ImportBackupJSON() (model.ImportResult, error) {
	if a.ctx == nil {
		return model.ImportResult{}, fmt.Errorf("window not ready")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Import Upsolve Tracker Backup (JSON)",
		Filters: []runtime.FileFilter{{DisplayName: "JSON Files", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return model.ImportResult{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return model.ImportResult{}, err
	}
	res, err := export.ImportJSON(a.store, data)
	if err == nil && res.Imported > 0 {
		a.emitDataRefresh()
		a.scheduleCloudSync()
	}
	return res, err
}

func (a *App) ExportProblemsCSV() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("window not ready")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Export Problems (CSV)",
		DefaultFilename: "upsolve-tracker-" + time.Now().Format("2006-01-02") + ".csv",
		Filters:         []runtime.FileFilter{{DisplayName: "CSV Files", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return "", err
	}
	cfg, _ := a.store.GetSettings()
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, model.SortPriority, cfg.PlanOrder, seed)
	data, err := export.ExportCSV(problems)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func (a *App) ImportSheetsCSV() (model.ImportResult, error) {
	if a.ctx == nil {
		return model.ImportResult{}, fmt.Errorf("window not ready")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Import Google Sheets Upsolve Tracker CSV",
		Filters: []runtime.FileFilter{{DisplayName: "CSV Files", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return model.ImportResult{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return model.ImportResult{}, err
	}
	res, err := export.ImportSheetsCSV(a.store, data, time.Now())
	if err == nil && res.Imported > 0 {
		a.emitDataRefresh()
		a.scheduleCloudSync()
	}
	return res, err
}
