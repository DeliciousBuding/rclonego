package desktop

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/DeliciousBuding/rclonego/internal/core"
	"github.com/DeliciousBuding/rclonego/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func (s *nativeUI) view(c *ui.Context) {
	if runtime.GOOS != "darwin" {
		c.SetMenuPresentation(ui.PopoverMenus)
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		s.page = "settings"
	}
	if c.Shortcut(ui.Cmd, ui.KeyK) {
		s.commandOpen, s.commandQuery, s.commandIndex = true, "", 0
	}
	dark := s.appearance == "dark" || (s.appearance == "system" && c.Theme().Dark)
	t := modernTheme(dark, c.Preferences())
	p := paletteFor(t)
	c.Root().Background(ui.Transparent)
	ui.Themed(c, t).Fill().Background(ui.Transparent).Children(func() {
		// Windows' native caption cannot share a translucent content tint.
		// Use the same solid chrome there so focus and wallpaper do not
		// introduce a seam between the caption and sidebar.
		vibrant := runtime.GOOS != "windows" && c.Vibrancy() &&
			!c.Preferences().ReduceTransparency && !c.Preferences().HighContrast
		chrome, tint := windowChrome(t.Dark), ui.Hex("#f6f7f9").Alpha(0.42)
		if t.Dark {
			tint = ui.Hex("#161618").Alpha(0.46)
		}
		if vibrant && c.WindowActive() {
			chrome = tint
		}
		shell := ui.Column(c).Fill().Background(chrome)
		shell.Children(func() {
			if c.TitleBar().Height > 0 {
				s.titleBar(c)
			}
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
				s.sidebar(c, p)
				s.main(c, p)
			})
		})
		s.editOverlays(c)
		s.workflowOverlays(c)
		s.automationOverlays(c)
		s.cacheOverlays(c)
		s.commandPalette(c)
		s.fileOverlays(c)
		s.browserOverlay(c)
	})
}

func (s *nativeUI) titleBar(c *ui.Context) {
	bar := c.TitleBar()
	ui.Row(c).Height(max(52, bar.Height)).Shrink(0).
		Padding(0, bar.Right+16, 0, max(20, bar.Left+12)).Gap(8).
		DragWindow().Children(func() {
		ui.Icon(c, appMark).FontSize(17).TextColor(c.Theme().Accent)
		ui.Text(c, "RcloneGo").FontSize(14).FontWeight(600)
		ui.Spacer(c)
		s.navigationCommands(c)
	})
}

func (s *nativeUI) navigationCommands(c *ui.Context) {
	t := c.Theme()
	p := paletteFor(t)
	shortcutHint := "Ctrl+K"
	if runtime.GOOS == "darwin" {
		shortcutHint = "⌘K"
	}
	inTitleBar := c.TitleBar().Height > 0
	command := ui.ButtonBase(c.Key("commands")).Height(30).Padding(0, 8).Gap(6).
		Radius(radiusMD).Role(ui.RoleButton).Label(text(c, "搜索命令")).
		Tooltip(text(c, "搜索命令")+" ("+shortcutHint+")").
		KeyShortcuts(ui.Cmd, ui.KeyK).
		Background(t.Surface.Alpha(0.75)).Border(1, p.borderSubtle).
		OnClick(func() { s.commandOpen, s.commandQuery, s.commandIndex = true, "", 0 })
	if !inTitleBar {
		command.Grow(1).MinWidth(0)
	}
	if command.Hovered() {
		command.Background(t.SurfaceHover)
	}
	if command.Pressed() {
		command.Background(t.SurfacePressed)
	}
	command.Children(func() {
		ui.Icon(c, iconSearch).FontSize(14).TextColor(t.TextMuted)
		ui.Text(c, text(c, "搜索命令")).Grow(1).MinWidth(0).FontSize(12).TextColor(t.TextMuted).SingleLine()
		if inTitleBar {
			ui.Text(c, shortcutHint).FontSize(10).TextColor(t.TextMuted.Alpha(0.8)).SingleLine()
		}
	})
	iconButton(c.Key("refresh"), iconRefresh, "刷新状态").OnClick(func() {
		s.app.RefreshRuntime()
		go s.refresh(context.Background(), true)
	}).Disabled(s.busy)
}

func (s *nativeUI) sidebar(c *ui.Context, p surfacePalette) {
	t := c.Theme()
	// Unselected items use muted icons so only the active view carries accent weight.
	unselectedTheme := *t
	unselectedTheme.Accent = t.TextMuted
	unselectedTheme.AccentText = t.Text

	selectedTheme := *t
	selectedTheme.AccentText = t.Text

	queued := 0
	for _, job := range s.jobs {
		if job.Status == "pending" || job.Status == "running" || job.Status == "handoff" {
			queued++
		}
	}
	side := ui.Column(c).Width(208).Shrink(0).FillHeight().Background(ui.Transparent)
	side.Children(func() {
		if c.TitleBar().Height == 0 {
			ui.Row(c).Height(48).Shrink(0).Padding(0, 12).Gap(6).Children(func() {
				s.navigationCommands(c)
			})
		}
		ui.Sidebar(c.Key("navigation"), &s.page, func() {
			for _, item := range []struct {
				id, label string
				icon      *ui.SVG
			}{
				{"overview", "总览", iconOverview},
				{"queue", "任务队列", iconQueue},
				{"workflows", "工作流", iconWorkflow},
				{"automations", "自动任务", iconSchedule},
				{"mounts", "盘符映射", iconMounts},
				{"files", "文件", iconFolder},
				{"remotes", "云端账户", iconRemotes},
				{"resources", "运行与资源", iconResources},
			} {
				active := s.page == item.id
				itemTheme := &unselectedTheme
				if active {
					itemTheme = &selectedTheme
				}
				ui.Themed(c, itemTheme).Background(ui.Transparent).Children(func() {
					weight := 500
					if active {
						weight = 600
					}
					entry := ui.SidebarItem(c, item.id, item.icon, text(c, item.label)).
						Height(34).Padding(0, 10).Radius(radiusMD).FontWeight(weight)
					entry.OnClick(func() { s.fileOperationFocus = false })
					if active {
						entry.Background(p.navSelected)
					}
					if item.id == "queue" && queued > 0 {
						entry.Children(func() {
							ui.Badge(c, fmt.Sprint(queued)).FontFeatures("tnum")
						})
					}
				})
			}
		}).Grow(1).Padding(8, 12).Gap(3).Background(ui.Transparent).Label(text(c, "主导航"))
		ui.Sidebar(c.Key("preferences-navigation"), &s.page, func() {
			active := s.page == "settings"
			itemTheme := &unselectedTheme
			if active {
				itemTheme = &selectedTheme
			}
			ui.Themed(c, itemTheme).Background(ui.Transparent).Children(func() {
				entry := ui.SidebarItem(c, "settings", iconSettings, text(c, "设置")).
					Height(34).Padding(0, 10).Radius(radiusMD).FontWeight(500)
				if active {
					entry.Background(p.navSelected).FontWeight(600)
				}
			})
		}).Padding(8, 12).Background(ui.Transparent)
		ui.Column(c).Padding(8, 16, 16, 16).Children(func() {
			dotColor := t.Success
			label := text(c, "本地服务已连接")
			if s.health.Code != "" && !s.health.Ready {
				dotColor = t.Warning
				label = text(c, "服务需要处理")
			}
			indicator := ui.ButtonBase(c.Key("service-indicator")).Padding(4, 6).Gap(6).Radius(radiusSM).
				Label(label).Tooltip(s.api).OnClick(func() { s.page = "resources" })
			if indicator.Hovered() {
				indicator.Background(t.SurfaceHover)
			}
			indicator.Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(dotColor)
				ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine()
			})
		})
	})
}

func (s *nativeUI) setAppearance(mode string) {
	if !core.ValidAppearance(mode) {
		return
	}
	s.appearance = mode
	s.appearanceChoice = appearanceLabel(mode)
	mygo.Theme.SetSource(mygo.ThemeSource(mode))
	updateNativeFrame(s.win)
	s.run(locales.Text("保存外观"), func() error {
		return s.app.SaveSettings(core.SettingsRequest{Appearance: &mode})
	})
}

func (s *nativeUI) main(c *ui.Context, p surfacePalette) {
	t := c.Theme()
	pane := ui.Column(c).Grow(1).MinWidth(0).FillHeight()
	pane.Children(func() {
		top := float32(0)
		if c.TitleBar().Height == 0 {
			top = 12
		}
		body := ui.Column(c).Grow(1).MinHeight(0).Padding(22, 26, 22, 26).Gap(16).
			Radius(radiusLG).Margin(top, 12, 8, 0).Background(t.Background).
			Border(1, p.borderSubtle).
			InsetShadow(0, 1, 0, 0, p.insetTop)
		body.Children(func() {
			if s.notice != "" && s.isError && !s.hasOpenModal() {
				ui.Row(c).Shrink(0).Padding(10, 12).Gap(10).Radius(radiusMD).
					Background(t.Danger.Alpha(0.08)).Border(1, t.Danger.Alpha(0.22)).
					AlignItems(ui.Start).Children(func() {
					ui.Icon(c, iconWarning).FontSize(16).TextColor(t.Danger)
					ui.Text(c, s.notice).Grow(1).MinWidth(0).FontSize(12).TextColor(t.Danger).
						MaxLines(3).Tooltip(s.notice).Selectable()
					iconButton(c.Key("dismiss-error"), iconClose, "关闭错误提示").OnClick(func() {
						s.notice, s.isError = "", false
					})
				})
			}
			switch s.page {
			case "remotes":
				s.remotesPage(c)
			case "mounts":
				s.mountsPage(c)
			case "files":
				s.filesPage(c)
			case "queue":
				s.queuePage(c)
			case "workflows":
				s.workflowsPage(c)
			case "automations":
				s.automationsPage(c)
			case "resources":
				s.resourcesPage(c)
			case "settings":
				s.settingsPage(c)
			default:
				s.overviewPage(c)
			}
		})
		s.statusBar(c)
		if s.busy && s.notice != "" && !s.isError {
			ui.Overlay(c, func() {
				toast := ui.Row(c).Absolute().Bottom(28).Right(28).Padding(9, 14).Gap(8).
					Radius(10).Background(p.elevated).Border(1, t.Border).
					Shadow(0, 6, 20, 0, p.shadowOuter).Role(ui.RoleStatus)
				if !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
					toast.Material(glass.Glass{})
				}
				toast.Children(func() {
					ui.Spinner(c).Size(14, 14)
					ui.Text(c, s.notice).FontSize(12)
				})
			})
		} else if s.notice != "" && !s.isError && time.Now().Before(s.noticeUntil) {
			ui.Overlay(c, func() {
				toast := ui.Row(c).Absolute().Bottom(28).Right(28).Padding(9, 14).Gap(8).
					Radius(10).Background(p.elevated).Border(1, t.Border).
					Shadow(0, 6, 20, 0, p.shadowOuter).Role(ui.RoleStatus)
				if !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
					toast.Material(glass.Glass{})
				}
				toast.Children(func() {
					ui.Icon(c, iconCheck).FontSize(14).TextColor(t.Success)
					ui.Text(c, s.notice).FontSize(12)
				})
			})
		}
	})
}

func (s *nativeUI) hasOpenModal() bool {
	return s.showJobForm || s.editingMount || s.showRemoteForm || s.handoffUI.open ||
		s.showStorageDetails || s.showAbout || s.showLicenses || s.commandOpen ||
		s.workflowUI.editorOpen || s.workflowUI.report != nil ||
		s.automationUI.open || s.cacheUI.open || s.cacheUI.offlineOpen ||
		s.filesUI.actionOpen || s.filesUI.previewOpen || s.browserUI.open
}

func appearanceLabel(mode string) string {
	return map[string]string{"light": "浅色", "dark": "深色", "system": "跟随系统"}[mode]
}

func (s *nativeUI) pageTitle() (string, string) {
	switch s.page {
	case "automations":
		return "自动任务", "目录变化与周期计划，共用任务队列"
	case "workflows":
		return "工作流", "保存定义，重复执行，查看结果"
	case "remotes":
		return "云端账户", "管理 rclone 账户与授权"
	case "mounts":
		return "盘符映射", "管理本机可用的云端目录"
	case "queue":
		return "任务队列", "查看传输、校验和授权任务"
	case "resources":
		return "运行与资源", "rclone 参数与资源占用"
	case "settings":
		return "设置", "外观、语言与应用偏好"
	default:
		return "总览", "查看当前运行状态"
	}
}
