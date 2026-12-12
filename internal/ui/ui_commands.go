package desktop

import (
	"strings"

	"github.com/DeliciousBuding/rclonego/internal/core"
	"github.com/DeliciousBuding/rclonego/locales"
	"github.com/egoist/mygo/ui"
)

type desktopCommand struct {
	label string
	icon  *ui.SVG
	run   func()
}

func commandMatches(label, query, language string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	for _, locale := range []string{language, "en", "zh-Hans"} {
		if strings.Contains(strings.ToLower(locales.TextIn(locale, label)), query) {
			return true
		}
	}
	return false
}

func (s *nativeUI) commands() []desktopCommand {
	queueLabel, queueIcon := "暂停队列", iconPause
	nextPaused := true
	if s.paused {
		queueLabel, queueIcon = "继续队列", iconPlay
		nextPaused = false
	}
	result := []desktopCommand{
		{"新建任务", iconPlus, func() { s.beginJobForm(nil) }},
		{"新建工作流", iconWorkflow, func() { s.beginWorkflowEditor(core.WorkflowDefinition{}, false) }},
		{queueLabel, queueIcon, func() {
			paused := nextPaused
			s.run(locales.Text("更新队列"), func() error { return s.app.SetPaused(paused) })
		}},
		{"添加映射…", iconMounts, func() { s.page = "mounts"; s.beginMountEdit(core.MountConfig{}) }},
		{"添加自动任务…", iconSchedule, func() { s.page = "automations"; s.beginAutomation(core.Automation{}) }},
		{"管理引擎", iconEngine, func() { s.page, s.showEngineSettings = "settings", true }},
	}
	for _, page := range []struct {
		id, label string
		icon      *ui.SVG
	}{
		{"overview", "总览", iconOverview}, {"queue", "任务队列", iconQueue},
		{"workflows", "工作流", iconWorkflow}, {"mounts", "盘符映射", iconMounts},
		{"automations", "自动任务", iconSchedule},
		{"remotes", "云端账户", iconRemotes}, {"resources", "运行与资源", iconResources},
		{"files", "文件", iconFolder},
		{"settings", "设置", iconSettings},
	} {
		id := page.id
		result = append(result, desktopCommand{page.label, page.icon, func() { s.page, s.fileOperationFocus = id, false }})
	}
	return result
}

func (s *nativeUI) commandPalette(c *ui.Context) {
	ui.DialogBase(c.Key("command-palette"), &s.commandOpen, func(backdrop, panel ui.Element) {
		t := c.Theme()
		styleDialogSurface(c, backdrop, panel, 480)
		panel.MaxHeightPercent(80).Padding(16).Gap(8)
		search := ui.SearchField(c.Key("command-search"), &s.commandQuery).AutoFocus().Placeholder(text(c, "搜索页面与操作…")).Label(text(c, "搜索命令"))
		var matches []desktopCommand
		for _, command := range s.commands() {
			if commandMatches(command.label, s.commandQuery, c.Locale()) {
				matches = append(matches, command)
			}
		}
		if len(matches) == 0 {
			ui.Text(c, text(c, "没有匹配的命令")).FontSize(12).TextColor(t.TextMuted)
			return
		}
		// Reveal only on keyboard navigation or edits; leave manual scrolling alone.
		reveal := search.Changed()
		if reveal {
			s.commandIndex = 0
		}
		if c.Shortcut(0, ui.KeyDown) {
			reveal = true
			s.commandIndex = (s.commandIndex + 1) % len(matches)
		}
		if c.Shortcut(0, ui.KeyUp) {
			reveal = true
			s.commandIndex = (s.commandIndex + len(matches) - 1) % len(matches)
		}
		s.commandIndex = min(max(s.commandIndex, 0), len(matches)-1)
		activate := func(command desktopCommand) { s.commandOpen = false; command.run() }
		if search.Submitted() || c.Shortcut(0, ui.KeyEnter) {
			activate(matches[s.commandIndex])
			return
		}
		contentScroll(c).MaxHeight(360).Gap(2).Children(func() {
			for i, command := range matches {
				button := ui.ButtonBase(c.Key(command.label)).FillWidth().Height(34).Padding(0, 10).Gap(10).Radius(radiusMD).
					Role(ui.RoleButton).Label(text(c, command.label)).
					OnClick(func() { activate(command) })
				if i == s.commandIndex {
					button.Background(paletteFor(t).navSelected)
					if reveal {
						button.ScrollIntoView()
					}
				} else if button.Hovered() {
					button.Background(t.SurfaceHover)
				}
				button.Children(func() {
					iconColor := t.TextMuted
					if i == s.commandIndex {
						iconColor = t.Accent
					}
					ui.Icon(c, command.icon).FontSize(16).TextColor(iconColor)
					ui.Text(c, text(c, command.label)).Grow(1).MinWidth(0).FontSize(13).SingleLine()
					if i == s.commandIndex {
						ui.Text(c, "↵").FontSize(11).TextColor(t.TextMuted)
					}
				})
			}
		})
	})
}
