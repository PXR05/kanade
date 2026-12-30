package tui

import (
	"fmt"
	"strings"
	"time"

	"kanade/internal/audio"
	"kanade/internal/config"
	"kanade/internal/library"
	"kanade/internal/metadata"

	"github.com/charmbracelet/lipgloss"
)

type PlayerSnapshot struct {
	Song         *library.Song
	NextSong     *library.Song
	AudioInfo    audio.AudioInfo
	IsPlaying    bool
	Position     time.Duration
	Duration     time.Duration
	Volume       float64
	Muted        bool
	VolumeLabel  string
	ShowVolume   bool
	Shuffle      bool
	Repeat       config.RepeatMode
	Art          string
	ArtMode      ArtMode
	ShowArt      bool
	ShowInfo     bool
	ShowLyrics   bool
	Lyrics       *metadata.Lyrics
	LyricsScroll int
}

func RenderPlayerView(theme Theme, snap PlayerSnapshot, width, height int) string {
	if snap.Song == nil {
		return lipgloss.NewStyle().
			Width(width).
			Height(height).
			Align(lipgloss.Center, lipgloss.Center).
			Foreground(lipgloss.Color(ColorMuted)).
			Render("No song selected")
	}

	if snap.ShowLyrics {
		if width >= 92 {
			coreW := width * 40 / 100
			lyricsW := width - coreW - 4
			core := renderPlayerCore(theme, snap, coreW, height)
			lyrics := renderAppleLyricsStage(theme, snap.Lyrics, snap.Position, snap.LyricsScroll, lyricsW, height)
			return lipgloss.JoinHorizontal(lipgloss.Top,
				lipgloss.NewStyle().Width(coreW).Height(height).Align(lipgloss.Center, lipgloss.Center).Render(core),
				"  ",
				lipgloss.NewStyle().Width(lyricsW).Height(height).Align(lipgloss.Left, lipgloss.Top).Render(lyrics),
			)
		}
		return renderCompactLyricsView(theme, snap, width, height)
	}

	core := renderPlayerCore(theme, snap, width, height)
	return lipgloss.NewStyle().
		Width(width).
		Height(height).
		Align(lipgloss.Center, lipgloss.Center).
		Render(core)
}

func renderPlayerCore(theme Theme, snap PlayerSnapshot, w, h int) string {
	var parts []string

	if snap.ShowArt && snap.Art != "" && h >= 12 {
		parts = append(parts, snap.Art, "")
	}

	title := lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorText)).
		Bold(true).
		Render(Truncate(snap.Song.Title, max(w-6, 16)))

	artist := lipgloss.NewStyle().
		Foreground(lipgloss.Color(theme.Accent)).
		Render(Truncate(snap.Song.Artist, max(w-6, 16)))

	parts = append(parts, title, artist, "")

	if snap.Duration > 0 {
		barW := min(max(w-24, 18), 44)
		parts = append(parts, renderProgressLine(theme, snap.Position, snap.Duration, barW))
	}

	volLine := ""
	if snap.ShowVolume {
		volW := min(max(w-32, 14), 24)
		vol := snap.Volume
		if snap.Muted {
			vol = 0
		}
		volBar := RenderProgressBar(volW, vol, theme.Accent)
		volPct := snap.VolumeLabel
		if volPct == "" {
			volPct = fmt.Sprintf("%d%%", int(vol*100+0.5))
			if snap.Muted {
				volPct = "muted"
			}
		}
		volLine = lipgloss.NewStyle().
			Foreground(lipgloss.Color(theme.Accent)).
			Render(fmt.Sprintf("%s  %s", volBar, volPct))
	}
	parts = append(parts, "", volLine)

	if snap.ShowInfo {
		parts = append(parts, "", renderPlayerInfo(snap, max(w-6, 18)))
	}

	return lipgloss.NewStyle().
		Width(w).
		Align(lipgloss.Center).
		Render(strings.Join(parts, "\n"))
}

func renderPlayerInfo(snap PlayerSnapshot, maxW int) string {
	s := snap.Song
	info := snap.AudioInfo
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted))
	valStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSecondary))

	type row struct {
		label string
		value string
	}
	var rows []row

	codec := info.Codec
	if codec == "" {
		codec = s.Format
	}
	if codec != "" {
		if info.Backend != "" {
			rows = append(rows, row{"Codec", fmt.Sprintf("%s (%s)", codec, info.Backend)})
		} else {
			rows = append(rows, row{"Codec", codec})
		}
	}

	if info.SampleRate > 0 {
		rate := fmt.Sprintf("%.1f kHz", float64(info.SampleRate)/1000.0)
		if info.BitDepth > 0 {
			rate += fmt.Sprintf(" · %d-bit", info.BitDepth)
		}
		rows = append(rows, row{"Sample", rate})
	}

	if info.Bitrate > 0 {
		rows = append(rows, row{"Bitrate", fmt.Sprintf("%d kbps", info.Bitrate)})
	}

	if info.Channels > 0 {
		var ch string
		switch info.Channels {
		case 1:
			ch = "Mono (1ch)"
		case 2:
			ch = "Stereo (2ch)"
		case 6:
			ch = "5.1 (6ch)"
		case 8:
			ch = "7.1 (8ch)"
		default:
			ch = fmt.Sprintf("%dch", info.Channels)
		}
		rows = append(rows, row{"Channels", ch})
	}

	if info.FileSize > 0 {
		rows = append(rows, row{"Size", FormatBytes(info.FileSize)})
	}

	if outStr := formatOutputInfo(info); outStr != "" {
		rows = append(rows, row{"Output", outStr})
	}

	if len(rows) == 0 {
		return ""
	}

	const labelW = 8
	valMaxW := max(min(maxW-labelW-2, 54), 12)
	var lines []string
	for _, r := range rows {
		k := labelStyle.Render(Pad(r.label, labelW))
		v := valStyle.Render(Truncate(r.value, valMaxW))
		lines = append(lines, k+"  "+v)
	}

	return lipgloss.NewStyle().Align(lipgloss.Left).Render(strings.Join(lines, "\n"))
}

func formatOutputInfo(info audio.AudioInfo) string {
	if info.OutputBackend == "" && !info.BitPerfect {
		return ""
	}
	rate := ""
	if info.OutputRate > 0 {
		rate = fmt.Sprintf("%.1f kHz", float64(info.OutputRate)/1000.0)
	}
	depth := ""
	if info.OutputDepth > 0 {
		depth = fmt.Sprintf("%d-bit", info.OutputDepth)
	}

	var parts []string
	switch {
	case info.BitPerfect && info.OutputBackend == "direct":
		parts = append(parts, "Direct", "unity gain")
	case info.BitPerfect:
		parts = append(parts, "Bit-Perfect")
		if info.OutputBackend != "" {
			parts = append(parts, info.OutputBackend)
		}
	default:
		parts = append(parts, "Standard")
	}
	if rate != "" {
		parts = append(parts, rate)
	}
	if depth != "" && info.OutputBackend != "direct" && info.BitPerfect {
		parts = append(parts, depth)
	}
	return strings.Join(parts, " · ")
}

func renderProgressLine(theme Theme, pos, dur time.Duration, barW int) string {
	progress := float64(pos) / float64(dur)
	bar := RenderProgressBar(barW, progress, theme.Accent)
	posStr := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted)).Render(FormatDuration(pos))
	durStr := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted)).Render(FormatDuration(dur))
	return fmt.Sprintf("%s  %s  %s", posStr, bar, durStr)
}
