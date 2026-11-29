package stats

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
)

func Compute(
	problems []model.Problem,
	sessions []model.StudySession,
	topics []model.StudyTopic,
	cfg model.Settings,
	seed string,
	now time.Time,
) model.DashboardStats {
	loc := now.Location()
	today := planner.StartOfDay(now)
	todayStr := today.Format("2006-01-02")

	// Monday-start week
	weekday := int(today.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	weekStart := today.AddDate(0, 0, -(weekday - 1))
	thirtyDaysAgo := today.AddDate(0, 0, -30)

	var (
		pending, inProgress, behind, dueToday, due3, solvedAll, skipped int
		solvedMinutes, solvedWithTimeCount                              int
		solvedToday, solvedWeek, solved30d                              int
		studiedTodayMin, studiedWeekMin, studied30dMin                  int
	)

	solvedDays := make(map[string]int)
	studyMinutesByDay := make(map[string]int)
	cfMinutesByDay := make(map[string]int)
	customMinutesByDay := make(map[string]int)

	problemSessionSum := make(map[string]int)
	topicSessionSum := make(map[string]int)
	var orphanProblemMin, adhocTopicMin int

	todayAgg := make(map[string]*model.CategoryTimeStat)
	weekAgg := make(map[string]*model.CategoryTimeStat)

	topicMap := make(map[string]model.StudyTopic, len(topics))
	for _, t := range topics {
		topicMap[t.ID] = t
	}

	bandStats := make([]model.RatingBandStat, len(model.RatingBands))
	for i, b := range model.RatingBands {
		bandStats[i] = model.RatingBandStat{
			Label: b.Label,
			Color: b.Color,
			Min:   b.Min,
			Max:   b.MaxExclusive,
		}
	}

	for _, p := range problems {
		isPending := p.Status == model.StatusTodo || p.Status == model.StatusDoing

		switch p.Status {
		case model.StatusTodo:
			pending++
		case model.StatusDoing:
			pending++
			inProgress++
		case model.StatusSolved:
			solvedAll++
			if p.TimeMinutes > 0 {
				solvedMinutes += p.TimeMinutes
				solvedWithTimeCount++
			}
		case model.StatusSkipped:
			skipped++
		}

		if isPending {
			if due, ok := planner.ParseDate(p.Deadline, loc); ok {
				diff := planner.DayDiff(today, due)
				if diff < 0 {
					behind++
				} else if diff == 0 {
					dueToday++
					due3++
				} else if diff <= 3 {
					due3++
				}
			}
		}

		for i, b := range model.RatingBands {
			if p.Rating >= b.Min && p.Rating < b.MaxExclusive {
				if isPending {
					bandStats[i].Pending++
				} else if p.Status == model.StatusSolved {
					bandStats[i].Solved++
				}
				break
			}
		}

		if p.Status == model.StatusSolved && p.SolvedAt != "" {
			if t, ok := model.ParseSolvedTime(p.SolvedAt, loc); ok {
				day := planner.StartOfDay(t)
				dayStr := day.Format("2006-01-02")
				solvedDays[dayStr]++
				if dayStr == todayStr {
					solvedToday++
				}
				if !day.Before(weekStart) && !day.After(today) {
					solvedWeek++
				}
				if !day.Before(thirtyDaysAgo) && !day.After(today) {
					solved30d++
				}
			}
		}
	}

	addToBreakdown := func(agg map[string]*model.CategoryTimeStat, s model.StudySession) {
		var bKey, label, cat, kind, color string
		if s.Kind != model.TimerKindTopic {
			bKey = "cf"
			label = "Codeforces"
			cat = "Codeforces"
			kind = model.TimerKindProblem
			color = "#f59e0b"
		} else {
			kind = model.TimerKindTopic
			if t, ok := topicMap[s.RefKey]; ok {
				bKey = t.ID
				label = t.Name
				cat = t.Category
				color = t.Color
			} else {
				if s.RefKey != "" {
					bKey = s.RefKey
				} else {
					bKey = "custom:" + strings.ToLower(strings.TrimSpace(s.Title))
				}
				label = strings.TrimSpace(s.Title)
				if label == "" {
					label = "Custom Study"
				}
				cat = strings.TrimSpace(s.Category)
				if cat == "" {
					cat = "General"
				}
				color = strings.TrimSpace(s.Color)
				if color == "" {
					color = "#38bdf8"
				}
			}
		}
		entry, ok := agg[bKey]
		if !ok {
			entry = &model.CategoryTimeStat{
				Key:      bKey,
				Label:    label,
				Category: cat,
				Kind:     kind,
				Color:    color,
			}
			agg[bKey] = entry
		}
		entry.Minutes += s.Minutes
	}

	const recentLimit = 15
	recentSessions := make([]model.StudySession, 0, recentLimit+1)
	for _, s := range sessions {
		if s.Minutes <= 0 {
			continue
		}
		pos := len(recentSessions)
		for pos > 0 && compareRecentSessions(s, recentSessions[pos-1]) < 0 {
			pos--
		}
		if pos < recentLimit {
			recentSessions = slices.Insert(recentSessions, pos, s)
			recentSessions = recentSessions[:min(len(recentSessions), recentLimit)]
		}
		if s.Kind == model.TimerKindTopic {
			if s.RefKey != "" {
				topicSessionSum[s.RefKey] += s.Minutes
			} else {
				adhocTopicMin += s.Minutes
			}
		} else {
			if s.RefKey != "" {
				problemSessionSum[s.RefKey] += s.Minutes
			} else {
				orphanProblemMin += s.Minutes
			}
		}

		if day, ok := planner.ParseDate(s.StudyDate, loc); ok {
			dayStr := day.Format("2006-01-02")
			studyMinutesByDay[dayStr] += s.Minutes
			if s.Kind == model.TimerKindTopic {
				customMinutesByDay[dayStr] += s.Minutes
			} else {
				cfMinutesByDay[dayStr] += s.Minutes
			}
			if dayStr == todayStr {
				studiedTodayMin += s.Minutes
				addToBreakdown(todayAgg, s)
			}
			if !day.Before(weekStart) && !day.After(today) {
				studiedWeekMin += s.Minutes
				addToBreakdown(weekAgg, s)
			}
			if !day.Before(thirtyDaysAgo) && !day.After(today) {
				studied30dMin += s.Minutes
			}
		}
	}

	// Reconcile all-time hours without double-counting legacy problems.time_minutes
	totalMinutes := orphanProblemMin + adhocTopicMin
	matchedProblems := make(map[string]bool, len(problems))
	for _, p := range problems {
		matchedProblems[p.Key] = true
		sessMin := problemSessionSum[p.Key]
		if sessMin > p.TimeMinutes {
			totalMinutes += sessMin
		} else {
			totalMinutes += p.TimeMinutes
		}
	}
	for k, mins := range problemSessionSum {
		if !matchedProblems[k] {
			totalMinutes += mins
		}
	}

	matchedTopics := make(map[string]bool, len(topics))
	for _, t := range topics {
		matchedTopics[t.ID] = true
		sessMin := topicSessionSum[t.ID]
		if sessMin > t.TotalMinutes {
			totalMinutes += sessMin
		} else {
			totalMinutes += t.TotalMinutes
		}
	}
	for k, mins := range topicSessionSum {
		if !matchedTopics[k] {
			totalMinutes += mins
		}
	}

	studyActivityDays := make(map[string]int, len(solvedDays)+len(studyMinutesByDay))
	for dayStr, cnt := range solvedDays {
		if cnt > 0 {
			studyActivityDays[dayStr] = 1
		}
	}
	for dayStr, mins := range studyMinutesByDay {
		if mins > 0 {
			studyActivityDays[dayStr] = 1
		}
	}

	currentStreak, bestStreak := ComputeStreaks(solvedDays, today)
	studyStreak, bestStudyStreak := ComputeStreaks(studyActivityDays, today)

	total := len(problems)
	solveRate := 0.0
	if total > 0 {
		solveRate = float64(solvedAll) / float64(total)
	}
	hoursInvested := math.Round((float64(totalMinutes)/60.0)*10.0) / 10.0
	avgMin := 0
	if solvedWithTimeCount > 0 {
		avgMin = int(math.Round(float64(solvedMinutes) / float64(solvedWithTimeCount)))
	}

	clearsOn := ""
	if pending > 0 {
		perDay := cfg.GoalDay
		if perDay < 1 {
			perDay = 1
		}
		daysNeeded := int(math.Ceil(float64(pending) / float64(perDay)))
		clearsOn = today.AddDate(0, 0, daysNeeded).Format("2006-01-02")
	}

	last14 := make([]model.DaySolveStat, 0, 14)
	sum14Min := 0
	for d := 13; d >= 0; d-- {
		day := today.AddDate(0, 0, -d)
		ds := day.Format("2006-01-02")
		sMin := studyMinutesByDay[ds]
		sum14Min += sMin
		last14 = append(last14, model.DaySolveStat{
			Date:          ds,
			Label:         day.Format("02 Jan"),
			Count:         solvedDays[ds],
			StudyMinutes:  sMin,
			CFMinutes:     cfMinutesByDay[ds],
			CustomMinutes: customMinutesByDay[ds],
		})
	}
	avgDailyStudyMin := int(math.Round(float64(sum14Min) / 14.0))

	last84 := make([]model.DaySolveStat, 0, 84)
	for d := 83; d >= 0; d-- {
		day := today.AddDate(0, 0, -d)
		ds := day.Format("2006-01-02")
		last84 = append(last84, model.DaySolveStat{
			Date:          ds,
			Label:         day.Format("02 Jan"),
			Count:         solvedDays[ds],
			StudyMinutes:  studyMinutesByDay[ds],
			CFMinutes:     cfMinutesByDay[ds],
			CustomMinutes: customMinutesByDay[ds],
		})
	}

	goalStudyMin := cfg.GoalStudyMin
	if goalStudyMin <= 0 {
		goalStudyMin = 120
	}

	return model.DashboardStats{
		Pending:            pending,
		InProgress:         inProgress,
		BehindSchedule:     behind,
		DueToday:           dueToday,
		DueWithin3Days:     due3,
		SolvedAllTime:      solvedAll,
		Skipped:            skipped,
		TotalTracked:       total,
		SolveRate:          solveRate,
		CurrentStreak:      currentStreak,
		BestStreak:         bestStreak,
		HoursInvested:      hoursInvested,
		AvgMinutesPerSolve: avgMin,
		BacklogClearsOn:    clearsOn,
		SolvedToday:        solvedToday,
		SolvedThisWeek:     solvedWeek,
		SolvedLast30d:      solved30d,
		GoalDay:            cfg.GoalDay,
		GoalWeek:           cfg.GoalWeek,
		StudiedTodayMin:    studiedTodayMin,
		StudiedWeekMin:     studiedWeekMin,
		StudiedLast30dMin:  studied30dMin,
		AvgDailyStudyMin:   avgDailyStudyMin,
		GoalStudyMin:       goalStudyMin,
		StudyStreak:        studyStreak,
		BestStudyStreak:    bestStudyStreak,
		TodayBreakdown:     finalizeBreakdown(todayAgg, studiedTodayMin),
		WeekBreakdown:      finalizeBreakdown(weekAgg, studiedWeekMin),
		RecentSessions:     recentSessions,
		SolveNext:          planner.NextProblems(problems, cfg.PlanOrder, seed, 6),
		RatingBands:        bandStats,
		Last14Days:         last14,
		Last84Days:         last84,
	}
}

func compareRecentSessions(a, b model.StudySession) int {
	return cmp.Or(cmp.Compare(b.StudyDate, a.StudyDate), cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(b.ID, a.ID))
}

func finalizeBreakdown(agg map[string]*model.CategoryTimeStat, totalMin int) []model.CategoryTimeStat {
	out := make([]model.CategoryTimeStat, 0, len(agg))
	for _, item := range agg {
		if item.Minutes <= 0 {
			continue
		}
		if totalMin > 0 {
			item.Percent = math.Round((float64(item.Minutes)/float64(totalMin))*1000) / 10
		}
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Minutes != out[j].Minutes {
			return out[i].Minutes > out[j].Minutes
		}
		return out[i].Label < out[j].Label
	})
	return out
}

type SolveProgress struct {
	SolvedToday   int
	GoalDay       int
	GoalJustMet   bool
	CurrentStreak int
	SolvedAllTime int
}

// ComputeSolveProgress summarizes solve milestones and detects whether newlySolved pushed today's count to GoalDay.
func ComputeSolveProgress(problems []model.Problem, goalDay int, newlySolved []model.SolvedProblemSummary, now time.Time) SolveProgress {
	loc := now.Location()
	today := planner.StartOfDay(now)
	todayStr := today.Format("2006-01-02")

	solvedDays := make(map[string]int)
	solvedAll := 0
	solvedToday := 0
	for _, p := range problems {
		if p.Status != model.StatusSolved {
			continue
		}
		solvedAll++
		if p.SolvedAt == "" {
			continue
		}
		if t, ok := model.ParseSolvedTime(p.SolvedAt, loc); ok {
			dayStr := planner.StartOfDay(t).Format("2006-01-02")
			solvedDays[dayStr]++
			if dayStr == todayStr {
				solvedToday++
			}
		}
	}

	currentStreak, _ := ComputeStreaks(solvedDays, today)
	newlySolvedToday := 0
	for _, s := range newlySolved {
		if s.SolvedAt == "" {
			newlySolvedToday++
			continue
		}
		if t, ok := model.ParseSolvedTime(s.SolvedAt, loc); ok {
			if planner.StartOfDay(t).Format("2006-01-02") == todayStr {
				newlySolvedToday++
			}
		}
	}

	goal := max(1, goalDay)
	goalJustMet := newlySolvedToday > 0 && solvedToday >= goal && (solvedToday-newlySolvedToday) < goal
	return SolveProgress{
		SolvedToday:   solvedToday,
		GoalDay:       goal,
		GoalJustMet:   goalJustMet,
		CurrentStreak: currentStreak,
		SolvedAllTime: solvedAll,
	}
}

func ComputeStreaks(solvedDays map[string]int, today time.Time) (current int, best int) {
	if len(solvedDays) == 0 {
		return 0, 0
	}
	keys := make([]string, 0, len(solvedDays))
	for k, cnt := range solvedDays {
		if cnt > 0 {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return 0, 0
	}
	sort.Strings(keys)

	dayDates := make([]time.Time, 0, len(keys))
	for _, k := range keys {
		if t, err := time.Parse("2006-01-02", k); err == nil {
			dayDates = append(dayDates, t)
		}
	}
	if len(dayDates) == 0 {
		return 0, 0
	}

	best = 1
	run := 1
	for i := 1; i < len(dayDates); i++ {
		if planner.DayDiff(dayDates[i-1], dayDates[i]) == 1 {
			run++
		} else {
			run = 1
		}
		if run > best {
			best = run
		}
	}

	cursor := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if solvedDays[cursor.Format("2006-01-02")] <= 0 {
		cursor = cursor.AddDate(0, 0, -1) // grace: today is not over yet
	}
	for solvedDays[cursor.Format("2006-01-02")] > 0 {
		current++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return current, best
}
