package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/export"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/pill"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/stats"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIconPNG []byte

func runSelfTest() error {
	tmpDir, err := os.MkdirTemp("", "copperlit-selftest-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	store, err := db.Open(tmpDir)
	if err != nil {
		return fmt.Errorf("db open: %w", err)
	}
	defer store.Close()

	sample := model.Problem{
		Key:         "2042#C",
		ContestID:   2042,
		Index:       "C",
		Name:        "Competitive Fishing",
		Rating:      1800,
		ContestName: "Educational Round 172",
		ContestDate: "2024-12-02",
		Status:      model.StatusTodo,
		Source:      "Codeforces",
		Tags:        []string{"greedy"},
	}
	if _, err := store.InsertProblemsIgnore([]model.Problem{sample}); err != nil {
		return fmt.Errorf("insert: %w", err)
	}
	cfg, err := store.GetSettings()
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	planNow := time.Now()
	if _, err := store.ScheduleDeadlines(cfg, "", planner.ScheduleAll, planNow); err != nil {
		return fmt.Errorf("plan: %w", err)
	}
	list, err := store.ListProblems()
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}
	if len(list) != 1 || list[0].Deadline != planNow.AddDate(0, 0, 1).Format("2006-01-02") {
		return fmt.Errorf("expected the plan to start tomorrow")
	}
	topic, err := store.CreateStudyTopic("Backend Study Test", "Engineering", "#38bdf8")
	if err != nil {
		return fmt.Errorf("create study topic: %w", err)
	}
	sess, err := store.AddStudySession(model.StudySession{
		Kind:      model.TimerKindTopic,
		RefKey:    topic.ID,
		Title:     topic.Name,
		Category:  topic.Category,
		Color:     topic.Color,
		StudyDate: planNow.Format("2006-01-02"),
		Minutes:   30,
	})
	if err != nil {
		return fmt.Errorf("add study session: %w", err)
	}
	topics, err := store.ListStudyTopics()
	if err != nil {
		return fmt.Errorf("list study topics: %w", err)
	}
	sessions, err := store.ListStudySessions()
	if err != nil {
		return fmt.Errorf("list study sessions: %w", err)
	}
	st := stats.Compute(list, sessions, topics, cfg, "", planNow)
	if st.Pending != 1 {
		return fmt.Errorf("expected 1 pending, got %d", st.Pending)
	}
	if st.StudiedTodayMin < 30 || sess.ID == 0 {
		return fmt.Errorf("expected >=30m studied today, got %d", st.StudiedTodayMin)
	}
	if _, err := export.ExportJSON(store); err != nil {
		return fmt.Errorf("export json: %w", err)
	}
	return nil
}

func main() {
	showVersion := flag.Bool("version", false, "Print version and exit")
	selfTest := flag.Bool("self-test", false, "Run local database, planner, and stats self-test and exit")
	windowProcess := flag.Bool("desktop-window", false, "Internal desktop window process")
	pillProcess := flag.Bool("timer-pill", false, "Internal click-through timer pill process")
	flag.Parse()

	if *showVersion {
		fmt.Printf("copperlit %s\n", model.AppVersion)
		return
	}
	if *selfTest {
		if err := runSelfTest(); err != nil {
			fmt.Fprintf(os.Stderr, "SELF-TEST FAILED: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("OK")
		return
	}
	if *pillProcess {
		if err := pill.RunProcess(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := runPlatformDesktop(*windowProcess); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
