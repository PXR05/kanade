package tui

import (
	"fmt"
	"strings"

	"kanade/internal/library"

	"github.com/charmbracelet/lipgloss"
)

type QueueView struct {
	cursor int
}

func NewQueueView() *QueueView {
	return &QueueView{}
}

func (qv *QueueView) MoveUp() {
	if qv.cursor > 0 {
		qv.cursor--
	}
}

func (qv *QueueView) MoveDown(n int) {
	if qv.cursor < n-1 {
		qv.cursor++
	}
}

func (qv *QueueView) Clamp(n int) {
	if n == 0 {
		qv.cursor = 0
		return
	}
	if qv.cursor >= n {
		qv.cursor = n - 1
	}
	if qv.cursor < 0 {
		qv.cursor = 0
	}
}

func (qv *QueueView) Cursor() int { return qv.cursor }

func (qv *QueueView) SetCursor(i int) { qv.cursor = max(0, i) }

func (qv *QueueView) Render(theme Theme, currentIdx int, isPlaying bool, items []library.Song, width, height int) string {
	qv.Clamp(len(items))
	innerW := max(width-6, 24)
	boxH := max(height-4, 5)

	title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Bold(true).Render("Queue")
	metaStr := fmt.Sprintf("%d tracks", len(items))
	if currentIdx >= 0 && currentIdx < len(items) {
		metaStr = fmt.Sprintf("%d / %d", currentIdx+1, len(items))
	}
	meta := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted)).Render(metaStr)
	topLine := "  " + JoinSpace(title, meta, max(width-4, 20))

	var body strings.Builder

	if len(items) == 0 {
		empty := lipgloss.NewStyle().
			Width(innerW).
			Height(boxH).
			Align(lipgloss.Center, lipgloss.Center).
			Foreground(lipgloss.Color(ColorMuted)).
			Render("Queue is empty")
		body.WriteString(empty)
		return topLine + "\n" + theme.Box(innerW, boxH).Margin(0, 2).Render(body.String())
	}

	listH := max(boxH, 1)
	start, end := VisibleRange(len(items), listH, qv.cursor)
	for i := start; i < end; i++ {
		s := items[i]
		marker := " "
		if i == currentIdx {
			if isPlaying {
				marker = "♪"
			} else {
				marker = "·"
			}
		}
		txt := fmt.Sprintf(" %s %2d. %s — %s", marker, i+1, s.Title, s.Artist)
		txt = Pad(txt, innerW)
		switch {
		case i == qv.cursor:
			body.WriteString(theme.SelectedRow(innerW).Render(txt))
		case i == currentIdx:
			body.WriteString(theme.PlayingRow(innerW).Render(txt))
		case currentIdx >= 0 && i < currentIdx:
			body.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted)).Render(txt))
		default:
			body.WriteString(theme.NormalRow(innerW).Render(txt))
		}
		if i < end-1 {
			body.WriteByte('\n')
		}
	}

	return topLine + "\n" + theme.Box(innerW, boxH).Margin(0, 2).Render(body.String())
}
