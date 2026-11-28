package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DeliciousBuding/rclonego/internal/core"
	"github.com/egoist/mygo/plugins/render"
	"github.com/egoist/mygo/ui"
)

type visualScene struct {
	name   string
	page   string
	dark   bool
	locale string
	setup  func(*nativeUI)
}

func syntheticVisualModel(t *testing.T, dark bool) *nativeUI {
	t.Helper()
	model := New(testApp(t), "http://127.0.0.1:41907")
	model.version = "rclone v1.76.0"
	model.appearance = "light"
	if dark {
		model.appearance = "dark"
	}
	model.appearanceChoice = appearanceLabel(model.appearance)
	model.health = core.ServiceHealth{Ready: true, Code: "ready", Message: "Task state is available"}
	model.lastUpdated = time.Date(2026, 6, 15, 12, 0, 0, 0, time.Local)
	model.remotes = []core.RemoteInfo{
		{Name: "Personal Drive", Type: "drive"},
		{Name: "Work OneDrive", Type: "onedrive"},
		{Name: "Shared Dropbox", Type: "dropbox"},
	}
	model.mounts = []core.MountView{
		{MountConfig: core.MountConfig{ID: "m1", Name: "Personal archive", Remote: "Personal Drive:Archive", Drive: "X:"}, Running: true, Owned: true, DriveAvailable: true, PID: 1201},
		{MountConfig: core.MountConfig{ID: "m2", Name: "Work documents", Remote: "Work OneDrive:Documents", Drive: "Y:"}, Running: true, Owned: true, DriveAvailable: true, PID: 1202},
		{MountConfig: core.MountConfig{ID: "m3", Name: "Shared projects", Remote: "Shared Dropbox:Projects", Drive: "Z:"}, Running: true, Owned: true, DriveAvailable: true, PID: 1203},
	}
	model.jobs = []core.Job{
		{
			ID: "job-active-01", Name: "Photo archive · 2025", Operation: "copy", Status: "running",
			Source: "/sample/Photos/2025", Destination: "Personal Drive:Photos/2025",
			WorkflowID: "wf-photos", WorkflowStep: 2, WorkflowSize: 3,
			WorkflowTotalBytes: 1000 << 30, WorkflowInitialBytes: 100 << 30,
			Bytes: 564 << 30, TotalBytes: 640 << 30, Speed: 3.28 * 1024 * 1024,
			FilesDone: 14262, FilesTotal: 24274, Transfers: 2, Checkers: 4, ChunkSize: "16M", BufferSize: "8M",
			ActiveFiles: []core.RCTransfer{
				{Name: "2025-summer/IMG_4021.JPG", Bytes: 12 << 20, Size: 18 << 20, Speed: 1.94 * 1024 * 1024, SrcFs: "/sample/Photos/2025", DstFs: "Personal Drive:Photos/2025"},
				{Name: "2025-summer/IMG_4022.JPG", Bytes: 6 << 20, Size: 16 << 20, Speed: 1.34 * 1024 * 1024, SrcFs: "/sample/Photos/2025", DstFs: "Personal Drive:Photos/2025"},
			},
			CreatedAt: model.lastUpdated.Add(-20 * time.Minute),
		},
		{
			ID: "job-pending-01", Name: "Work documents", Operation: "copy", Status: "pending", Position: 2,
			Source: "/sample/Work", Destination: "Work OneDrive:Documents",
			CreatedAt: model.lastUpdated.Add(-15 * time.Minute),
		},
		{
			ID: "job-pending-02", Name: "Shared project files", Operation: "check", Status: "pending", Position: 3,
			Source: "/sample/Projects", Destination: "Shared Dropbox:Projects",
			CreatedAt: model.lastUpdated.Add(-10 * time.Minute),
		},
		{
			ID: "job-done-01", Name: "Photo archive · 2024", Operation: "copy", Status: "completed", Position: 1,
			Source: "/sample/Photos/2024", Destination: "Personal Drive:Photos/2024",
			Bytes: 120 << 30, TotalBytes: 120 << 30,
			CreatedAt: model.lastUpdated.Add(-2 * time.Hour),
		},
	}
	model.activity = core.ActivityStatus{
		Available: true,
		Stats:     core.JobStats(model.jobs[0]),
	}
	model.activitySpeeds = []float64{
		2.85 * 1048576, 2.98 * 1048576, 3.12 * 1048576, 3.05 * 1048576,
		3.21 * 1048576, 3.30 * 1048576, 3.24 * 1048576, 3.34 * 1048576,
		3.29 * 1048576, 3.36 * 1048576, 3.31 * 1048576, 3.28 * 1048576,
	}
	model.jobSpeeds[model.jobs[0].ID] = append([]float64(nil), model.activitySpeeds...)
	model.resources = core.ResourceSnapshot{
		UpdatedAt:   model.lastUpdated,
		LogicalCPUs: 8,
		Goroutines:  14,
		Processes: []core.ProcessResource{
			{PID: 1000, Name: "rclone.exe", CPUPercent: 0.4, CPUAvailable: true, MemoryBytes: 96 << 20, MemoryAvailable: true, Threads: 24},
		},
	}
	return model
}

func TestRenderVisualSnapshots(t *testing.T) {
	update := os.Getenv("RCLONEGO_UPDATE_SCREENSHOTS") == "1"
	if !update {
		// Lightweight dark/light visual hierarchy smoke check in normal tests.
		model := syntheticVisualModel(t, true)
		img, err := render.Still(render.Composition{
			Width: 1280, Height: 760, Scale: 1, Frames: 2, FPS: 60, Dark: true, Locale: "en",
			View: func(c *ui.Context, _ render.Frame) { model.view(c) },
		}, 1, render.Options{Renderer: render.Auto})
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 1280 || img.Bounds().Dy() != 760 {
			t.Fatalf("unexpected render dimensions: %v", img.Bounds())
		}
		// Verify dark mode canvas is slightly lighter than outer chrome.
		chrome := img.RGBAAt(20, 300)
		canvas := img.RGBAAt(500, 300)
		if int(canvas.R)+int(canvas.G)+int(canvas.B) <= int(chrome.R)+int(chrome.G)+int(chrome.B) {
			t.Fatalf("dark canvas should rise slightly above chrome: chrome=%v canvas=%v", chrome, canvas)
		}
		return
	}

	outDir := filepath.Join("..", "..", "assets", "screenshots")
	mod := time.Date(2026, 6, 14, 16, 40, 0, 0, time.Local)
	scenes := []visualScene{
		{name: "overview-dark.png", page: "overview", dark: true, locale: "zh-Hans"},
		{name: "queue-light.png", page: "queue", dark: false, locale: "zh-Hans"},
		{
			name: "files-dark.png", page: "files", dark: true, locale: "en",
			setup: func(m *nativeUI) {
				m.filesUI.open = true
				m.filesUI.selected = -1
				m.filesUI.path = "Personal Drive:Documents"
				m.filesUI.result = core.BrowseResult{
					Path:   "Personal Drive:Documents",
					Parent: "Personal Drive:",
					Entries: []core.DirectoryEntry{
						{Name: "Artwork", Path: "Personal Drive:Documents/Artwork", IsDir: true, ModTime: &mod},
						{Name: "Reports", Path: "Personal Drive:Documents/Reports", IsDir: true, ModTime: &mod},
						{Name: "Brief.md", Path: "Personal Drive:Documents/Brief.md", Size: 1000, ModTime: &mod},
						{Name: "Budget.xlsx", Path: "Personal Drive:Documents/Budget.xlsx", Size: 4200, ModTime: &mod},
						{Name: "Notes.txt", Path: "Personal Drive:Documents/Notes.txt", Size: 7380, ModTime: &mod},
						{Name: "Overview.pdf", Path: "Personal Drive:Documents/Overview.pdf", Size: 10650, ModTime: &mod},
						{Name: "Presentation.pptx", Path: "Personal Drive:Documents/Presentation.pptx", Size: 13820, ModTime: &mod},
						{Name: "Reference.png", Path: "Personal Drive:Documents/Reference.png", Size: 17000, ModTime: &mod},
						{Name: "Schedule.csv", Path: "Personal Drive:Documents/Schedule.csv", Size: 20170, ModTime: &mod},
						{Name: "Summary.docx", Path: "Personal Drive:Documents/Summary.docx", Size: 23450, ModTime: &mod},
						{Name: "Welcome.txt", Path: "Personal Drive:Documents/Welcome.txt", Size: 26620, ModTime: &mod},
						{Name: "Workflow.json", Path: "Personal Drive:Documents/Workflow.json", Size: 29800, ModTime: &mod},
					},
				}
			},
		},
		{name: "accounts-light.png", page: "remotes", dark: false, locale: "en"},
		{name: "settings-light.png", page: "settings", dark: false, locale: "zh-Hans"},
		{name: "resources-light.png", page: "resources", dark: false, locale: "zh-Hans"},
	}

	for _, scene := range scenes {
		model := syntheticVisualModel(t, scene.dark)
		model.page = scene.page
		if scene.setup != nil {
			scene.setup(model)
		}
		img, err := render.Still(render.Composition{
			Width: 1920, Height: 1140, Scale: 1.5, Frames: 2, FPS: 60,
			Dark: scene.dark, Locale: scene.locale,
			View: func(c *ui.Context, _ render.Frame) { model.view(c) },
		}, 1, render.Options{Renderer: render.Auto})
		if err != nil {
			t.Fatalf("render %s: %v", scene.name, err)
		}
		file, err := os.Create(filepath.Join(outDir, scene.name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(file, img); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
