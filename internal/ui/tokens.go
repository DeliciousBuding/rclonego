package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Visual design tokens shared across all native pages and dialogs.
const (
	lightWindowChrome = "#f3f4f6"
	darkWindowChrome  = "#161618"

	radiusSM = float32(6)
	radiusMD = float32(8)
	radiusLG = float32(12)
	radiusXL = float32(14)

	dialogEnterDuration = 140 * time.Millisecond
	dialogExitDuration  = 80 * time.Millisecond
)

type surfacePalette struct {
	elevated     ui.Color
	backdrop     ui.Color
	borderSubtle ui.Color
	insetTop     ui.Color
	navSelected  ui.Color
	shadowOuter  ui.Color
	shadowInner  ui.Color
	logoPlate    ui.Color
}

func paletteFor(t *ui.Theme) surfacePalette {
	if t.Dark {
		return surfacePalette{
			elevated:     ui.Hex("#26262b"),
			backdrop:     ui.RGBA(0, 0, 0, 0.54),
			borderSubtle: ui.RGBA(255, 255, 255, 0.09),
			insetTop:     ui.RGBA(255, 255, 255, 0.07),
			navSelected:  ui.RGBA(255, 255, 255, 0.095),
			shadowOuter:  ui.RGBA(0, 0, 0, 0.52),
			shadowInner:  ui.RGBA(0, 0, 0, 0.28),
			logoPlate:    ui.Hex("#2a2a2f"),
		}
	}
	return surfacePalette{
		elevated:     ui.Hex("#ffffff"),
		backdrop:     ui.RGBA(15, 23, 42, 0.24),
		borderSubtle: ui.RGBA(15, 23, 42, 0.08),
		insetTop:     ui.RGBA(255, 255, 255, 0.72),
		navSelected:  ui.RGBA(15, 23, 42, 0.075),
		shadowOuter:  ui.RGBA(15, 23, 42, 0.14),
		shadowInner:  ui.RGBA(15, 23, 42, 0.06),
		logoPlate:    ui.Hex("#ffffff"),
	}
}

func windowChrome(dark bool) ui.Color {
	if dark {
		return ui.Hex(darkWindowChrome)
	}
	return ui.Hex(lightWindowChrome)
}

func modernTheme(dark bool, prefs ui.Preferences) *ui.Theme {
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	t.Background = ui.Hex("#ffffff")
	t.Surface = ui.Hex("#f7f8fa")
	t.SurfaceHover = ui.RGBA(15, 23, 42, 0.045)
	t.SurfacePressed = ui.RGBA(15, 23, 42, 0.085)
	t.Border = ui.RGBA(15, 23, 42, 0.13)
	t.Text = ui.Hex("#141518")
	t.TextMuted = ui.Hex("#687082")
	t.Accent = ui.Hex("#0b69d6")
	t.AccentHover = ui.Hex("#095cc0")
	t.AccentPressed = ui.Hex("#084fa6")
	t.AccentText = ui.Hex("#ffffff")
	t.InactiveAccent = ui.Hex("#8e95a3")
	t.Danger = ui.Hex("#c82829")
	t.Warning = ui.Hex("#9a5b04")
	t.Success = ui.Hex("#16794b")
	t.Selection = t.Accent.Alpha(0.14)
	t.Focus = t.Accent.Alpha(0.45)
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Radius = 7
	t.Spacing = 4
	t.FontSize = 13
	t.Font = ""
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 11,
		ThumbWidth: 5,
		Radius:     3,
		MinLength:  28,
		Thumb:      ui.RGBA(15, 23, 42, 0.20),
		Hover:      ui.RGBA(15, 23, 42, 0.36),
		Active:     ui.RGBA(15, 23, 42, 0.50),
	}
	if dark {
		t.Background = ui.Hex("#1c1c1f")
		t.Surface = ui.Hex("#242428")
		t.SurfaceHover = ui.RGBA(255, 255, 255, 0.06)
		t.SurfacePressed = ui.RGBA(255, 255, 255, 0.10)
		t.Text = ui.Hex("#f3f4f6")
		t.TextMuted = ui.Hex("#949aa8")
		t.Border = ui.RGBA(255, 255, 255, 0.13)
		t.Accent = ui.Hex("#1b6ce8")
		t.AccentHover = ui.Hex("#1864d8")
		t.AccentPressed = ui.Hex("#1458c2")
		t.AccentText = ui.Hex("#ffffff")
		t.InactiveAccent = ui.Hex("#5c6270")
		t.Selection = t.Accent.Alpha(0.22)
		t.Focus = t.Accent.Alpha(0.60)
		t.Danger = ui.Hex("#f87171")
		t.Warning = ui.Hex("#fbbf24")
		t.Success = ui.Hex("#4ade80")
		t.ScrollbarStyle = ui.ScrollbarStyle{
			TrackWidth: 11,
			ThumbWidth: 5,
			Radius:     3,
			MinLength:  28,
			Thumb:      ui.RGBA(255, 255, 255, 0.18),
			Hover:      ui.RGBA(255, 255, 255, 0.34),
			Active:     ui.RGBA(255, 255, 255, 0.48),
		}
	}
	if prefs.HighContrast {
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Border = t.Border.Mix(t.Text, 0.4)
		t.Focus.A = 255
	}
	if prefs.TextScale > 0 {
		t.FontSize *= prefs.TextScale
	}
	return t
}

func styleDialogSurface(c *ui.Context, backdrop, panel ui.Element, width float32) {
	t := c.Theme()
	p := paletteFor(t)
	backdrop.Background(p.backdrop)
	panel.Width(width).MaxWidthPercent(90).MaxHeightPercent(88).
		Radius(radiusXL).Background(p.elevated).
		Border(1, t.Border).
		Shadow(0, 16, 40, 0, p.shadowOuter).
		Shadow(0, 2, 6, 0, p.shadowInner).
		InsetShadow(0, 1, 0, 0, p.insetTop).
		Transition(ui.ElementTransition{
			Duration:     dialogEnterDuration,
			ExitDuration: dialogExitDuration,
			Enter:        &ui.Motion{Y: 4, Opacity: 0},
		})
}

func dangerButtonTheme(t *ui.Theme) ui.Theme {
	danger := *t
	if t.Dark {
		danger.Accent = ui.Hex("#b91c1c")
		danger.AccentHover = ui.Hex("#991b1b")
		danger.AccentPressed = ui.Hex("#7f1d1d")
	} else {
		danger.Accent = ui.Hex("#c82829")
		danger.AccentHover = ui.Hex("#b02223")
		danger.AccentPressed = ui.Hex("#961c1d")
	}
	danger.AccentText = ui.Hex("#ffffff")
	return danger
}

func numericText(c *ui.Context, value string) ui.Element {
	return ui.Text(c, value).FontFeatures("tnum")
}
