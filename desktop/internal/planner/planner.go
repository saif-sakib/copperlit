package planner

import (
	"math"
	"sort"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

// ShuffleValue replicates Planner.gs FNV-1a + Murmur3 finalizer avalanche
// so random ordering is deterministic for a given seed and problem key.
func ShuffleValue(text string) float64 {
	var h uint32 = 0x811c9dc5
	for i := 0; i < len(text); i++ {
		h ^= uint32(text[i])
		h *= 0x01000193
	}
	h ^= h >> 15
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return float64(h) / 4294967296.0
}

// PlanRank maps a problem to [0, 1) where lower sorts earlier.
// Unrated problems (rating == 0) always go last.
func PlanRank(order, seed string, rating int, key string) float64 {
	switch order {
	case model.PlanOrderRandom:
		return ShuffleValue(seed + "|" + key)
	case model.PlanOrderHard:
		return float64(9999-rating) / 10000.0
	default:
		if rating <= 0 {
			return 0.9999
		}
		return float64(rating) / 10000.0
	}
}

func StartOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func DayDiff(from, to time.Time) int {
	a := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	b := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	return int(math.Round(b.Sub(a).Hours() / 24.0))
}

func ParseDate(s string, loc *time.Location) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", s, loc)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// PlanDeadlines returns a map of key -> YYYY-MM-DD deadline updates.
// Solved and Skipped problems are never touched.
func PlanDeadlines(problems []model.Problem, cfg model.Settings, seed string, replanAll bool, now time.Time) map[string]string {
	perDay := cfg.GoalDay
	if perDay < 1 {
		perDay = 1
	}
	loc := now.Location()
	today := StartOfDay(now)

	used := make(map[int]int)
	type queueItem struct {
		key         string
		doing       bool
		contestDate string
		rating      int
	}
	queue := make([]queueItem, 0)

	for _, p := range problems {
		if p.Key == "" {
			continue
		}
		if p.Status != model.StatusTodo && p.Status != model.StatusDoing {
			continue
		}
		if !replanAll {
			if due, ok := ParseDate(p.Deadline, loc); ok {
				off := DayDiff(today, due)
				if off >= 1 {
					used[off]++
				}
				continue
			}
		}
		queue = append(queue, queueItem{
			key:         p.Key,
			doing:       p.Status == model.StatusDoing,
			contestDate: p.ContestDate,
			rating:      p.Rating,
		})
	}

	if len(queue) == 0 {
		return map[string]string{}
	}

	sort.Slice(queue, func(i, j int) bool {
		a, b := queue[i], queue[j]
		if a.doing != b.doing {
			return a.doing
		}
		if cfg.PlanOrder != model.PlanOrderNewest {
			ra := PlanRank(cfg.PlanOrder, seed, a.rating, a.key)
			rb := PlanRank(cfg.PlanOrder, seed, b.rating, b.key)
			if ra != rb {
				return ra < rb
			}
		}
		if a.contestDate != b.contestDate {
			return a.contestDate > b.contestDate
		}
		if a.rating != b.rating {
			return effectiveRating(a.rating) < effectiveRating(b.rating)
		}
		return a.key < b.key
	})

	updates := make(map[string]string, len(queue))
	offset := 1
	for _, item := range queue {
		for used[offset] >= perDay {
			offset++
		}
		used[offset]++
		updates[item.key] = today.AddDate(0, 0, offset).Format("2006-01-02")
	}
	return updates
}

func effectiveRating(r int) int {
	if r <= 0 {
		return 99999
	}
	return r
}

func PriorityScore(p model.Problem, planOrder, seed string) float64 {
	rank, ok := model.StatusRank[p.Status]
	if !ok {
		rank = 1
	}
	base := float64(rank) * 1000000.0
	dayNum := 999999.0
	if t, ok := time.Parse("2006-01-02", p.Deadline); ok == nil {
		dayNum = float64(t.Unix() / 86400)
	}
	return base + dayNum + PlanRank(planOrder, seed, p.Rating, p.Key)
}

func SortProblems(problems []model.Problem, sortBy, planOrder, seed string) {
	switch sortBy {
	case model.SortDeadline:
		sort.SliceStable(problems, func(i, j int) bool {
			a, b := problems[i], problems[j]
			da, db := sortableDeadline(a.Deadline), sortableDeadline(b.Deadline)
			if da != db {
				return da < db
			}
			if effectiveRating(a.Rating) != effectiveRating(b.Rating) {
				return effectiveRating(a.Rating) < effectiveRating(b.Rating)
			}
			return a.Key < b.Key
		})
	case model.SortRatingAsc:
		sort.SliceStable(problems, func(i, j int) bool {
			a, b := problems[i], problems[j]
			if effectiveRating(a.Rating) != effectiveRating(b.Rating) {
				return effectiveRating(a.Rating) < effectiveRating(b.Rating)
			}
			return sortableDeadline(a.Deadline) < sortableDeadline(b.Deadline)
		})
	case model.SortRatingDesc:
		sort.SliceStable(problems, func(i, j int) bool {
			a, b := problems[i], problems[j]
			if a.Rating != b.Rating {
				return a.Rating > b.Rating
			}
			return sortableDeadline(a.Deadline) < sortableDeadline(b.Deadline)
		})
	case model.SortNewest:
		sort.SliceStable(problems, func(i, j int) bool {
			a, b := problems[i], problems[j]
			if a.ContestDate != b.ContestDate {
				return a.ContestDate > b.ContestDate
			}
			if a.ContestID != b.ContestID {
				return a.ContestID > b.ContestID
			}
			return a.Index < b.Index
		})
	default:
		sort.SliceStable(problems, func(i, j int) bool {
			sa := PriorityScore(problems[i], planOrder, seed)
			sb := PriorityScore(problems[j], planOrder, seed)
			if sa != sb {
				return sa < sb
			}
			return problems[i].Key < problems[j].Key
		})
	}
}

func sortableDeadline(d string) string {
	if d == "" {
		return "9999-99-99"
	}
	return d
}
