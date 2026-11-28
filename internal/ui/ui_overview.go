package desktop

import (
	"fmt"
	"github.com/DeliciousBuding/rclonego/internal/core"
	"github.com/DeliciousBuding/rclonego/locales"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (s *nativeUI) overviewPage(c *ui.Context) {
	t := c.Theme()
	contentScroll(c).Grow(1).Gap(24).Children(func() {
		s.activityCard(c)
		ui.Divider(c)
		ui.Row(c).Gap(32).AlignItems(ui.Stretch).Children(func() {
			s.activeMountCard(c).Basis(0).Grow(1).MinWidth(0)
			s.recentJobCard(c).Basis(0).Grow(1).MinWidth(0)
		})
		ui.Row(c).Gap(8).Padding(4, 0).Children(func() {
			ui.Text(c, fmt.Sprintf(text(c, "%d 个云端账户"), len(s.remotes))).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, "·").TextColor(t.TextMuted)
			brandIcon(c, rcloneLogo, 14).Label("rclone")
			ui.Text(c, core.ValueOr(s.version, text(c, "正在连接 rclone…"))).
				FontSize(11).TextColor(t.TextMuted)
			ui.Spacer(c)
			if !s.lastUpdated.IsZero() {
				ui.Text(c, text(c, "更新于 ")+s.lastUpdated.Format("15:04:05")).FontSize(11).TextColor(t.TextMuted)
			}
		})
	})
}

func (s *nativeUI) activityCard(c *ui.Context) {
	t := c.Theme()
	active := s.activeJob()
	ui.Column(c).Gap(18).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			ui.Box(c).Size(40, 40).Radius(11).Background(t.Accent.Alpha(0.08)).
				Center().Children(func() {
				if kind := s.activityProvider(active); kind != "" {
					remoteLogo(c, kind, 26)
				} else {
					ui.Icon(c, appMark).FontSize(26).TextColor(t.Accent)
				}
			})
			ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
				title := text(c, "传输总览")
				for _, job := range s.jobs {
					if job.Status == "running" || job.Status == "handoff" {
						title = job.Name
						break
					}
				}
				for _, external := range s.external {
					if active == nil && external.Available {
						title = external.Name
						break
					}
				}
				ui.Text(c, title).FontSize(22).FontWeight(600).SingleLine().Tooltip(title)
				phase := s.activityPhase(c.Locale())
				ui.Row(c).Gap(10).MinWidth(0).Children(func() {
					ui.Text(c, phase).Grow(1).MinWidth(0).FontSize(12).TextColor(t.TextMuted).SingleLine().Tooltip(phase)
					if active != nil && active.Status == "handoff" {
						ui.Text(c, text(c, "旧客户端执行中")).Shrink(0).FontSize(10).TextColor(t.TextMuted).
							Tooltip(text(c, "旧客户端执行中 · 完成当前步骤后接管"))
					} else if active == nil && s.activity.Available {
						ui.Text(c, text(c, "外部观察")).Shrink(0).FontSize(10).TextColor(t.TextMuted).
							Tooltip(text(c, "外部观察 · 操作与最终结果由原客户端负责"))
					}
				})
			})
			label, color := "正在连接", t.TextMuted
			if s.activity.Available && s.activity.Stats != nil {
				switch {
				case s.activity.Stats.FatalError:
					label, color = "上传失败", t.Danger
				case active != nil && len(active.CheckingFiles) > 0:
					label, color = "正在比对", t.Accent
				case len(s.activity.Stats.Transferring) > 0:
					label, color = "正在上传", t.Accent
				default:
					label = "等待传输"
				}
			} else if !s.lastUpdated.IsZero() {
				label = "空闲"
				if s.paused {
					label = "队列已暂停"
					color = t.Warning
				}
				if s.version == "" {
					label = "引擎未就绪"
					color = t.Warning
				}
			}
			statusDot(c, label, color)
			if active != nil {
				iconButton(c.Key("overview-active-details"), iconArrow, "查看活动任务详情").OnClick(func() {
					s.page = "queue"
					s.loadLog(active.ID)
				})
			}
		})
		if !s.activity.Available || s.activity.Stats == nil {
			if s.version == "" && !s.lastUpdated.IsZero() {
				emptyState(c, iconEngine, "引擎未就绪", "打开设置下载推荐版本，或选择本机已安装的 rclone 引擎。", func() {
					actionButton(c.Key("overview-setup-engine"), iconSettings, "管理引擎", true).OnClick(func() {
						s.page, s.showEngineSettings = "settings", true
					})
				})
			} else if len(s.remotes) == 0 && !s.lastUpdated.IsZero() {
				emptyState(c, iconRemotes, "暂无活动传输", "添加云端账户或直接创建本机传输任务。", func() {
					actionButton(c.Key("overview-add-account"), iconPlus, "添加账户…", true).OnClick(func() { s.page = "remotes" })
					actionButton(c.Key("overview-new-job"), iconQueue, "新建任务…", false).OnClick(func() { s.beginJobForm(nil) })
				})
			} else {
				emptyState(c, iconQueue, "暂无活动传输", "任务开始后，这里会显示真实进度和速度。", func() {
					actionButton(c.Key("overview-new-job"), iconPlus, "新建任务…", false).OnClick(func() { s.beginJobForm(nil) })
					actionButton(c.Key("overview-open-files"), iconFolder, "浏览文件", false).OnClick(func() { s.page = "files" })
				})
			}
			return
		}
		st := s.activity.Stats
		doneBytes, totalBytes, workflow := workflowProgress(s.jobs, active)
		progress := progressValue(st.Bytes, st.TotalBytes)
		if workflow {
			progress = progressValue(doneBytes, totalBytes)
		}
		ui.Row(c).Gap(32).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(12).Children(func() {
				ui.Row(c).AlignItems(ui.Baseline).Gap(6).Children(func() {
					pct := "—"
					if progress >= 0 {
						pct = fmt.Sprintf("%.1f", progress*100)
					}
					numericText(c, pct).FontSize(36).FontWeight(500).LetterSpacing(-0.8)
					ui.Text(c, "%").FontSize(17).TextColor(t.TextMuted)
					ui.Spacer(c)
					caption := "当前阶段"
					if workflow {
						caption = "整批进度"
					}
					ui.Text(c, text(c, caption)).FontSize(11).TextColor(t.TextMuted)
				})
				ui.Progress(c, progress).Height(4).Radius(2).Label(text(c, "当前阶段上传进度"))
				progressText := formatBytes(st.Bytes) + " / " + formatBytes(st.TotalBytes)
				if workflow {
					progressText = formatBytes(doneBytes) + " / " + formatBytes(totalBytes)
				}
				numericText(c, progressText).
					FontSize(12).TextColor(t.TextMuted)
				if workflow {
					caption := fmt.Sprintf(text(c, "当前阶段 %s / %s · 第 %d / %d 步"), formatBytes(st.Bytes), formatBytes(st.TotalBytes), active.WorkflowStep, active.WorkflowSize)
					if st.TotalBytes > 0 {
						caption += fmt.Sprintf(" · %.1f%%", 100*progressValue(st.Bytes, st.TotalBytes))
					}
					numericText(c, caption).FontSize(11).TextColor(t.TextMuted).MaxLines(2).Tooltip(caption)
				}
			})
			ui.Column(c).Grow(1).Basis(0).Gap(10).Children(func() {
				ui.Row(c).AlignItems(ui.Baseline).Children(func() {
					numericText(c, fmt.Sprintf("%.2f", st.Speed/1024/1024)).FontSize(24).FontWeight(500).LetterSpacing(-0.4)
					ui.Text(c, " MiB/s").FontSize(12).TextColor(t.TextMuted)
					ui.Spacer(c)
					ui.Text(c, text(c, "传输速度")).FontSize(11).TextColor(t.TextMuted)
				})
				s.speedChart(c, s.activitySpeeds, 42)
				caption := text(c, "正在采集速度")
				if len(s.activitySpeeds) > 1 {
					caption = fmt.Sprintf(text(c, "最近 %d 秒"), (len(s.activitySpeeds)-1)*3)
					if len(s.activitySpeeds) == 60 {
						caption = text(c, "最近 3 分钟")
					}
				}
				ui.Text(c, caption).FontSize(11).TextColor(t.TextMuted)
			})
		})
		ui.Row(c).Gap(24).Wrap().Children(func() {
			numericText(c, fmt.Sprintf(text(c, "已传 %d / %d 个文件"), st.Transfers, st.TotalTransfers)).
				FontSize(12).TextColor(t.TextMuted)
			numericText(c, fmt.Sprintf(text(c, "%d 个文件正在上传"), len(st.Transferring))).
				FontSize(12).TextColor(t.TextMuted)
			if st.TotalChecks > 0 {
				caption := "正在比对 %d / %d 个文件"
				if active != nil && active.Operation == "check" {
					caption = "已校验 %d / %d 个文件"
				}
				numericText(c, fmt.Sprintf(text(c, caption), st.Checks, st.TotalChecks)).
					FontSize(12).TextColor(t.TextMuted)
			}
			eta := st.ETA
			if eta <= 0 && st.Speed > 0 && st.TotalBytes > st.Bytes {
				eta = float64(st.TotalBytes-st.Bytes) / st.Speed
			}
			if eta > 0 {
				numericText(c, text(c, "当前阶段约剩 ")+durationText(c, eta)).FontSize(12).TextColor(t.TextMuted).
					Tooltip(text(c, "按当前速度估算，不包含后续步骤与最终校验。"))
			}
			errColor := t.TextMuted
			if st.Errors > 0 {
				errColor = t.Danger
			}
			numericText(c, fmt.Sprintf(text(c, "%d 个错误"), st.Errors)).FontSize(12).TextColor(errColor)
		})
	})
}

func (s *nativeUI) activityProvider(active *core.Job) string {
	var paths []string
	if active != nil {
		paths = []string{active.Destination, active.Source}
	} else if s.activity.Stats != nil && len(s.activity.Stats.Transferring) > 0 {
		transfer := s.activity.Stats.Transferring[0]
		paths = []string{transfer.DstFs, transfer.SrcFs}
	}
	return s.providerForPaths(paths...)
}

func (s *nativeUI) activityPhase(language ...string) string {
	translate := func(source string) string {
		if len(language) > 0 {
			return locales.TextIn(language[0], source)
		}
		return source
	}
	for _, job := range s.jobs {
		if job.Status != "running" && job.Status != "handoff" {
			continue
		}
		if len(job.CheckingFiles) > 0 {
			return translate("校验 ") + job.Name + " · " + job.CheckingFiles[0]
		}
		if job.Source != "" {
			return job.Source + "  →  " + job.Destination
		}
	}
	if s.activity.Stats != nil && len(s.activity.Stats.Transferring) > 0 {
		first := s.activity.Stats.Transferring[0]
		src := strings.TrimPrefix(strings.ReplaceAll(first.SrcFs, "/", `\`), `\\?\`)
		dst := first.DstFs
		if at := strings.Index(dst, "{"); at >= 0 {
			if end := strings.Index(dst[at:], "}"); end >= 0 {
				dst = dst[:at] + dst[at+end+1:]
			}
		}
		return src + "  →  " + dst
	}
	return translate("实时传输状态")
}

func (s *nativeUI) activeJob() *core.Job {
	for i := range s.jobs {
		if s.jobs[i].Status == "running" || s.jobs[i].Status == "handoff" {
			return &s.jobs[i]
		}
	}
	return nil
}

func workflowProgress(jobs []core.Job, active *core.Job) (done, total int64, ok bool) {
	if active == nil || active.WorkflowID == "" || active.WorkflowTotalBytes <= 0 {
		return 0, 0, false
	}
	total = active.WorkflowTotalBytes
	done = active.WorkflowInitialBytes + active.Bytes
	for _, job := range jobs {
		if job.WorkflowID == active.WorkflowID && job.Status == "completed" && job.ID != active.ID {
			done += job.Bytes
		}
	}
	if done > total {
		done = total
	}
	return done, total, true
}

func (s *nativeUI) activeMountCard(c *ui.Context) ui.Element {
	return ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).Children(func() {
			sectionHeading(c, "盘符映射")
			ui.Spacer(c)
			iconButton(c.Key("overview-mounts"), iconArrow, "查看全部映射").OnClick(func() { s.page = "mounts" })
		})
		if len(s.mounts) == 0 {
			emptyState(c, iconMounts, "暂无映射", "添加云端目录到本机盘符")
			return
		}
		for _, mount := range s.mounts {
			m := mount
			row := ui.ButtonBase(c.Key("ov-mount-"+m.ID)).FillWidth().Padding(10, 6).Gap(10).Radius(radiusMD).
				BorderWidth(0, 0, 0.5, 0).BorderColor(c.Theme().Border).
				Label(m.Name).OnClick(func() {
				if m.DriveAvailable {
					s.openFiles(mountBrowsePath(m))
				} else {
					s.page = "mounts"
				}
			})
			if row.Hovered() {
				row.Background(c.Theme().SurfaceHover)
			}
			row.Children(func() {
				s.storageIcon(c, m.Remote, iconMounts, 18)
				driveLabel := m.Drive
				if !strings.HasSuffix(driveLabel, ":") {
					driveLabel = text(c, "目录")
				}
				ui.Text(c, driveLabel).Width(36).FontWeight(500).SingleLine().Tooltip(m.Drive)
				name := m.Name
				if name == m.Drive && m.Remote != "" {
					name = m.Remote
				}
				ui.Text(c, name).Grow(1).MinWidth(0).SingleLine().Tooltip(name)
				label, color := "未挂载", c.Theme().TextMuted
				if m.Running {
					label, color = "已挂载", c.Theme().Success
				}
				statusDot(c, label, color)
			})
		}
	})
}

func (s *nativeUI) recentJobCard(c *ui.Context) ui.Element {
	return ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).Children(func() {
			sectionHeading(c, "最近任务")
			ui.Spacer(c)
			iconButton(c.Key("overview-queue"), iconArrow, "查看任务队列").OnClick(func() { s.page = "queue" })
		})
		if len(s.jobs) == 0 {
			emptyState(c, iconQueue, "暂无任务", "新建任务，开始备份或校验文件")
			return
		}
		for i, job := range s.jobs {
			if i >= 4 {
				break
			}
			j := job
			row := ui.ButtonBase(c.Key("ov-job-"+j.ID)).FillWidth().Padding(10, 6).Gap(10).Radius(radiusMD).
				BorderWidth(0, 0, 0.5, 0).BorderColor(c.Theme().Border).
				Label(j.Name).OnClick(func() {
				s.page = "queue"
				s.loadLog(j.ID)
			})
			if row.Hovered() {
				row.Background(c.Theme().SurfaceHover)
			}
			row.Children(func() {
				if kind := s.providerForPaths(j.Destination, j.Source); kind != "" {
					remoteLogo(c, kind, 18)
				} else {
					ui.Icon(c, iconFile).FontSize(18).TextColor(c.Theme().TextMuted)
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, j.Name).SingleLine().Tooltip(j.Name)
					ui.Text(c, text(c, operationLabel(j.Operation))).FontSize(11).TextColor(c.Theme().TextMuted)
				})
				statusDot(c, statusLabel(j.Status), statusColor(c, j.Status))
			})
		}
	})
}

func (s *nativeUI) metric(c *ui.Context, label, value string) {
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, text(c, label)).FontSize(11).TextColor(c.Theme().TextMuted)
		numericText(c, value).FontSize(17).FontWeight(500)
	})
}

func statusPill(c *ui.Context, label string, color ui.Color) {
	statusDot(c, label, color)
}

func (s *nativeUI) speedChart(c *ui.Context, samples []float64, height float32) {
	accent, border := c.Theme().Accent, c.Theme().Border
	values := append([]float64(nil), samples...)
	ui.Box(c).FillWidth().Height(height).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Line(r.X, r.Y+r.H, r.X+r.W, r.Y+r.H, 0.5, border)
		if len(values) < 2 {
			return
		}
		maxValue := 1.0
		for _, value := range values {
			if value > maxValue {
				maxValue = value
			}
		}
		points := make([][2]float32, 0, len(values))
		area := &ui.Path{}
		area.MoveTo(r.X, r.Y+r.H)
		for i, value := range values {
			x := r.X + r.W*float32(i)/float32(len(values)-1)
			y := r.Y + r.H - 4 - (r.H-8)*float32(value/maxValue)
			points = append(points, [2]float32{x, y})
			area.LineTo(x, y)
		}
		area.LineTo(r.X+r.W, r.Y+r.H).Close()
		p.FillPathGradient(area, ui.LinearGradient{From: accent.Alpha(0.14), To: accent.Alpha(0.01), Angle: 180})
		p.StrokePolyline(points, 1.5, accent)
	}).Role(ui.RoleImage).Label(text(c, "实时传输速度趋势"))
}
