package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/codeforces"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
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
	workspace, err := a.loadWorkspace(cfg.PlanOrder)
	if err != nil {
		return model.Bootstrap{}, err
	}

	a.timerMu.Lock()
	if a.timerEngine.State().Key == "" {
		a.selectTimerFromWorkspace(workspace)
	}
	a.timerMu.Unlock()

	vjUser, _ := a.store.GetMeta("vjudge_user")
	lastAt, _ := a.store.GetMeta("last_sync_at")
	lastSum, _ := a.store.GetMeta("last_sync_summary")

	return model.Bootstrap{
		AppVersion:      model.AppVersion,
		Settings:        cfg,
		Workspace:       workspace,
		TimerSnapshot:   a.GetTimerSnapshot(),
		Vjudge:          model.VjudgeStatus{Connected: vjUser != "", Username: vjUser},
		LastSyncAt:      lastAt,
		LastSyncSummary: lastSum,
	}, nil
}

func (a *App) GetWorkspace() (model.Workspace, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return model.Workspace{}, err
	}
	return a.loadWorkspace(cfg.PlanOrder)
}

func (a *App) loadWorkspace(order string) (model.Workspace, error) {
	problems, err := a.store.ListProblems()
	if err != nil {
		return model.Workspace{}, err
	}
	topics, err := a.store.ListStudyTopics()
	if err != nil {
		return model.Workspace{}, err
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, model.SortPriority, order, seed)
	return model.Workspace{Problems: problems, StudyTopics: topics}, nil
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
	if !a.cfSyncInFlight.CompareAndSwap(false, true) {
		return model.SyncResult{}, fmt.Errorf("a sync is already running")
	}
	defer a.cfSyncInFlight.Store(false)
	res, err := a.syncer.SyncNow(func(stage, message string) {
		a.emitUI("sync:progress", model.SyncProgress{Stage: stage, Message: message})
	})
	if err == nil {
		a.finishCodeforcesSync(res)
		a.scheduleCloudSync()
	}
	if err != nil {
		a.emitUI("sync:error", err.Error())
	} else {
		a.emitUI("sync:completed", res)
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
	count, err := a.store.ScheduleDeadlines(cfg, seed, planner.ScheduleAll, time.Now())
	if err != nil {
		return 0, err
	}
	a.emitDataRefresh()
	a.scheduleCloudSync()
	return count, nil
}

func (a *App) UpdateProblemStatus(key, status string) (model.Problem, error) {
	prev, prevErr := a.store.GetProblem(key)
	p, err := a.store.SetProblemStatus(key, status)
	if err == nil {
		a.timerEngine.UpdateProblemMeta(p.Key, p.Name, p.Rating)
		a.refreshTray(false)
		a.emitDataRefresh()
		a.scheduleCloudSync()
		if prevErr == nil && prev.Status != model.StatusSolved && p.Status == model.StatusSolved {
			a.celebrateSolved([]model.SolvedProblemSummary{problemSummary(p)}, 0, "manual")
		}
	}
	return p, err
}

func (a *App) UpdateProblemDetails(key, notes, deadline string, timeMinutes int, status string) (model.Problem, error) {
	prev, prevErr := a.store.GetProblem(key)
	p, err := a.store.UpdateProblemDetails(key, notes, deadline, timeMinutes, status)
	if err == nil {
		a.timerEngine.UpdateProblemMeta(p.Key, p.Name, p.Rating)
		a.refreshTray(false)
		a.emitDataRefresh()
		a.scheduleCloudSync()
		if prevErr == nil && prev.Status != model.StatusSolved && p.Status == model.StatusSolved {
			a.celebrateSolved([]model.SolvedProblemSummary{problemSummary(p)}, 0, "manual")
		}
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

	problem := model.Problem{
		Key: key, ContestID: cid, Index: idx,
		Name: fmt.Sprintf("Problem %d%s", cid, idx), ContestName: fmt.Sprintf("Contest %d", cid),
		Deadline: time.Now().AddDate(0, 0, 1).Format("2006-01-02"), Status: model.StatusTodo, Source: "Manual",
	}
	if err := a.store.AddManualProblem(problem); err != nil {
		return model.Problem{}, err
	}
	created, err := a.store.GetProblem(key)
	if err != nil {
		return model.Problem{}, err
	}
	a.ensureDefaultTimerSelection()
	a.emitTimerSnapshot()
	a.emitDataRefresh()
	a.scheduleCloudSync()
	go a.enrichManualProblem(created)
	return created, nil
}

func (a *App) enrichManualProblem(problem model.Problem) {
	patch := db.MetadataPatch{
		Key: problem.Key, Name: problem.Name, Rating: problem.Rating,
		ContestName: problem.ContestName, ContestDate: problem.ContestDate, Tags: problem.Tags,
	}
	changed := false
	if catalog, err := a.cf.GetProblemset(); err == nil {
		for _, p := range catalog {
			if p.ContestID == problem.ContestID && strings.EqualFold(p.Index, problem.Index) {
				patch.Name, patch.Rating, patch.Tags = p.Name, p.Rating, p.Tags
				changed = true
				break
			}
		}
	}
	if !a.isQuitting() {
		if catalog, err := a.cf.GetContests(); err == nil {
			for _, c := range catalog {
				if c.ID == problem.ContestID {
					patch.ContestName = c.Name
					if c.StartTimeSeconds > 0 {
						patch.ContestDate = time.Unix(c.StartTimeSeconds, 0).In(time.Local).Format("2006-01-02")
					}
					changed = true
					break
				}
			}
		}
	}
	if changed && !a.isQuitting() {
		if count, err := a.store.BulkUpdateMetadata([]db.MetadataPatch{patch}); err == nil && count > 0 {
			a.timerEngine.UpdateProblemMeta(patch.Key, patch.Name, patch.Rating)
			a.emitTimerSnapshot()
			a.emitDataRefresh()
			a.scheduleCloudSync()
		}
	}
}

func (a *App) DeleteProblem(key string) error {
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	if err := a.store.DeleteProblem(key); err != nil {
		return err
	}
	st := a.timerEngine.State()
	if st.Kind != model.TimerKindTopic && st.Key == key {
		a.timerEngine.Reset()
		_ = a.timerEngine.Select("", "", 0)
		a.selectDefaultTimer()
		a.touchAndSaveTimerState()
		a.emitTimerSnapshot()
	}
	a.emitDataRefresh()
	a.scheduleCloudSync()
	return nil
}

func (a *App) GetSettings() (model.Settings, error) {
	return a.store.GetSettings()
}

func (a *App) SaveSettings(cfg model.Settings) (model.Settings, error) {
	prev, err := a.store.GetSettings()
	if err != nil {
		return model.Settings{}, err
	}
	cfg.CloudSyncEnabled, cfg.CloudGistID, cfg.CloudPWAURL = prev.CloudSyncEnabled, prev.CloudGistID, prev.CloudPWAURL
	cfg.RemoteEnabled, cfg.RemotePort = prev.RemoteEnabled, prev.RemotePort
	saved, err := a.store.SaveSettings(cfg)
	if err == nil {
		a.setMinimizeToTray(saved.MinimizeToTray)
		if saved.PlanOrder != prev.PlanOrder || saved.GoalDay != prev.GoalDay ||
			saved.GoalWeek != prev.GoalWeek || saved.GoalStudyMin != prev.GoalStudyMin {
			a.emitDataRefresh()
		}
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
	dialog, err := a.applyWindow(WindowCommand{Kind: windowSaveFile, Save: runtime.SaveDialogOptions{
		Title:           "Export Copperlit Backup (JSON)",
		DefaultFilename: "copperlit-backup-" + time.Now().Format("2006-01-02") + ".json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON Files", Pattern: "*.json"}},
	}})
	path := dialog.Path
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
	dialog, err := a.applyWindow(WindowCommand{Kind: windowOpenFile, Open: runtime.OpenDialogOptions{
		Title:   "Import Copperlit Backup (JSON)",
		Filters: []runtime.FileFilter{{DisplayName: "JSON Files", Pattern: "*.json"}},
	}})
	path := dialog.Path
	if err != nil || path == "" {
		return model.ImportResult{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return model.ImportResult{}, err
	}
	res, err := export.ImportJSON(a.store, data)
	if res.SettingsRestored {
		if cfg, cfgErr := a.store.GetSettings(); cfgErr == nil {
			a.setMinimizeToTray(cfg.MinimizeToTray)
			a.emitUI("settings:changed", cfg)
		}
	}
	if res.Imported > 0 || res.SettingsRestored {
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
		a.emitDataRefresh()
		a.scheduleCloudSync()
	}
	return res, err
}

func (a *App) ExportProblemsCSV() (string, error) {
	dialog, err := a.applyWindow(WindowCommand{Kind: windowSaveFile, Save: runtime.SaveDialogOptions{
		Title:           "Export Problems (CSV)",
		DefaultFilename: "copperlit-" + time.Now().Format("2006-01-02") + ".csv",
		Filters:         []runtime.FileFilter{{DisplayName: "CSV Files", Pattern: "*.csv"}},
	}})
	path := dialog.Path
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

func (a *App) ImportProblemsCSV() (model.ImportResult, error) {
	dialog, err := a.applyWindow(WindowCommand{Kind: windowOpenFile, Open: runtime.OpenDialogOptions{
		Title:   "Import Problems (CSV)",
		Filters: []runtime.FileFilter{{DisplayName: "CSV Files", Pattern: "*.csv"}},
	}})
	path := dialog.Path
	if err != nil || path == "" {
		return model.ImportResult{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return model.ImportResult{}, err
	}
	res, err := export.ImportProblemsCSV(a.store, data, time.Now())
	if err == nil && res.Imported > 0 {
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
		a.emitDataRefresh()
		a.scheduleCloudSync()
	}
	return res, err
}
