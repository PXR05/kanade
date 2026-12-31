package tui

import (
	"fmt"
	"strings"
	"time"

	"kanade/internal/audio"
	"kanade/internal/config"

	"github.com/charmbracelet/lipgloss"
)

func (m *Model) View() string {
	w := m.width
	h := m.height
	if w <= 0 {
		w = 100
	}
	if h <= 0 {
		h = 30
	}

	theme := m.theme()

	showingKitty := !m.bpConfirmOpen &&
		m.view == ViewPlayer &&
		m.cfg.ShowArt &&
		ParseArtMode(m.cfg.ArtMode) == ArtImage &&
		m.queue.Current() != nil &&
		strings.Contains(m.artRendered, "\x1b_Ga=T")
	kittyPrefix := ""
	if m.kittyActive && !showingKitty {
		kittyPrefix = KittyClearSeq()
		m.kittyActive = false
	}
	if showingKitty {
		m.kittyActive = true
	}

	if m.bpConfirmOpen {
		return kittyPrefix + RenderBitPerfectConfirmDialog(theme, m.bpConfirmAccept, w, h)
	}

	if m.view == ViewPlayer {

		footer := m.renderPlayerFooter(theme, w)
		bodyH := max(h-1, 8)
		vol := m.player.Volume()
		muted := m.player.IsMuted()
		volLabel := ""
		if m.player.BitPerfect() {
			vol = m.hwVol
			muted = m.hwMuted
			volLabel = m.hwVolLabel
		}
		snap := PlayerSnapshot{
			Song:         m.queue.Current(),
			NextSong:     m.queue.PeekNext(),
			AudioInfo:    m.player.Info(),
			IsPlaying:    m.player.IsPlaying(),
			Position:     m.player.Position(),
			Duration:     m.player.Duration(),
			Volume:       vol,
			Muted:        muted,
			VolumeLabel:  volLabel,
			ShowVolume:   time.Now().Before(m.showVolumeUntil),
			Shuffle:      m.queue.Shuffle(),
			Repeat:       m.queue.Repeat(),
			Art:          m.artRendered,
			ArtMode:      ParseArtMode(m.cfg.ArtMode),
			ShowArt:      m.cfg.ShowArt,
			ShowInfo:     m.cfg.ShowInfo,
			ShowLyrics:   m.cfg.ShowLyrics,
			Lyrics:       m.lyrics,
			LyricsScroll: m.lyricsScroll,
		}
		body := RenderPlayerView(theme, snap, w, bodyH)
		body, overlaySeq := placeArtOverlay(body, m.artOverlay)
		return kittyPrefix + body + "\n" + overlaySeq + footer
	}

	footer := m.renderBottomBar(theme, w)
	bodyH := max(h-2, 8)

	var body string
	switch m.view {
	case ViewLibrary:
		body = m.libraryView.Render(theme, m.queue.Current(), m.player.IsPlaying(), w, bodyH)
	case ViewQueue:
		body = m.queueView.Render(theme, m.queue.CurrentIndex(), m.player.IsPlaying(), m.queue.Items(), w, bodyH)
	case ViewHelp:
		body = m.helpView.Render(theme, m.version, audio.HasFFmpeg(), w, bodyH)
	}

	return kittyPrefix + "\n" + body + "\n" + footer
}

func (m *Model) renderCmdLine(theme Theme, w int) string {
	prompt := theme.AccentText().Render("  " + m.cmdPrompt)
	input := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Render(m.cmdInput)
	cursor := lipgloss.NewStyle().Foreground(lipgloss.Color(theme.Accent)).Render("█")

	var ghost, counter string
	if m.cmdPrompt == ":" {
		matches := m.cmdMatches
		if len(matches) == 0 && m.cmdInput != "" {
			matches = commandCompletions(m.cmdInput)
		}
		if len(m.cmdMatches) > 1 && m.cmdMatchIdx >= 0 {
			counter = fmt.Sprintf("  [%d/%d]", m.cmdMatchIdx+1, len(m.cmdMatches))
		} else if sfx := ghostSuffix(m.cmdInput, matches); sfx != "" {
			avail := max(w-lipgloss.Width("  "+m.cmdPrompt+m.cmdInput)-2, 0)
			if avail > 0 {
				ghost = Truncate(sfx, avail)
			}
		}
	}

	out := prompt + input + cursor
	if ghost != "" {
		out += lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted)).Render(ghost)
	}
	if counter != "" {
		out += lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted)).Render(counter)
	}
	return out
}

func (m *Model) renderPlayerFooter(theme Theme, w int) string {
	if m.cmdActive {
		return m.renderCmdLine(theme, w)
	}
	if m.statusMsg != "" {
		col := ColorMuted
		if m.statusIsErr {
			col = ColorError
		}
		return lipgloss.NewStyle().
			Width(w).
			Align(lipgloss.Center).
			Foreground(lipgloss.Color(col)).
			Render(Truncate(m.statusMsg, max(w-4, 10)))
	}
	return ""
}

func (m *Model) renderBottomBar(theme Theme, w int) string {
	if m.cmdActive {
		return m.renderCmdLine(theme, w)
	}

	if m.statusMsg != "" {
		col := ColorSecondary
		if m.statusIsErr {
			col = ColorError
		}
		return "  " + lipgloss.NewStyle().
			Foreground(lipgloss.Color(col)).
			Render(Truncate(m.statusMsg, max(w-4, 10)))
	}

	cur := m.queue.Current()
	var left string
	if cur != nil {
		songText := "♪ " + cur.Title
		if cur.Artist != "" && cur.Artist != "Unknown Artist" {
			songText = fmt.Sprintf("♪ %s - %s", cur.Artist, cur.Title)
		}
		if dur := m.player.Duration(); dur > 0 {
			songText += fmt.Sprintf(" [%s / %s]", FormatDuration(m.player.Position()), FormatDuration(dur))
		}
		left = songText
	} else {
		left = "No song playing"
	}

	var rightParts []string
	if m.player.BitPerfect() {
		rightParts = append(rightParts, "BP")
	}
	if m.view == ViewLibrary && m.libraryView.RowCount() > 0 {
		rightParts = append(rightParts, fmt.Sprintf("%d / %d", m.libraryView.Cursor()+1, m.libraryView.RowCount()))
	}
	if m.queue.Shuffle() {
		rightParts = append(rightParts, "shuffle")
	}
	if m.queue.Repeat() == config.RepeatOne {
		rightParts = append(rightParts, "repeat-1")
	} else if m.queue.Repeat() == config.RepeatOff {
		rightParts = append(rightParts, "repeat-off")
	}
	if m.updateInfo != nil && m.updateInfo.HasUpdate {
		rightParts = append(rightParts, "↑ "+m.updateInfo.Latest)
	}
	right := strings.Join(rightParts, " · ")

	innerW := max(w-4, 20)
	maxLeft := max(innerW-lipgloss.Width(right)-2, 10)
	left = Truncate(left, maxLeft)
	return "  " + lipgloss.NewStyle().
		Foreground(lipgloss.Color(theme.Accent)).
		Render(JoinSpace(left, right, innerW))
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
