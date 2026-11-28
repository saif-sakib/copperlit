package cloudsync

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

const (
	SyncFilename  = "upsolve-tracker-sync.json" // Shared with already paired phone apps.
	SchemaVersion = 1
	tombstoneTTLD = 180
)

type SyncSettings struct {
	Handle          string `json:"handle"`
	TrackFrom       string `json:"trackFrom"`
	Indices         string `json:"indices"`
	IncludeContests string `json:"includeContests"`
	ExcludeContests string `json:"excludeContests"`
	GoalDay         int    `json:"goalDay"`
	GoalWeek        int    `json:"goalWeek"`
	GoalStudyMin    int    `json:"goalStudyMin"`
	PlanMode        string `json:"planMode"`
	PlanOrder       string `json:"planOrder"`
	ShuffleSeed     string `json:"shuffleSeed,omitempty"`
	AutoSolve       bool   `json:"autoSolve"`
	ImportTried     bool   `json:"importTried"`
	TriedMinRating  int    `json:"triedMinRating"`
	UpdatedAt       string `json:"updatedAt"`
}

type SyncSnapshot struct {
	SchemaVersion int                  `json:"schemaVersion"`
	UpdatedAt     string               `json:"updatedAt"`
	UpdatedBy     string               `json:"updatedBy"`
	Settings      *SyncSettings        `json:"settings,omitempty"`
	TimerState    *model.TimerState    `json:"timerState,omitempty"`
	Problems      []model.Problem      `json:"problems"`
	StudyTopics   []model.StudyTopic   `json:"studyTopics"`
	StudySessions []model.StudySession `json:"studySessions"`
	Tombstones    []model.Tombstone    `json:"tombstones,omitempty"`
}

type MergeStats struct {
	PulledProblems     int
	PulledTopics       int
	PulledSessions     int
	DeletedItems       int
	AdoptedSettings    bool
	AdoptedShuffleSeed bool
	AdoptedTimer       bool
}

func SettingsToSync(cfg model.Settings, updatedAt, shuffleSeed string) *SyncSettings {
	return &SyncSettings{
		Handle:          cfg.Handle,
		TrackFrom:       cfg.TrackFrom,
		Indices:         cfg.Indices,
		IncludeContests: cfg.IncludeContests,
		ExcludeContests: cfg.ExcludeContests,
		GoalDay:         cfg.GoalDay,
		GoalWeek:        cfg.GoalWeek,
		GoalStudyMin:    cfg.GoalStudyMin,
		PlanMode:        cfg.PlanMode,
		PlanOrder:       cfg.PlanOrder,
		ShuffleSeed:     strings.TrimSpace(shuffleSeed),
		AutoSolve:       cfg.AutoSolve,
		ImportTried:     cfg.ImportTried,
		TriedMinRating:  cfg.TriedMinRating,
		UpdatedAt:       updatedAt,
	}
}

func ApplySyncSettings(local model.Settings, remote *SyncSettings) model.Settings {
	if remote == nil {
		return local
	}
	next := local
	if strings.TrimSpace(remote.Handle) != "" {
		next.Handle = strings.TrimSpace(remote.Handle)
	}
	if strings.TrimSpace(remote.TrackFrom) != "" {
		next.TrackFrom = strings.TrimSpace(remote.TrackFrom)
	}
	if strings.TrimSpace(remote.Indices) != "" {
		next.Indices = remote.Indices
	}
	if strings.TrimSpace(remote.IncludeContests) != "" {
		next.IncludeContests = remote.IncludeContests
	}
	if strings.TrimSpace(remote.ExcludeContests) != "" {
		next.ExcludeContests = remote.ExcludeContests
	}
	if remote.GoalDay > 0 {
		next.GoalDay = remote.GoalDay
	}
	if remote.GoalWeek > 0 {
		next.GoalWeek = remote.GoalWeek
	}
	if remote.GoalStudyMin >= 15 {
		next.GoalStudyMin = remote.GoalStudyMin
	}
	if remote.PlanMode != "" {
		next.PlanMode = remote.PlanMode
	}
	if remote.PlanOrder != "" {
		next.PlanOrder = remote.PlanOrder
	}
	if strings.TrimSpace(remote.Handle) != "" {
		next.AutoSolve = remote.AutoSolve
		next.ImportTried = remote.ImportTried
	}
	if remote.TriedMinRating > 0 {
		next.TriedMinRating = remote.TriedMinRating
	}
	return next
}

func compareRFC3339(a, b string) int {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == b {
		return 0
	}
	if a == "" {
		return -1
	}
	if b == "" {
		return 1
	}
	ta, oka := parseRFC3339Any(a)
	tb, okb := parseRFC3339Any(b)
	if oka && okb {
		if ta.Before(tb) {
			return -1
		}
		if ta.After(tb) {
			return 1
		}
		return 0
	}
	return strings.Compare(a, b)
}

func parseRFC3339Any(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func sessionMergeKey(s model.StudySession) string {
	if cid := strings.TrimSpace(s.ClientID); cid != "" {
		return cid
	}
	return fmt.Sprintf("fb|%s|%s|%s|%d|%s", s.Kind, s.RefKey, s.StudyDate, s.Minutes, s.CreatedAt)
}

func tombstoneMapKey(entityType, entityKey string) string {
	return entityType + "\x00" + entityKey
}

// MergeSnapshots deterministically merges two SyncSnapshots with tombstones,
// client_id deduplication, and legacy-time reconciliation without double counting.
func MergeSnapshots(local, remote SyncSnapshot, now time.Time) (SyncSnapshot, MergeStats) {
	var st MergeStats
	nowUTC := now.UTC()

	// 1. Merge & prune tombstones (retain latest deletion timestamp, drop > 180d)
	cutoff := nowUTC.AddDate(0, 0, -tombstoneTTLD)
	tombMap := make(map[string]model.Tombstone)
	addTomb := func(tb model.Tombstone) {
		if tb.EntityType == "" || tb.EntityKey == "" {
			return
		}
		if ts, ok := parseRFC3339Any(tb.DeletedAt); ok && ts.Before(cutoff) {
			return
		}
		mk := tombstoneMapKey(tb.EntityType, tb.EntityKey)
		prev, exists := tombMap[mk]
		if !exists || compareRFC3339(tb.DeletedAt, prev.DeletedAt) > 0 {
			tombMap[mk] = tb
		}
	}
	for _, tb := range local.Tombstones {
		addTomb(tb)
	}
	for _, tb := range remote.Tombstones {
		addTomb(tb)
	}

	// Track per-entity session sums on each side BEFORE removing tombstoned sessions
	// so session deletion properly reduces cached TimeMinutes/TotalMinutes.
	localProbSess := make(map[string]int)
	localTopicSess := make(map[string]int)
	localSessSeen := make(map[string]bool)
	for _, s := range local.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		localSessSeen[sessionMergeKey(s)] = true
		if s.RefKey != "" {
			if s.Kind == model.TimerKindTopic {
				localTopicSess[s.RefKey] += s.Minutes
			} else {
				localProbSess[s.RefKey] += s.Minutes
			}
		}
	}

	remoteProbSess := make(map[string]int)
	remoteTopicSess := make(map[string]int)
	for _, s := range remote.StudySessions {
		if s.Minutes <= 0 || s.RefKey == "" {
			continue
		}
		if s.Kind == model.TimerKindTopic {
			remoteTopicSess[s.RefKey] += s.Minutes
		} else {
			remoteProbSess[s.RefKey] += s.Minutes
		}
	}

	// 2. Merge StudySessions (immutable by clientId/fallback key, respecting session tombstones)
	sessMap := make(map[string]model.StudySession)
	for _, s := range local.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		mk := sessionMergeKey(s)
		if _, dead := tombMap[tombstoneMapKey("session", mk)]; dead {
			st.DeletedItems++
			continue
		}
		s.ID = 0
		sessMap[mk] = s
	}
	for _, s := range remote.StudySessions {
		if s.Minutes <= 0 {
			continue
		}
		mk := sessionMergeKey(s)
		if _, dead := tombMap[tombstoneMapKey("session", mk)]; dead {
			continue
		}
		s.ID = 0
		if _, exists := sessMap[mk]; !exists {
			sessMap[mk] = s
			if !localSessSeen[mk] {
				st.PulledSessions++
			}
		}
	}

	mergedSessions := make([]model.StudySession, 0, len(sessMap))
	mergedProbSess := make(map[string]int)
	mergedTopicSess := make(map[string]int)
	for _, s := range sessMap {
		mergedSessions = append(mergedSessions, s)
		if s.RefKey != "" {
			if s.Kind == model.TimerKindTopic {
				mergedTopicSess[s.RefKey] += s.Minutes
			} else {
				mergedProbSess[s.RefKey] += s.Minutes
			}
		}
	}

	// 3. Merge StudyTopics
	localTopics := make(map[string]model.StudyTopic, len(local.StudyTopics))
	for _, t := range local.StudyTopics {
		if t.ID != "" {
			localTopics[t.ID] = t
		}
	}
	remoteTopics := make(map[string]model.StudyTopic, len(remote.StudyTopics))
	for _, t := range remote.StudyTopics {
		if t.ID != "" {
			remoteTopics[t.ID] = t
		}
	}
	allTopicIDs := make(map[string]bool, len(localTopics)+len(remoteTopics))
	for id := range localTopics {
		allTopicIDs[id] = true
	}
	for id := range remoteTopics {
		allTopicIDs[id] = true
	}

	mergedTopics := make([]model.StudyTopic, 0, len(allTopicIDs))
	for id := range allTopicIDs {
		lt, hasL := localTopics[id]
		rt, hasR := remoteTopics[id]

		newestTS := lt.UpdatedAt
		if hasR && (!hasL || compareRFC3339(rt.UpdatedAt, lt.UpdatedAt) > 0) {
			newestTS = rt.UpdatedAt
		}
		tbKey := tombstoneMapKey("topic", id)
		if tb, dead := tombMap[tbKey]; dead {
			if compareRFC3339(tb.DeletedAt, newestTS) > 0 {
				if hasL {
					st.DeletedItems++
				}
				continue
			}
			// Item recreated/updated after deletion -> clear stale tombstone
			delete(tombMap, tbKey)
		}

		var winner model.StudyTopic
		var winnerBase int
		switch {
		case hasL && hasR:
			if compareRFC3339(rt.UpdatedAt, lt.UpdatedAt) > 0 {
				winner = rt
				winnerBase = maxInt(0, rt.TotalMinutes-remoteTopicSess[id])
			} else {
				winner = lt
				winnerBase = maxInt(0, lt.TotalMinutes-localTopicSess[id])
			}
		case hasL:
			winner = lt
			winnerBase = maxInt(0, lt.TotalMinutes-localTopicSess[id])
		default:
			winner = rt
			winnerBase = maxInt(0, rt.TotalMinutes-remoteTopicSess[id])
		}
		winner.TotalMinutes = winnerBase + mergedTopicSess[id]
		if !hasL || !topicsEqual(lt, winner) {
			st.PulledTopics++
		}
		mergedTopics = append(mergedTopics, winner)
	}

	// 4. Merge Problems
	localProbs := make(map[string]model.Problem, len(local.Problems))
	for _, p := range local.Problems {
		if p.Key != "" {
			localProbs[p.Key] = p
		}
	}
	remoteProbs := make(map[string]model.Problem, len(remote.Problems))
	for _, p := range remote.Problems {
		if p.Key != "" {
			remoteProbs[p.Key] = p
		}
	}
	allProbKeys := make(map[string]bool, len(localProbs)+len(remoteProbs))
	for k := range localProbs {
		allProbKeys[k] = true
	}
	for k := range remoteProbs {
		allProbKeys[k] = true
	}

	mergedProbs := make([]model.Problem, 0, len(allProbKeys))
	for k := range allProbKeys {
		lp, hasL := localProbs[k]
		rp, hasR := remoteProbs[k]

		newestTS := lp.UpdatedAt
		if hasR && (!hasL || compareRFC3339(rp.UpdatedAt, lp.UpdatedAt) > 0) {
			newestTS = rp.UpdatedAt
		}
		tbKey := tombstoneMapKey("problem", k)
		if tb, dead := tombMap[tbKey]; dead {
			if compareRFC3339(tb.DeletedAt, newestTS) > 0 {
				if hasL {
					st.DeletedItems++
				}
				continue
			}
			delete(tombMap, tbKey)
		}

		var winner, loser model.Problem
		var winnerBase int
		switch {
		case hasL && hasR:
			if compareRFC3339(rp.UpdatedAt, lp.UpdatedAt) > 0 {
				winner, loser = rp, lp
				winnerBase = maxInt(0, rp.TimeMinutes-remoteProbSess[k])
			} else {
				winner, loser = lp, rp
				winnerBase = maxInt(0, lp.TimeMinutes-localProbSess[k])
			}
			winner = enrichProblem(winner, loser)
		case hasL:
			winner = lp
			winnerBase = maxInt(0, lp.TimeMinutes-localProbSess[k])
		default:
			winner = rp
			winnerBase = maxInt(0, rp.TimeMinutes-remoteProbSess[k])
		}
		winner.TimeMinutes = winnerBase + mergedProbSess[k]
		if winner.Tags == nil {
			winner.Tags = []string{}
		}
		winner.ProblemURL = model.CFProblemURL(winner.ContestID, winner.Index)
		winner.ContestURL = model.CFContestURL(winner.ContestID)

		if !hasL || !problemsEqual(lp, winner) {
			st.PulledProblems++
		}
		mergedProbs = append(mergedProbs, winner)
	}

	// 5. Merge portable Settings + ShuffleSeed
	var mergedSettings *SyncSettings
	switch {
	case local.Settings != nil && remote.Settings != nil:
		localEmptyHandle := strings.TrimSpace(local.Settings.Handle) == ""
		remoteHasHandle := strings.TrimSpace(remote.Settings.Handle) != ""
		if compareRFC3339(remote.Settings.UpdatedAt, local.Settings.UpdatedAt) > 0 || (localEmptyHandle && remoteHasHandle) {
			cp := *remote.Settings
			if cp.ShuffleSeed == "" && local.Settings.ShuffleSeed != "" {
				cp.ShuffleSeed = local.Settings.ShuffleSeed
			}
			mergedSettings = &cp
			if !reflect.DeepEqual(local.Settings, mergedSettings) {
				st.AdoptedSettings = true
			}
		} else {
			cp := *local.Settings
			if cp.ShuffleSeed == "" && remote.Settings.ShuffleSeed != "" {
				cp.ShuffleSeed = remote.Settings.ShuffleSeed
				st.AdoptedShuffleSeed = true
			}
			mergedSettings = &cp
		}
	case remote.Settings != nil:
		cp := *remote.Settings
		mergedSettings = &cp
		st.AdoptedSettings = true
	case local.Settings != nil:
		cp := *local.Settings
		mergedSettings = &cp
	}

	// 6. Merge TimerState (newest explicit UpdatedAt wins; validate target exists)
	topicExists := make(map[string]bool, len(mergedTopics))
	for _, t := range mergedTopics {
		if !t.Archived {
			topicExists[t.ID] = true
		}
	}
	probExists := make(map[string]bool, len(mergedProbs))
	for _, p := range mergedProbs {
		probExists[p.Key] = true
	}

	lt := normalizeTimerPtr(local.TimerState)
	rt := normalizeTimerPtr(remote.TimerState)
	var mergedTimer *model.TimerState
	switch {
	case lt != nil && rt != nil:
		if timerIsNewer(rt, lt) {
			mergedTimer = copyTimerPtr(rt)
		} else {
			mergedTimer = copyTimerPtr(lt)
		}
	case rt != nil:
		mergedTimer = copyTimerPtr(rt)
	case lt != nil:
		mergedTimer = copyTimerPtr(lt)
	}
	if mergedTimer != nil {
		if mergedTimer.Kind == model.TimerKindTopic {
			if !topicExists[mergedTimer.Key] {
				mergedTimer = nil
			}
		} else if !probExists[mergedTimer.Key] {
			mergedTimer = nil
		}
	}
	st.AdoptedTimer = !timersEqual(lt, mergedTimer)

	mergedTombs := make([]model.Tombstone, 0, len(tombMap))
	for _, tb := range tombMap {
		mergedTombs = append(mergedTombs, tb)
	}

	out := SyncSnapshot{
		SchemaVersion: SchemaVersion,
		UpdatedAt:     nowUTC.Format(time.RFC3339),
		UpdatedBy:     local.UpdatedBy,
		Settings:      mergedSettings,
		TimerState:    mergedTimer,
		Problems:      mergedProbs,
		StudyTopics:   mergedTopics,
		StudySessions: mergedSessions,
		Tombstones:    mergedTombs,
	}
	normalizeSnapshot(&out)
	return out, st
}

func enrichProblem(winner, loser model.Problem) model.Problem {
	if (winner.Name == "" || strings.HasPrefix(winner.Name, "Problem ")) && loser.Name != "" {
		winner.Name = loser.Name
	}
	if winner.Rating == 0 && loser.Rating > 0 {
		winner.Rating = loser.Rating
	}
	if (winner.ContestName == "" || strings.HasPrefix(winner.ContestName, "Contest ")) && loser.ContestName != "" {
		winner.ContestName = loser.ContestName
	}
	if winner.ContestDate == "" && loser.ContestDate != "" {
		winner.ContestDate = loser.ContestDate
	}
	if len(winner.Tags) == 0 && len(loser.Tags) > 0 {
		winner.Tags = append([]string{}, loser.Tags...)
	}
	if winner.Notes == "" && loser.Notes != "" {
		winner.Notes = loser.Notes
	}
	if winner.Deadline == "" && loser.Deadline != "" {
		winner.Deadline = loser.Deadline
	}
	if winner.CreatedAt == "" && loser.CreatedAt != "" {
		winner.CreatedAt = loser.CreatedAt
	}
	return winner
}

func normalizeTimerPtr(ts *model.TimerState) *model.TimerState {
	if ts == nil || strings.TrimSpace(ts.Key) == "" {
		return nil
	}
	cp := copyTimerPtr(ts)
	cp.Key = strings.TrimSpace(cp.Key)
	if cp.Kind != model.TimerKindTopic {
		cp.Kind = model.TimerKindProblem
	}
	if cp.Mode != "down" {
		cp.Mode = "up"
	}
	if cp.LimitMin < 1 || cp.LimitMin > 300 {
		cp.LimitMin = 30
	}
	if cp.ElapsedMs < 0 {
		cp.ElapsedMs = 0
	}
	if cp.Rev < 0 {
		cp.Rev = 0
	}
	if strings.TrimSpace(cp.UpdatedAt) == "" && cp.StartedAt != nil && *cp.StartedAt > 0 {
		cp.UpdatedAt = time.UnixMilli(*cp.StartedAt).UTC().Format(time.RFC3339Nano)
	}
	return cp
}

func timerIsNewer(candidate, baseline *model.TimerState) bool {
	nc := normalizeTimerPtr(candidate)
	nb := normalizeTimerPtr(baseline)
	if nc == nil {
		return false
	}
	if nb == nil {
		return true
	}
	if nc.Rev != nb.Rev {
		return nc.Rev > nb.Rev
	}
	if cmp := compareRFC3339(nc.UpdatedAt, nb.UpdatedAt); cmp != 0 {
		return cmp > 0
	}
	return nc.UpdatedBy > nb.UpdatedBy
}

func copyTimerPtr(ts *model.TimerState) *model.TimerState {
	if ts == nil {
		return nil
	}
	cp := *ts
	if ts.StartedAt != nil {
		v := *ts.StartedAt
		cp.StartedAt = &v
	}
	return &cp
}

func timersEqual(a, b *model.TimerState) bool {
	na := normalizeTimerPtr(a)
	nb := normalizeTimerPtr(b)
	if na == nil || nb == nil {
		return na == nil && nb == nil
	}
	sameStart := (na.StartedAt == nil && nb.StartedAt == nil) ||
		(na.StartedAt != nil && nb.StartedAt != nil && *na.StartedAt == *nb.StartedAt)
	return na.Kind == nb.Kind &&
		na.Key == nb.Key &&
		na.ElapsedMs == nb.ElapsedMs &&
		sameStart &&
		na.Mode == nb.Mode &&
		na.LimitMin == nb.LimitMin &&
		na.Rev == nb.Rev &&
		na.UpdatedAt == nb.UpdatedAt &&
		na.UpdatedBy == nb.UpdatedBy
}

func normalizeSnapshot(snap *SyncSnapshot) {
	snap.TimerState = normalizeTimerPtr(snap.TimerState)
	if snap.Problems == nil {
		snap.Problems = []model.Problem{}
	}
	for i := range snap.Problems {
		if snap.Problems[i].Tags == nil {
			snap.Problems[i].Tags = []string{}
		}
		snap.Problems[i].ProblemURL = model.CFProblemURL(snap.Problems[i].ContestID, snap.Problems[i].Index)
		snap.Problems[i].ContestURL = model.CFContestURL(snap.Problems[i].ContestID)
	}
	sort.Slice(snap.Problems, func(i, j int) bool {
		return snap.Problems[i].Key < snap.Problems[j].Key
	})

	if snap.StudyTopics == nil {
		snap.StudyTopics = []model.StudyTopic{}
	}
	sort.Slice(snap.StudyTopics, func(i, j int) bool {
		return snap.StudyTopics[i].ID < snap.StudyTopics[j].ID
	})

	if snap.StudySessions == nil {
		snap.StudySessions = []model.StudySession{}
	}
	for i := range snap.StudySessions {
		snap.StudySessions[i].ID = 0
	}
	sort.Slice(snap.StudySessions, func(i, j int) bool {
		if snap.StudySessions[i].StudyDate != snap.StudySessions[j].StudyDate {
			return snap.StudySessions[i].StudyDate < snap.StudySessions[j].StudyDate
		}
		if snap.StudySessions[i].CreatedAt != snap.StudySessions[j].CreatedAt {
			return snap.StudySessions[i].CreatedAt < snap.StudySessions[j].CreatedAt
		}
		return sessionMergeKey(snap.StudySessions[i]) < sessionMergeKey(snap.StudySessions[j])
	})

	if snap.Tombstones == nil {
		snap.Tombstones = []model.Tombstone{}
	}
	sort.Slice(snap.Tombstones, func(i, j int) bool {
		if snap.Tombstones[i].EntityType != snap.Tombstones[j].EntityType {
			return snap.Tombstones[i].EntityType < snap.Tombstones[j].EntityType
		}
		return snap.Tombstones[i].EntityKey < snap.Tombstones[j].EntityKey
	})
}

// SnapshotsEquivalent reports whether two snapshots contain the exact same entity state
// (ignoring top-level UpdatedAt / UpdatedBy metadata).
func SnapshotsEquivalent(a, b SyncSnapshot) bool {
	normalizeSnapshot(&a)
	normalizeSnapshot(&b)
	a.UpdatedAt = ""
	b.UpdatedAt = ""
	a.UpdatedBy = ""
	b.UpdatedBy = ""
	return reflect.DeepEqual(a, b)
}

func problemsEqual(a, b model.Problem) bool {
	if a.Tags == nil {
		a.Tags = []string{}
	}
	if b.Tags == nil {
		b.Tags = []string{}
	}
	return a.Name == b.Name &&
		a.Rating == b.Rating &&
		a.ContestName == b.ContestName &&
		a.ContestDate == b.ContestDate &&
		a.Deadline == b.Deadline &&
		a.Status == b.Status &&
		a.SolvedAt == b.SolvedAt &&
		a.TimeMinutes == b.TimeMinutes &&
		a.Notes == b.Notes &&
		a.UpdatedAt == b.UpdatedAt &&
		reflect.DeepEqual(a.Tags, b.Tags)
}

func topicsEqual(a, b model.StudyTopic) bool {
	return a.Name == b.Name &&
		a.Category == b.Category &&
		a.Color == b.Color &&
		a.TotalMinutes == b.TotalMinutes &&
		a.Archived == b.Archived &&
		a.UpdatedAt == b.UpdatedAt
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
