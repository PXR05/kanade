package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type HelpView struct {
	offset     int
	totalLines int
	lastVisH   int
}

func NewHelpView() *HelpView {
	return &HelpView{}
}

func (hv *HelpView) Reset() {
	hv.offset = 0
}

func (hv *HelpView) ScrollUp() {
	if hv.offset > 0 {
		hv.offset--
	}
}

func (hv *HelpView) ScrollDown() {
	maxOff := max(hv.totalLines-hv.lastVisH, 0)
	if hv.offset < maxOff {
		hv.offset++
	}
}

func (hv *HelpView) PageUp(n int) {
	hv.offset = max(hv.offset-max(n, 1), 0)
}

func (hv *HelpView) PageDown(n int) {
	maxOff := max(hv.totalLines-hv.lastVisH, 0)
	hv.offset = min(hv.offset+max(n, 1), maxOff)
}

func (hv *HelpView) Home() {
	hv.offset = 0
}

func (hv *HelpView) End() {
	hv.offset = max(hv.totalLines-hv.lastVisH, 0)
}

type helpEntry struct {
	header string
	key    string
	desc   string
}

func (hv *HelpView) Render(theme Theme, version string, hasFFmpeg bool, width, height int) string {
	innerW := max(width-6, 22)
	boxH := max(height-4, 5)

	ffmpegState := "not found (MP3/FLAC/WAV/OGG only)"
	if hasFFmpeg {
		ffmpegState = "available (universal formats)"
	}

	leftEntries := []helpEntry{
		{header: "PLAYBACK"},
		{key: "Space", desc: "Play / Pause"},
		{key: "n / p", desc: "Next / Previous track"},
		{key: "← / →", desc: "Seek backward / forward (h / l)"},
		{key: "0", desc: "Restart current track"},
		{key: "+ / -", desc: "Volume up / down (↑ / ↓ in Player)"},
		{key: "m", desc: "Mute / Unmute"},
		{key: "z / r", desc: "Shuffle / Repeat"},
		{key: "b", desc: "Toggle Bit-Perfect mode"},
		{},
		{header: "NAVIGATION"},
		{key: "1 / 2 / 3 / ?", desc: "Library / Player / Queue / Help"},
		{key: "Tab", desc: "Toggle Library / Player"},
		{key: "↑ / ↓", desc: "Move cursor / scroll (j / k)"},
		{key: "/  ·  :", desc: "Filter library  ·  Command bar"},
		{key: "Esc / q", desc: "Back / clear filter"},
		{key: "Ctrl+C", desc: "Quit"},
		{},
		{header: "LIBRARY & QUEUE"},
		{key: "Enter", desc: "Play track (loads group) / toggle group"},
		{key: "a / A", desc: "Add to queue / Play next (track or group)"},
		{key: "g / s", desc: "Grouping / Sort (Library)"},
		{key: "d / C", desc: "Remove track / Clear queue (Queue)"},
		{key: "J / K", desc: "Move track down / up (Queue)"},
	}

	rightEntries := []helpEntry{
		{header: "DISPLAY"},
		{key: "y", desc: "Toggle lyrics view"},
		{key: "i", desc: "Toggle audio info"},
		{key: "t", desc: "Toggle album art"},
		{key: "M", desc: "Cycle art mode"},
		{key: "[ / ]", desc: "Resize album art"},
		{},
		{header: "COMMANDS (:)"},
		{key: ":open <path>", desc: "Load folder, file, or .m3u"},
		{key: ":replaygain", desc: "Set ReplayGain (off / track / album)"},
		{key: ":bitperfect", desc: "Toggle bit-perfect (on / off)"},
		{key: ":device <id>", desc: "Select output device"},
		{key: ":art <mode>", desc: "Set art mode, size, or on/off"},
		{key: ":seek <mm:ss>", desc: "Jump to timestamp"},
		{key: ":vol <0-100>", desc: "Set volume (0% mutes)"},
		{key: ":save <file>", desc: "Export library to .m3u"},
		{key: ":update", desc: "Check for updates"},
		{key: ":q", desc: "Quit"},
		{},
		{header: "RUNTIME"},
		{key: "Version", desc: version},
		{key: "FFmpeg", desc: ffmpegState},
	}

	renderEntries := func(entries []helpEntry, colW int) []string {
		keyW := min(16, max(colW/3, 10))
		descW := max(colW-keyW-4, 8)
		keyStyle := theme.AccentText().Bold(true)
		descStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText))
		headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Bold(true).Underline(true)

		var out []string
		for _, e := range entries {
			if e.header != "" {
				out = append(out, " "+headerStyle.Render(Truncate(e.header, max(colW-2, 8))))
				continue
			}
			if e.key == "" && e.desc == "" {
				out = append(out, "")
				continue
			}
			k := keyStyle.Render(Pad(e.key, keyW))
			d := descStyle.Render(Truncate(e.desc, descW))
			out = append(out, "  "+k+"  "+d)
		}
		return out
	}

	var lines []string
	if innerW >= 96 {
		colW := (innerW - 2) / 2
		lLines := renderEntries(leftEntries, colW)
		rLines := renderEntries(rightEntries, colW)
		n := max(len(lLines), len(rLines))
		lines = make([]string, n)
		for i := range n {
			var l, r string
			if i < len(lLines) {
				l = lLines[i]
			}
			if i < len(rLines) {
				r = rLines[i]
			}
			lines[i] = Pad(l, colW) + "  " + r
		}
	} else {
		lines = append(lines, renderEntries(leftEntries, innerW)...)
		lines = append(lines, "")
		lines = append(lines, renderEntries(rightEntries, innerW)...)
	}

	hv.totalLines = len(lines)
	hv.lastVisH = boxH
	maxOff := max(hv.totalLines-hv.lastVisH, 0)
	if hv.offset > maxOff {
		hv.offset = maxOff
	}
	if hv.offset < 0 {
		hv.offset = 0
	}

	end := min(hv.offset+boxH, len(lines))
	visible := lines[hv.offset:end]

	title := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorText)).Bold(true).Render("Help")
	metaText := fmt.Sprintf("%d–%d / %d", hv.offset+1, end, len(lines))
	if maxOff > 0 {
		metaText += "  ·  j/k scroll"
	}
	meta := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted)).Render(metaText)
	topLine := "  " + JoinSpace(title, meta, max(width-4, 20))

	return topLine + "\n" + theme.Box(innerW, boxH).Margin(0, 2).Render(strings.Join(visible, "\n"))
}
