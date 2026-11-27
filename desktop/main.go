package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/export"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/stats"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIconPNG []byte

func runSelfTest() error {
	tmpDir, err := os.MkdirTemp("", "upsolve-selftest-*")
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
	list, err := store.ListProblems()
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}
	deadlines := planner.PlanDeadlines(list, cfg, "", true, time.Now())
	if err := store.BulkUpdateDeadlines(deadlines); err != nil {
		return fmt.Errorf("plan: %w", err)
	}
	list, _ = store.ListProblems()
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
		StudyDate: time.Now().In(time.Local).Format("2006-01-02"),
		Minutes:   30,
	})
	if err != nil {
		return fmt.Errorf("add study session: %w", err)
	}
	topics, _ := store.ListStudyTopics()
	sessions, _ := store.ListStudySessions()
	st := stats.Compute(list, sessions, topics, cfg, "", time.Now())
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
	flag.Parse()

	if *showVersion {
		fmt.Printf("upsolve-tracker %s\n", model.AppVersion)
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

	store, err := db.Open("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open tracker database: %v\n", err)
		os.Exit(1)
	}

	winTheme := windows.Dark
	if cfg, err := store.GetSettings(); err == nil && cfg.Theme == "light" {
		winTheme = windows.Light
	}

	distFS, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load embedded assets: %v\n", err)
		os.Exit(1)
	}

	app := NewApp(store, appIconPNG)

	err = wails.Run(&options.App{
		Title:     "Upsolve Tracker",
		Width:     1180,
		Height:    720,
		MinWidth:  680,
		MinHeight: 480,
		AssetServer: &assetserver.Options{
			Assets: distFS,
		},
		BackgroundColour: &options.RGBA{R: 13, G: 17, B: 23, A: 255},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "upsolve_tracker_saif_sakib",
			OnSecondInstanceLaunch: app.onSecondInstanceLaunch,
		},
		Bind: []interface{}{
			app,
		},
		Linux: &linux.Options{
			Icon:                appIconPNG,
			ProgramName:         "upsolve-tracker",
			WebviewGpuPolicy:    linux.WebviewGpuPolicyOnDemand,
			WindowIsTranslucent: false,
		},
		Windows: &windows.Options{
			WebviewUserDataPath:  filepath.Join(store.DataDir(), "webview2"),
			Theme:                winTheme,
			DisablePinchZoom:     true,
			IsZoomControlEnabled: false,
			WindowClassName:      "UpsolveTrackerWindow",
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
