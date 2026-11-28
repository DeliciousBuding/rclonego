package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (s *nativeUI) statusBar(c *ui.Context) {
	t := c.Theme()
	waiting, failed := 0, 0
	for _, job := range s.jobs {
		if job.Status == "pending" {
			waiting++
		}
		if job.Status == "failed" || job.Status == "interrupted" {
			failed++
		}
	}
	ui.Row(c).Height(28).Shrink(0).Padding(0, 20, 0, 24).Gap(8).Children(func() {
		label := "引擎就绪"
		color := t.Success
		if s.version == "" {
			label = "引擎未就绪"
			color = t.Warning
		}
		engineBtn := ui.ButtonBase(c.Key("engine-status")).Padding(3, 6).Radius(radiusSM).Label(text(c, "查看引擎状态")).Tooltip(s.version).Gap(5).OnClick(func() {
			s.page, s.showEngineSettings = "settings", true
		})
		if engineBtn.Hovered() {
			engineBtn.Background(t.SurfaceHover)
		}
		engineBtn.Children(func() {
			ui.Icon(c, iconEngine).FontSize(12).TextColor(color)
			ui.Text(c, text(c, label)).FontSize(11).TextColor(t.TextMuted)
		})
		if active := s.activeJob(); active != nil {
			if active.Status == "handoff" {
				ui.Text(c, text(c, "旧客户端执行中")).FontSize(11).TextColor(t.TextMuted)
			}
			numericText(c, fmt.Sprintf("· %.2f MiB/s", active.Speed/1048576)).FontSize(11).TextColor(t.TextMuted)
		}
		ui.Spacer(c)
		if failed > 0 {
			attentionBtn := ui.ButtonBase(c.Key("attention")).Padding(3, 6).Radius(radiusSM).Label(text(c, "查看需要处理的任务")).Gap(5).OnClick(func() { s.page, s.fileOperationFocus = "queue", false })
			if attentionBtn.Hovered() {
				attentionBtn.Background(t.SurfaceHover)
			}
			attentionBtn.Children(func() {
				ui.Icon(c, iconWarning).FontSize(12).TextColor(t.Warning)
				numericText(c, fmt.Sprintf(text(c, "%d 项需要处理"), failed)).FontSize(11).TextColor(t.Warning)
			})
		}
		label = fmt.Sprintf(text(c, "%d 项等待"), waiting)
		if s.paused {
			label = text(c, "队列已暂停 · ") + label
		}
		queueBtn := ui.ButtonBase(c.Key("queue-status")).Padding(3, 6).Radius(radiusSM).Label(text(c, "查看队列")).Tooltip(text(c, "打开任务队列")).OnClick(func() { s.page, s.fileOperationFocus = "queue", false })
		if queueBtn.Hovered() {
			queueBtn.Background(t.SurfaceHover)
		}
		queueBtn.Children(func() {
			numericText(c, label).FontSize(11).TextColor(t.TextMuted)
		})
	})
}
