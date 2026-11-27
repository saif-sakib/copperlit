package sync

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/codeforces"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/secrets"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/vjudge"
)

type Service struct {
	store *db.Store
	cf    *codeforces.Client
	vj    *vjudge.Client
	mu    sync.Mutex
}

func NewService(store *db.Store, cf *codeforces.Client, vj *vjudge.Client) *Service {
	return &Service{store: store, cf: cf, vj: vj}
}

type acEntry struct {
	contestID int
	ts        int64
}

func (s *Service) SyncNow(emit func(stage, message string)) (model.SyncResult, error) {
	if !s.mu.TryLock() {
		return model.SyncResult{}, errors.New("a sync is already running")
	}
	defer s.mu.Unlock()

	if emit == nil {
		emit = func(string, string) {}
	}

	cfg, err := s.store.GetSettings()
	if err != nil {
		return model.SyncResult{}, err
	}
	if strings.TrimSpace(cfg.Handle) == "" {
		return model.SyncResult{}, errors.New("set your Codeforces handle in Settings first")
	}

	fromTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.Local)
	if parsed, err := time.ParseInLocation("2006-01-02", cfg.TrackFrom, time.Local); err == nil {
		fromTime = parsed
	}
	fromSeconds := fromTime.Unix()

	emit("contests", "Fetching Codeforces contests…")
	contests, err := s.cf.GetContests()
	if err != nil {
		return model.SyncResult{}, err
	}
	time.Sleep(350 * time.Millisecond)

	emit("problemset", "Fetching Codeforces problemset…")
	problemset, err := s.cf.GetProblemset()
	if err != nil {
		return model.SyncResult{}, err
	}
	time.Sleep(350 * time.Millisecond)

	emit("submissions", fmt.Sprintf("Fetching submissions for %s…", cfg.Handle))
	subs, err := s.cf.GetUserSubmissions(cfg.Handle)
	if err != nil {
		return model.SyncResult{}, err
	}

	contestByID := make(map[int]codeforces.Contest, len(contests))
	for _, c := range contests {
		contestByID[c.ID] = c
	}

	problemByKey := make(map[string]codeforces.Problem, len(problemset))
	for _, p := range problemset {
		if p.ContestID > 0 && p.Index != "" {
			key := strconv.Itoa(p.ContestID) + "#" + strings.ToUpper(p.Index)
			problemByKey[key] = p
		}
	}

	acAt := make(map[string]int64)
	acByName := make(map[string][]acEntry)
	attempted := make(map[string]bool)
	for _, sub := range subs {
		if sub.Problem.ContestID <= 0 || sub.Problem.Index == "" {
			continue
		}
		key := strconv.Itoa(sub.Problem.ContestID) + "#" + strings.ToUpper(sub.Problem.Index)
		attempted[key] = true
		if sub.Verdict == "OK" {
			if prev, ok := acAt[key]; !ok || sub.CreationTimeSeconds < prev {
				acAt[key] = sub.CreationTimeSeconds
			}
			if normName := strings.ToLower(strings.TrimSpace(sub.Problem.Name)); normName != "" {
				acByName[normName] = append(acByName[normName], acEntry{
					contestID: sub.Problem.ContestID,
					ts:        sub.CreationTimeSeconds,
				})
			}
		}
	}

	existingList, err := s.store.ListProblems()
	if err != nil {
		return model.SyncResult{}, err
	}
	existing := make(map[string]model.Problem, len(existingList))
	for _, p := range existingList {
		existing[p.Key] = p
	}

	indices := make([]string, 0)
	for _, idx := range model.SplitList(cfg.Indices) {
		indices = append(indices, strings.ToUpper(idx))
	}
	include := model.SplitList(cfg.IncludeContests)
	exclude := model.SplitList(cfg.ExcludeContests)

	// 1. Append new problems from matching finished contests
	targets := make([]codeforces.Contest, 0)
	for _, c := range contests {
		if c.Phase == "FINISHED" && c.StartTimeSeconds >= fromSeconds && codeforces.ContestMatches(c.Name, include, exclude) {
			targets = append(targets, c)
		}
	}
	sort.Slice(targets, func(i, j int) bool {
		return targets[i].StartTimeSeconds < targets[j].StartTimeSeconds
	})

	newRows := make([]model.Problem, 0)
	for _, c := range targets {
		cDate := time.Unix(c.StartTimeSeconds, 0).In(time.Local).Format("2006-01-02")
		for _, idx := range indices {
			key := strconv.Itoa(c.ID) + "#" + idx
			if _, ok := acAt[key]; ok {
				continue
			}
			if _, ok := existing[key]; ok {
				continue
			}
			p, ok := problemByKey[key]
			if !ok {
				continue
			}
			row := buildProblem(c.ID, idx, p, c.Name, cDate, "Codeforces")
			existing[key] = row
			newRows = append(newRows, row)
		}
	}
	addedCount, err := s.store.InsertProblemsIgnore(newRows)
	if err != nil {
		return model.SyncResult{}, err
	}

	// 2. Import unsolved attempts from Codeforces
	triedCount := 0
	if cfg.ImportTried {
		triedRows := make([]model.Problem, 0)
		for key := range attempted {
			if _, ok := acAt[key]; ok {
				continue
			}
			if _, ok := existing[key]; ok {
				continue
			}
			p, ok := problemByKey[key]
			if !ok || p.Rating <= 0 || p.Rating < cfg.TriedMinRating {
				continue
			}
			c, hasC := contestByID[p.ContestID]
			cName := fmt.Sprintf("Contest %d", p.ContestID)
			cDate := ""
			if hasC {
				cName = c.Name
				cDate = time.Unix(c.StartTimeSeconds, 0).In(time.Local).Format("2006-01-02")
			}
			row := buildProblem(p.ContestID, strings.ToUpper(p.Index), p, cName, cDate, "Attempted")
			existing[key] = row
			triedRows = append(triedRows, row)
		}
		triedCount, err = s.store.InsertProblemsIgnore(triedRows)
		if err != nil {
			return model.SyncResult{}, err
		}
	}

	// 3. Import unsolved attempts from Vjudge (non-fatal)
	warnings := make([]string, 0)
	vjCount := 0
	vjChecked := false
	var vjSolved map[string]bool
	if cfg.ImportVjudge {
		emit("vjudge", "Checking Vjudge submission history…")
		vjUser, _ := s.store.GetMeta("vjudge_user")
		vjPass, passErr := secrets.LoadVjudgePassword(s.store.DataDir(), vjUser)
		if vjUser == "" || passErr != nil {
			warnings = append(warnings, "Vjudge skipped (no account connected)")
		} else {
			solvedMap, vjTried, vjErr := s.vj.FetchAttempts(vjUser, vjPass)
			if vjErr != nil {
				warnings = append(warnings, "Vjudge skipped ("+vjErr.Error()+")")
			} else {
				vjChecked = true
				vjSolved = solvedMap
				vjRows := make([]model.Problem, 0)
				for key := range vjTried {
					if vjSolved[key] {
						continue
					}
					if _, ok := acAt[key]; ok {
						continue
					}
					if _, ok := existing[key]; ok {
						continue
					}
					p, ok := problemByKey[key]
					if !ok {
						continue
					}
					c, hasC := contestByID[p.ContestID]
					cName := fmt.Sprintf("Contest %d", p.ContestID)
					cDate := ""
					if hasC {
						cName = c.Name
						cDate = time.Unix(c.StartTimeSeconds, 0).In(time.Local).Format("2006-01-02")
					}
					row := buildProblem(p.ContestID, strings.ToUpper(p.Index), p, cName, cDate, "Vjudge")
					existing[key] = row
					vjRows = append(vjRows, row)
				}
				vjCount, err = s.store.InsertProblemsIgnore(vjRows)
				if err != nil {
					return model.SyncResult{}, err
				}
			}
		}
	}

	// 4. Refresh missing or updated metadata on existing rows
	emit("updating", "Updating tracker & planning schedule…")
	allProblems, err := s.store.ListProblems()
	if err != nil {
		return model.SyncResult{}, err
	}
	patches := make([]db.MetadataPatch, 0)
	for _, row := range allProblems {
		p, ok := problemByKey[row.Key]
		if !ok {
			continue
		}
		c, hasC := contestByID[row.ContestID]
		touched := false
		name := row.Name
		rating := row.Rating
		cName := row.ContestName
		cDate := row.ContestDate
		tags := row.Tags

		if (name == "" || strings.HasPrefix(name, "Problem ")) && p.Name != "" {
			name = p.Name
			touched = true
		}
		if p.Rating > 0 && rating != p.Rating {
			rating = p.Rating
			touched = true
		}
		if len(p.Tags) > 0 && !equalStringSlices(tags, p.Tags) {
			tags = p.Tags
			touched = true
		}
		if hasC && !strings.Contains(cName, c.Name) {
			cName = c.Name
			touched = true
		}
		if hasC && cDate == "" && c.StartTimeSeconds > 0 {
			cDate = time.Unix(c.StartTimeSeconds, 0).In(time.Local).Format("2006-01-02")
			touched = true
		}
		if touched {
			patches = append(patches, db.MetadataPatch{
				Key:         row.Key,
				Name:        name,
				Rating:      rating,
				ContestName: cName,
				ContestDate: cDate,
				Tags:        tags,
			})
		}
	}
	refreshedCount, err := s.store.BulkUpdateMetadata(patches)
	if err != nil {
		return model.SyncResult{}, err
	}

	// 5. Two-way status reconciliation: mark Solved if AC on CF/Vjudge,
	//    or revert falsely-Solved rows back to Todo if not solved on CF/Vjudge.
	autoSolvedCount := 0
	revertedCount := 0
	if cfg.AutoSolve {
		solvedMap := make(map[string]string)
		revertKeys := make([]string, 0)
		for _, row := range allProblems {
			cfTS, solvedCF := lookupCFAC(row, acAt, acByName)
			solvedVJ := vjChecked && vjSolved[row.Key]

			if solvedCF {
				if row.Status != model.StatusSolved || row.SolvedAt == "" {
					solvedMap[row.Key] = time.Unix(cfTS, 0).In(time.Local).Format(time.RFC3339)
				}
			} else if solvedVJ {
				if row.Status != model.StatusSolved {
					solvedMap[row.Key] = time.Now().Format(time.RFC3339)
				}
			} else if row.Status == model.StatusSolved {
				// Avoid false reverts for Vjudge-sourced rows if Vjudge check failed/was unavailable.
				if cfg.ImportVjudge && !vjChecked && row.Source == "Vjudge" {
					continue
				}
				revertKeys = append(revertKeys, row.Key)
			}
		}
		autoSolvedCount, err = s.store.BulkMarkSolved(solvedMap)
		if err != nil {
			return model.SyncResult{}, err
		}
		revertedCount, err = s.store.BulkRevertToTodo(revertKeys)
		if err != nil {
			return model.SyncResult{}, err
		}
	}

	// 6. Plan deadlines (includes newly reverted Todo rows)
	allProblems, err = s.store.ListProblems()
	if err != nil {
		return model.SyncResult{}, err
	}
	seed, _ := s.store.GetMeta("shuffle_seed")
	replanAll := cfg.PlanMode == model.PlanModeReplanAll
	plannedMap := planner.PlanDeadlines(allProblems, cfg, seed, replanAll, time.Now())
	if err := s.store.BulkUpdateDeadlines(plannedMap); err != nil {
		return model.SyncResult{}, err
	}

	parts := make([]string, 0)
	if addedCount > 0 {
		parts = append(parts, fmt.Sprintf("%d new", addedCount))
	}
	if triedCount > 0 {
		parts = append(parts, fmt.Sprintf("%d unsolved attempts", triedCount))
	}
	if vjCount > 0 {
		parts = append(parts, fmt.Sprintf("%d from Vjudge", vjCount))
	}
	if refreshedCount > 0 {
		parts = append(parts, fmt.Sprintf("%d rows refreshed", refreshedCount))
	}
	if autoSolvedCount > 0 {
		parts = append(parts, fmt.Sprintf("%d auto-solved", autoSolvedCount))
	}
	if revertedCount > 0 {
		parts = append(parts, fmt.Sprintf("%d marked todo", revertedCount))
	}
	if len(plannedMap) > 0 {
		parts = append(parts, fmt.Sprintf("%d scheduled", len(plannedMap)))
	}
	parts = append(parts, warnings...)

	summary := "Everything already up to date"
	if len(parts) > 0 {
		summary = strings.Join(parts, " · ")
	}
	nowStr := time.Now().Format(time.RFC3339)
	_ = s.store.SetMeta("last_sync_at", nowStr)
	_ = s.store.SetMeta("last_sync_summary", summary)

	return model.SyncResult{
		Added:      addedCount,
		Tried:      triedCount,
		Vjudge:     vjCount,
		Refreshed:  refreshedCount,
		AutoSolved: autoSolvedCount,
		Reverted:   revertedCount,
		Scheduled:  len(plannedMap),
		Warnings:   warnings,
		Summary:    summary,
		LastSyncAt: nowStr,
	}, nil
}

func lookupCFAC(row model.Problem, acAt map[string]int64, acByName map[string][]acEntry) (int64, bool) {
	if ts, ok := acAt[row.Key]; ok {
		return ts, true
	}
	if normName := strings.ToLower(strings.TrimSpace(row.Name)); normName != "" {
		var bestTS int64
		found := false
		for _, e := range acByName[normName] {
			diff := e.contestID - row.ContestID
			if diff < 0 {
				diff = -diff
			}
			if diff <= 2 && (!found || e.ts < bestTS) {
				bestTS = e.ts
				found = true
			}
		}
		if found {
			return bestTS, true
		}
	}
	return 0, false
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func buildProblem(cid int, idx string, p codeforces.Problem, contestName, contestDate, source string) model.Problem {
	tags := p.Tags
	if tags == nil {
		tags = []string{}
	}
	idx = strings.ToUpper(idx)
	return model.Problem{
		Key:         strconv.Itoa(cid) + "#" + idx,
		ContestID:   cid,
		Index:       idx,
		Name:        p.Name,
		Rating:      p.Rating,
		ContestName: contestName,
		ContestDate: contestDate,
		Status:      model.StatusTodo,
		Source:      source,
		Tags:        tags,
		ProblemURL:  model.CFProblemURL(cid, idx),
		ContestURL:  model.CFContestURL(cid),
	}
}
