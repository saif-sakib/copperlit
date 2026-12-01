package export

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

type BackupPayload struct {
	Version       string               `json:"version"`
	ExportedAt    string               `json:"exportedAt"`
	Settings      model.Settings       `json:"settings"`
	Problems      []model.Problem      `json:"problems"`
	StudyTopics   []model.StudyTopic   `json:"studyTopics,omitempty"`
	StudySessions []model.StudySession `json:"studySessions,omitempty"`
	Routine       *model.RoutineBackup `json:"routine,omitempty"`
}

func ExportJSON(store *db.Store) ([]byte, error) {
	cfg, err := store.GetSettings()
	if err != nil {
		return nil, err
	}
	problems, err := store.ListProblems()
	if err != nil {
		return nil, err
	}
	topics, err := store.ListAllStudyTopics()
	if err != nil {
		return nil, err
	}
	sessions, err := store.ListStudySessions()
	if err != nil {
		return nil, err
	}
	routine, err := store.ReadRoutineBackup()
	if err != nil {
		return nil, err
	}
	payload := BackupPayload{
		Version:       model.AppVersion,
		ExportedAt:    time.Now().Format(time.RFC3339),
		Settings:      cfg,
		Problems:      problems,
		StudyTopics:   topics,
		StudySessions: sessions,
	}
	if len(routine.Goals)+len(routine.CheckIns)+len(routine.MinimumDays) > 0 {
		payload.Routine = &routine
	}
	return json.MarshalIndent(payload, "", "  ")
}

func ImportJSON(store *db.Store, data []byte) (model.ImportResult, error) {
	var payload BackupPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return model.ImportResult{}, fmt.Errorf("invalid backup JSON: %w", err)
	}
	var rawSettings struct {
		Settings map[string]json.RawMessage `json:"settings"`
	}
	_ = json.Unmarshal(data, &rawSettings)
	res := model.ImportResult{Warnings: []string{}}
	for _, p := range payload.Problems {
		if p.Key == "" || p.Name == "" {
			res.Skipped++
			continue
		}
		if err := store.UpsertProblem(p); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %v", p.Key, err))
			res.Skipped++
			continue
		}
		res.Imported++
	}
	for _, t := range payload.StudyTopics {
		if t.ID == "" || t.Name == "" {
			continue
		}
		if err := store.UpsertStudyTopic(t); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("topic %s: %v", t.Name, err))
			res.Skipped++
		} else {
			res.Imported++
		}
	}
	if len(payload.StudySessions) > 0 {
		existing, err := store.ListStudySessions()
		if err != nil {
			return res, err
		}
		seenIDs := make(map[string]bool, len(existing))
		seenLegacy := make(map[string]bool, len(existing))
		for _, s := range existing {
			seenIDs[s.ClientID] = true
			seenLegacy[model.LegacyStudySessionID(s)] = true
		}
		for _, s := range payload.StudySessions {
			if s.Minutes <= 0 {
				continue
			}
			legacyID := model.LegacyStudySessionID(s)
			s.ClientID = strings.TrimSpace(s.ClientID)
			if s.ClientID == "" {
				if seenLegacy[legacyID] {
					continue
				}
				s.ClientID = legacyID
			}
			if seenIDs[s.ClientID] {
				continue
			}
			_, inserted, err := store.InsertStudySessionIfAbsent(s)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("session %s: %v", s.Title, err))
				res.Skipped++
				continue
			}
			seenIDs[s.ClientID] = true
			seenLegacy[legacyID] = true
			if inserted {
				res.Imported++
			}
		}
	}
	if payload.Routine != nil {
		restored, err := store.RestoreRoutineBackup(*payload.Routine)
		if err != nil {
			res.Warnings = append(res.Warnings, "daily routine: "+err.Error())
		} else {
			res.Imported += restored
		}
	}
	if payload.Settings.Handle != "" || payload.Settings.GoalDay > 0 {
		existing, err := store.GetSettings()
		if err != nil {
			return res, err
		}
		next := payload.Settings
		if _, hasCelebrations := rawSettings.Settings["celebrationsEnabled"]; !hasCelebrations {
			next.CelebrationsEnabled = existing.CelebrationsEnabled
		}
		if _, hasGlassPill := rawSettings.Settings["glassPillEnabled"]; !hasGlassPill {
			next.GlassPillEnabled = existing.GlassPillEnabled
		}
		if _, hasGlassPillPos := rawSettings.Settings["glassPillPosition"]; !hasGlassPillPos {
			next.GlassPillPosition = existing.GlassPillPosition
		}
		next.CloudSyncEnabled, next.CloudProvider, next.CloudGistID, next.CloudDriveFileID, next.GoogleClientID, next.GoogleClientSecret, next.CloudPWAURL =
			existing.CloudSyncEnabled, existing.CloudProvider, existing.CloudGistID, existing.CloudDriveFileID, existing.GoogleClientID, existing.GoogleClientSecret, existing.CloudPWAURL
		next.RemoteEnabled, next.RemotePort = existing.RemoteEnabled, existing.RemotePort
		if _, err := store.SaveSettings(next); err != nil {
			res.Warnings = append(res.Warnings, "settings not restored: "+err.Error())
		} else {
			res.SettingsRestored = true
		}
	}
	return res, nil
}

func ExportCSV(problems []model.Problem) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{
		"Problem", "Rating", "Contest", "Idx", "Held On", "Do By",
		"Status", "Solved On", "Time", "Source", "Tags", "Notes", "Key",
	})
	for _, p := range problems {
		timeStr := ""
		if p.TimeMinutes > 0 {
			timeStr = fmt.Sprintf("%d m", p.TimeMinutes)
		}
		_ = w.Write([]string{
			p.Name,
			strconv.Itoa(p.Rating),
			p.ContestName,
			p.Index,
			p.ContestDate,
			p.Deadline,
			p.Status,
			p.SolvedAt,
			timeStr,
			p.Source,
			strings.Join(p.Tags, ", "),
			p.Notes,
			p.Key,
		})
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

var (
	digitsRe = regexp.MustCompile(`\d+`)
	keyRe    = regexp.MustCompile(`^(\d+)#([A-Z0-9]+)$`)
)

func ImportProblemsCSV(store *db.Store, raw []byte, now time.Time) (model.ImportResult, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return model.ImportResult{}, fmt.Errorf("read CSV header: %w", err)
	}
	colIdx := make(map[string]int, len(header))
	for i, h := range header {
		colIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	get := func(row []string, names ...string) string {
		for _, n := range names {
			if idx, ok := colIdx[n]; ok && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
		}
		return ""
	}

	res := model.ImportResult{Warnings: []string{}}
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			res.Warnings = append(res.Warnings, "row read warning: "+err.Error())
			continue
		}
		key := strings.ToUpper(get(row, "key"))
		if key == "" {
			cid := get(row, "cid")
			idx := strings.ToUpper(get(row, "idx", "index"))
			if cid != "" && idx != "" {
				key = cid + "#" + idx
			}
		}
		m := keyRe.FindStringSubmatch(key)
		if len(m) != 3 {
			res.Skipped++
			continue
		}
		cid, _ := strconv.Atoi(m[1])
		idx := m[2]
		name := get(row, "problem", "problem name")
		if name == "" {
			name = key
		}
		rating, _ := strconv.Atoi(digitsRe.FindString(get(row, "rating")))
		timeMin, _ := strconv.Atoi(digitsRe.FindString(get(row, "time")))
		status := get(row, "status")
		if !model.IsValidStatus(status) {
			status = model.StatusTodo
		}
		source := get(row, "source")
		if source == "" {
			source = "Codeforces"
		}
		tagsRaw := get(row, "tags")
		tags := model.SplitList(tagsRaw)

		p := model.Problem{
			Key:         key,
			ContestID:   cid,
			Index:       idx,
			Name:        name,
			Rating:      rating,
			ContestName: get(row, "contest"),
			ContestDate: parseFlexibleDate(get(row, "held on", "contest date"), now),
			Deadline:    parseFlexibleDate(get(row, "do by", "deadline"), now),
			Status:      status,
			SolvedAt:    parseFlexibleTimestamp(get(row, "solved on"), now),
			TimeMinutes: timeMin,
			Source:      source,
			Tags:        tags,
			Notes:       get(row, "notes"),
		}
		if err := store.UpsertProblem(p); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %v", key, err))
			res.Skipped++
			continue
		}
		res.Imported++
	}
	return res, nil
}

func parseFlexibleDate(raw string, now time.Time) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for _, layout := range []string{"2006-01-02", "02 Jan 2006", "Jan 2, 2006", "2006/01/02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	for _, layout := range []string{"Mon, 02 Jan", "Mon, 2 Jan", "02 Jan", "2 Jan"} {
		if t, err := time.Parse(layout, s); err == nil {
			return time.Date(now.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location()).Format("2006-01-02")
		}
	}
	return ""
}

func parseFlexibleTimestamp(raw string, now time.Time) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, now.Location()); err == nil {
			return t.Format(time.RFC3339)
		}
	}
	for _, layout := range []string{"02 Jan, 15:04", "2 Jan, 15:04", "02 Jan 15:04"} {
		if t, err := time.ParseInLocation(layout, s, now.Location()); err == nil {
			return time.Date(now.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, now.Location()).Format(time.RFC3339)
		}
	}
	return ""
}
