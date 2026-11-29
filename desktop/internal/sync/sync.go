package sync

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/codeforces"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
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

	emit("problemset", "Fetching Codeforces problemset…")
	problemset, err := s.cf.GetProblemset()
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

	siblings := siblingContests(contestByID)
	acAt := make(map[string]int64)
	acByName := make(map[string][]acEntry)
	attempted := make(map[string]bool)
	pendingVerdict := make(map[string]bool)
	emit("submissions", fmt.Sprintf("Fetching submissions for %s…", cfg.Handle))
	complete, err := s.cf.VisitUserSubmissions(cfg.Handle, func(sub codeforces.Submission) {
		if sub.Problem.ContestID <= 0 || sub.Problem.Index == "" {
			return
		}
		key := strconv.Itoa(sub.Problem.ContestID) + "#" + strings.ToUpper(sub.Problem.Index)
		if cfg.ImportTried {
			attempted[key] = true
		}
		if sub.Verdict == "" || sub.Verdict == "TESTING" {
			pendingVerdict[key] = true
		}
		if sub.Verdict != "OK" {
			return
		}
		if prev, ok := acAt[key]; !ok || sub.CreationTimeSeconds < prev {
			acAt[key] = sub.CreationTimeSeconds
		}
		if _, paired := siblings[sub.Problem.ContestID]; paired {
			if name := strings.ToLower(strings.TrimSpace(sub.Problem.Name)); name != "" {
				acByName[name] = append(acByName[name], acEntry{contestID: sub.Problem.ContestID, ts: sub.CreationTimeSeconds})
			}
		}
	})
	if err != nil {
		return model.SyncResult{}, err
	}

	warnings := make([]string, 0)
	if !complete {
		warnings = append(warnings, "Codeforces history limit reached; existing solves were preserved")
	}
	var vjSolved, vjTried map[string]bool
	vjComplete := false
	if cfg.ImportVjudge {
		emit("vjudge", "Checking Vjudge submission history…")
		vjUser, _ := s.store.GetMeta("vjudge_user")
		vjPass, passErr := secrets.LoadVjudgePassword(s.store.DataDir(), vjUser)
		if vjUser == "" || passErr != nil || s.vj == nil {
			warnings = append(warnings, "Vjudge skipped (no account connected)")
		} else {
			var err error
			vjSolved, vjTried, vjComplete, err = s.vj.FetchAttempts(vjUser, vjPass)
			if err != nil {
				warnings = append(warnings, "Vjudge skipped ("+err.Error()+")")
			} else if !vjComplete {
				warnings = append(warnings, "Vjudge history limit reached; existing solves were preserved")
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
			if vjSolved[key] {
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
			if _, solved := lookupCFAC(row, acAt, acByName, siblings); solved {
				continue
			}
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
			if vjSolved[key] {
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
			row := buildProblem(p.ContestID, p.Index, p, cName, cDate, "Attempted")
			if _, solved := lookupCFAC(row, acAt, acByName, siblings); solved {
				continue
			}
			existing[key] = row
			triedRows = append(triedRows, row)
		}
		triedCount, err = s.store.InsertProblemsIgnore(triedRows)
		if err != nil {
			return model.SyncResult{}, err
		}
	}

	// 3. Import unsolved attempts from Vjudge.
	vjRows := make([]model.Problem, 0)
	for key := range vjTried {
		if vjSolved[key] {
			continue
		}
		if _, ok := existing[key]; ok {
			continue
		}
		p, ok := problemByKey[key]
		if !ok {
			continue
		}
		c := contestByID[p.ContestID]
		cName := c.Name
		if cName == "" {
			cName = fmt.Sprintf("Contest %d", p.ContestID)
		}
		cDate := ""
		if c.StartTimeSeconds > 0 {
			cDate = time.Unix(c.StartTimeSeconds, 0).In(time.Local).Format("2006-01-02")
		}
		row := buildProblem(p.ContestID, p.Index, p, cName, cDate, "Vjudge")
		if _, solved := lookupCFAC(row, acAt, acByName, siblings); solved {
			continue
		}
		vjRows = append(vjRows, row)
	}
	vjCount, err := s.store.InsertProblemsIgnore(vjRows)
	if err != nil {
		return model.SyncResult{}, err
	}

	// 4. Refresh missing or updated metadata on existing rows
	emit("updating", "Updating tracker & planning schedule…")
	allProblems, err := s.store.ListProblems()
	if err != nil {
		return model.SyncResult{}, err
	}
	patches := make([]db.MetadataPatch, 0)
	for i, row := range allProblems {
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

		if name != p.Name && (name == "" || strings.HasPrefix(name, "Problem ")) && p.Name != "" {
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
			allProblems[i].Name = name
			allProblems[i].Rating = rating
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
	var solvedMap map[string]string
	var revertKeys []string
	newlySolved := make([]model.SolvedProblemSummary, 0)
	if cfg.AutoSolve {
		solvedMap = make(map[string]string)
		for _, row := range allProblems {
			cfTS, solvedCF := lookupCFAC(row, acAt, acByName, siblings)
			solvedVJ := vjSolved[row.Key]

			if solvedCF {
				if row.Status != model.StatusSolved || row.SolvedAt == "" {
					solvedAt := time.Unix(cfTS, 0).In(time.Local).Format(time.RFC3339)
					solvedMap[row.Key] = solvedAt
					if row.Status != model.StatusSolved {
						newlySolved = append(newlySolved, model.SolvedProblemSummary{
							Key:         row.Key,
							Name:        row.Name,
							Rating:      row.Rating,
							TimeMinutes: row.TimeMinutes,
							SolvedAt:    solvedAt,
						})
					}
				}
			} else if solvedVJ {
				if row.Status != model.StatusSolved {
					solvedAt := time.Now().Format(time.RFC3339)
					solvedMap[row.Key] = solvedAt
					newlySolved = append(newlySolved, model.SolvedProblemSummary{
						Key:         row.Key,
						Name:        row.Name,
						Rating:      row.Rating,
						TimeMinutes: row.TimeMinutes,
						SolvedAt:    solvedAt,
					})
				}
			} else if row.Status == model.StatusSolved && complete && !pendingVerdict[row.Key] {
				if (cfg.ImportVjudge || row.Source == "Vjudge") && !vjComplete {
					continue
				}
				revertKeys = append(revertKeys, row.Key)
			}
		}
	}
	sort.Slice(newlySolved, func(i, j int) bool {
		if newlySolved[i].Rating != newlySolved[j].Rating {
			return newlySolved[i].Rating > newlySolved[j].Rating
		}
		return newlySolved[i].Key < newlySolved[j].Key
	})

	// 6. Commit the status corrections and plan together.
	seed, _ := s.store.GetMeta("shuffle_seed")
	scheduledCount, err := s.store.ReconcileSyncedProblems(solvedMap, revertKeys, cfg, seed, time.Now())
	if err != nil {
		return model.SyncResult{}, err
	}
	autoSolvedCount, revertedCount := len(solvedMap), len(revertKeys)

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
	if scheduledCount > 0 {
		parts = append(parts, fmt.Sprintf("%d scheduled", scheduledCount))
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
		Added:              addedCount,
		Tried:              triedCount,
		Vjudge:             vjCount,
		Refreshed:          refreshedCount,
		AutoSolved:         autoSolvedCount,
		AutoSolvedProblems: newlySolved,
		Reverted:           revertedCount,
		Scheduled:          scheduledCount,
		Warnings:           warnings,
		Summary:            summary,
		LastSyncAt:         nowStr,
	}, nil
}

var divisionPattern = regexp.MustCompile(`(?i)\(\s*div\.\s*([12])\s*\)`)

// A shared title and opposite divisions distinguish sibling rounds from nearby contests.
func siblingContests(contests map[int]codeforces.Contest) map[int]int {
	type round struct {
		name     string
		division string
	}
	rounds := make(map[int]round)
	for id, contest := range contests {
		matches := divisionPattern.FindStringSubmatchIndex(contest.Name)
		if len(matches) == 4 {
			name := contest.Name[:matches[0]] + contest.Name[matches[1]:]
			rounds[id] = round{strings.Join(strings.Fields(strings.ToLower(name)), " "), contest.Name[matches[2]:matches[3]]}
		}
	}
	pairs := make(map[int]int)
	for id, r := range rounds {
		for otherID := id - 2; otherID <= id+2; otherID++ {
			other, ok := rounds[otherID]
			if ok && r.name == other.name && r.division != other.division {
				pairs[id] = otherID
				break
			}
		}
	}
	return pairs
}

func lookupCFAC(row model.Problem, acAt map[string]int64, acByName map[string][]acEntry, siblings map[int]int) (int64, bool) {
	if ts, ok := acAt[row.Key]; ok {
		return ts, true
	}
	sibling, ok := siblings[row.ContestID]
	if !ok {
		return 0, false
	}
	var bestTS int64
	found := false
	for _, submission := range acByName[strings.ToLower(strings.TrimSpace(row.Name))] {
		if submission.contestID == sibling && (!found || submission.ts < bestTS) {
			bestTS, found = submission.ts, true
		}
	}
	return bestTS, found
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
