package tui

import (
	"fmt"
	"strings"
	"time"

	"kanade/internal/metadata"

	"github.com/charmbracelet/lipgloss"
)

func renderCompactLyricsView(theme Theme, snap PlayerSnapshot, w, h int) string {
	headerTitle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Bold(true).Render(Truncate(snap.Song.Title, max(w-6, 16)))
	headerArtist := lipgloss.NewStyle().Foreground(lipgloss.Color(theme.Accent)).Render(Truncate(snap.Song.Artist, max(w-6, 16)))
	header := lipgloss.NewStyle().Width(w).Align(lipgloss.Center).Render(headerTitle + "  ·  " + headerArtist)

	footer := ""
	if snap.Duration > 0 {
		barW := min(max(w-24, 16), 44)
		footer = lipgloss.NewStyle().Width(w).Align(lipgloss.Center).Render(renderProgressLine(theme, snap.Position, snap.Duration, barW))
	}

	stageH := max(h-4, 5)
	stageW := min(max(w-4, 24), 68)
	stage := renderAppleLyricsStage(theme, snap.Lyrics, snap.Position, snap.LyricsScroll, stageW, stageH)
	stageBox := lipgloss.NewStyle().Width(w).Height(stageH).Align(lipgloss.Center, lipgloss.Top).Render(stage)

	return header + "\n\n" + stageBox + "\n" + footer
}

func wrapLyricLine(text string, maxW int) []string {
	if maxW < 8 {
		maxW = 8
	}
	if text == "" || text == "..." {
		return []string{"• • •"}
	}
	if lipgloss.Width(text) <= maxW {
		return []string{text}
	}
	var lines []string
	var cur strings.Builder
	curW := 0
	for _, r := range text {
		rw := lipgloss.Width(string(r))
		if curW+rw > maxW && curW > 0 {
			s := cur.String()
			if idx := strings.LastIndex(s, " "); idx > len(s)/3 {
				lines = append(lines, strings.TrimSpace(s[:idx]))
				rest := strings.TrimSpace(s[idx+1:])
				cur.Reset()
				cur.WriteString(rest)
				curW = lipgloss.Width(rest)
			} else {
				lines = append(lines, strings.TrimSpace(s))
				cur.Reset()
				curW = 0
			}
		}
		if curW == 0 && r == ' ' {
			continue
		}
		cur.WriteRune(r)
		curW += rw
	}
	if cur.Len() > 0 {
		lines = append(lines, strings.TrimSpace(cur.String()))
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

type lyricVisualRow struct {
	text  string
	index int
}

func buildLyricRows(lyrics *metadata.Lyrics, active int, wrapW int, largeActive bool) ([]lyricVisualRow, int) {
	activeWrapW := wrapW
	if largeActive {
		activeWrapW = max(wrapW/2, 8)
	}
	var rows []lyricVisualRow
	activeVisualRow := 0
	for i, line := range lyrics.Lines {
		lw := wrapW
		if i == active {
			lw = activeWrapW
			activeVisualRow = len(rows)
		}
		wrapped := wrapLyricLine(line.Text, lw)
		for _, wl := range wrapped {
			rows = append(rows, lyricVisualRow{text: wl, index: i})
			if largeActive && i == active {
				rows = append(rows, lyricVisualRow{text: "", index: -3})
			}
		}
		if i < len(lyrics.Lines)-1 {
			rows = append(rows, lyricVisualRow{text: "", index: -3})
		}
	}
	return rows, activeVisualRow
}

func LyricsMaxScroll(lyrics *metadata.Lyrics, w, h int) int {
	if lyrics == nil || len(lyrics.Lines) == 0 || lyrics.Synced {
		return 0
	}
	stageW := min(max(w-4, 24), 68)
	stageH := max(h-4, 5)
	if w >= 92 {
		coreW := w * 40 / 100
		stageW = w - coreW - 4
		stageH = max(h-1, 8)
	}
	wrapW := max(stageW-4, 16)
	rows, _ := buildLyricRows(lyrics, -1, wrapW, false)
	visH := max(stageH-4, 3)
	return max(len(rows)-visH, 0)
}

func renderAppleLyricsStage(theme Theme, lyrics *metadata.Lyrics, pos time.Duration, scrollOffset int, w, h int) string {
	if lyrics == nil || len(lyrics.Lines) == 0 {
		return lipgloss.NewStyle().
			Width(w).
			Height(h).
			Align(lipgloss.Center, lipgloss.Center).
			Foreground(lipgloss.Color(ColorMuted)).
			Render("No lyrics available")
	}

	largeActive := lyrics.Synced && SupportsKittyTextSizing()
	wrapW := max(w-4, 16)
	active := lyrics.ActiveIndex(pos)
	rows, activeVisualRow := buildLyricRows(lyrics, active, wrapW, largeActive)

	headerRows := 0
	if !lyrics.Synced {
		headerRows = 2
	}
	visH := max(h-2-headerRows, 3)
	maxStart := max(len(rows)-visH, 0)
	var start int
	if lyrics.Synced {
		focusRow := visH * 36 / 100
		start = clampInt(activeVisualRow-focusRow, 0, maxStart)
	} else {
		start = clampInt(scrollOffset, 0, maxStart)
	}
	end := min(start+visH, len(rows))

	activeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Bold(true)
	accentBar := lipgloss.NewStyle().Foreground(lipgloss.Color(theme.Accent)).Bold(true).Render("┃")
	nearStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#C2CBD6"))
	pastStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#4B5563"))
	futureStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#7C8798"))
	unsyncedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText))
	badgeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted)).Bold(true)

	var b strings.Builder
	b.WriteByte('\n')
	if !lyrics.Synced {
		badge := "UNSYNCED LYRICS  ·  ↑/↓ scroll"
		if maxStart > 0 {
			pct := start * 100 / maxStart
			badge = fmt.Sprintf("UNSYNCED LYRICS  ·  ↑/↓ scroll  ·  %d%%", pct)
		}
		b.WriteString("  " + badgeStyle.Render(Truncate(badge, max(w-4, 16))) + "\n\n")
	}

	for r := start; r < end; r++ {
		vr := rows[r]
		switch {
		case vr.index == -3:
		case !lyrics.Synced:
			b.WriteString("  " + unsyncedStyle.Render(vr.text))
		case vr.index == active:
			if largeActive {
				b.WriteString(accentBar + " \x1b[1;38;2;255;255;255m\x1b]66;s=2;" + vr.text + "\x07\x1b[0m")
			} else {
				b.WriteString(accentBar + " " + activeStyle.Render(vr.text))
			}
		case active >= 0 && (vr.index == active-1 || vr.index == active+1):
			b.WriteString("  " + nearStyle.Render(vr.text))
		case active >= 0 && vr.index < active:
			b.WriteString("  " + pastStyle.Render(vr.text))
		default:
			b.WriteString("  " + futureStyle.Render(vr.text))
		}
		if r < end-1 {
			b.WriteByte('\n')
		}
	}

	if largeActive {
		return b.String()
	}
	return lipgloss.NewStyle().
		Width(w).
		Height(h).
		Render(b.String())
}
