package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	ColorSignalTeal = "#5F8787"
	ColorText       = "#ECECEC"
	ColorSecondary  = "#A8A8A8"
	ColorMuted      = "#666666"
	ColorBorder     = "#3A3A3A"
	ColorSurface    = "#1C1C1C"
	ColorHighlight  = "#2A2A2A"
	ColorWarning    = "#F5B971"
	ColorError      = "#FF5F5F"
)

type Theme struct {
	Accent string
}

func NewTheme(accent string) Theme {
	if accent == "" {
		accent = ColorSignalTeal
	}
	return Theme{Accent: accent}
}

func (t Theme) AccentText() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.Accent)).
		Bold(true)
}

func (t Theme) SelectedRow(width int) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorText)).
		Background(lipgloss.Color(DarkenHex(t.Accent, 0.35))).
		Bold(true).
		Width(width)
}

func (t Theme) NormalRow(width int) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorSecondary)).
		Width(width)
}

func (t Theme) PlayingRow(width int) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.Accent)).
		Bold(true).
		Width(width)
}

func (t Theme) Box(width, height int) lipgloss.Style {
	s := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(t.Accent))
	if width > 0 {
		s = s.Width(width)
	}
	if height > 0 {
		s = s.Height(height)
	}
	return s
}

func RenderProgressBar(width int, progress float64, accent string) string {
	if width <= 0 {
		return ""
	}
	progress = min(max(progress, 0), 1)

	blocks := []string{"░", "▏", "▎", "▍", "▌", "▋", "▊", "▉", "█"}
	exact := progress * float64(width)

	filled := lipgloss.NewStyle().Foreground(lipgloss.Color(accent))
	empty := lipgloss.NewStyle().Foreground(lipgloss.Color(DarkenHex(accent, 0.35)))

	var b strings.Builder
	b.Grow(width * 16)
	for i := range width {
		rem := exact - float64(i)
		switch {
		case rem <= 0:
			b.WriteString(empty.Render("░"))
		case rem >= 1:
			b.WriteString(filled.Render("█"))
		default:
			idx := max(min(int(rem*8)+1, 8), 1)
			b.WriteString(filled.Render(blocks[idx]))
		}
	}
	return b.String()
}

func FormatDuration(d time.Duration) string {
	if d <= 0 {
		return "0:00"
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func FormatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func Truncate(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= maxW {
		return s
	}
	if maxW <= 1 {
		return ansi.Truncate(s, maxW, "")
	}
	return ansi.Truncate(s, maxW, "…")
}

func Pad(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := ansi.StringWidth(s)
	if w > width {
		s = Truncate(s, width)
		w = ansi.StringWidth(s)
	}
	if w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

func JoinSpace(left, right string, totalWidth int) string {
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	gap := max(totalWidth-lw-rw, 1)
	return left + strings.Repeat(" ", gap) + right
}

func VisibleRange(total, height, cursor int) (int, int) {
	if total <= height || height <= 0 {
		return 0, total
	}
	start := max(cursor-height/2, 0)
	if start+height > total {
		start = total - height
	}
	return start, start + height
}

func AdjustForContrast(hex string) string {
	r, g, b, ok := parseHex(hex)
	if !ok {
		return ColorSignalTeal
	}
	lum := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
	if lum < 75 {
		factor := 1.65
		r = clampByte(float64(r) + (255-float64(r))*(factor-1.0)*0.45)
		g = clampByte(float64(g) + (255-float64(g))*(factor-1.0)*0.45)
		b = clampByte(float64(b) + (255-float64(b))*(factor-1.0)*0.45)
	} else if lum > 215 {
		r = clampByte(float64(r) * 0.78)
		g = clampByte(float64(g) * 0.78)
		b = clampByte(float64(b) * 0.78)
	}
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

func DarkenHex(hex string, factor float64) string {
	r, g, b, ok := parseHex(hex)
	if !ok {
		return ColorHighlight
	}
	return fmt.Sprintf("#%02X%02X%02X",
		clampByte(float64(r)*factor),
		clampByte(float64(g)*factor),
		clampByte(float64(b)*factor),
	)
}

func parseHex(hex string) (uint8, uint8, uint8, bool) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 0, 0, 0, false
	}
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b); err != nil {
		return 0, 0, 0, false
	}
	return uint8(r), uint8(g), uint8(b), true
}

func clampByte(v float64) uint8 {
	return uint8(min(max(v, 0), 255))
}
