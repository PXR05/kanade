package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kanade/internal/audio"
	"kanade/internal/config"
	"kanade/internal/library"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) resetCmdCompletion() {
	m.cmdMatches = nil
	m.cmdMatchIdx = -1
}

func (m *Model) handleCommandInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		if m.cmdPrompt == "/" {
			m.libraryView.SetSearch("")
			m.queue.SetSource(m.libraryView.OrderedSongs())
		}
		m.cmdActive = false
		m.cmdInput = ""
		m.resetCmdCompletion()
		return m, nil

	case "enter":
		input := strings.TrimSpace(m.cmdInput)
		prompt := m.cmdPrompt
		m.cmdActive = false
		m.cmdInput = ""
		m.resetCmdCompletion()
		if prompt == "/" {
			m.queue.SetSource(m.libraryView.OrderedSongs())
			return m, nil
		}
		return m, m.executeCommand(input)

	case "tab", "shift+tab":
		if m.cmdPrompt != ":" {
			return m, nil
		}
		backward := msg.String() == "shift+tab"
		if len(m.cmdMatches) == 0 {
			matches := commandCompletions(m.cmdInput)
			if len(matches) == 0 {
				return m, nil
			}
			if len(matches) == 1 {
				m.cmdInput = matches[0]
				m.resetCmdCompletion()
				return m, nil
			}
			cp := commonPrefix(matches)
			if len(cp) > len(m.cmdInput) {
				m.cmdInput = cp
				m.cmdMatches = matches
				m.cmdMatchIdx = -1
				return m, nil
			}
			m.cmdMatches = matches
			if backward {
				m.cmdMatchIdx = len(matches) - 1
			} else {
				m.cmdMatchIdx = 0
			}
			m.cmdInput = m.cmdMatches[m.cmdMatchIdx]
			return m, nil
		}
		if backward {
			if m.cmdMatchIdx <= 0 {
				m.cmdMatchIdx = len(m.cmdMatches) - 1
			} else {
				m.cmdMatchIdx--
			}
		} else {
			m.cmdMatchIdx = (m.cmdMatchIdx + 1) % len(m.cmdMatches)
		}
		m.cmdInput = m.cmdMatches[m.cmdMatchIdx]
		return m, nil

	case "right":
		if m.cmdPrompt == ":" {
			matches := m.cmdMatches
			if len(matches) == 0 {
				matches = commandCompletions(m.cmdInput)
			}
			if suffix := ghostSuffix(m.cmdInput, matches); suffix != "" {
				m.cmdInput += suffix
				m.resetCmdCompletion()
			}
		}
		return m, nil

	case "backspace":
		runes := []rune(m.cmdInput)
		if len(runes) > 0 {
			m.cmdInput = string(runes[:len(runes)-1])
		}
		m.resetCmdCompletion()
		if m.cmdPrompt == "/" {
			m.libraryView.SetSearch(m.cmdInput)
		}
		return m, nil

	default:
		if msg.Type == tea.KeySpace {
			m.cmdInput += " "
			m.resetCmdCompletion()
		} else if len(msg.Runes) > 0 {
			for _, r := range msg.Runes {
				if r != '\n' && r != '\r' && r != '\t' {
					m.cmdInput += string(r)
				}
			}
			m.resetCmdCompletion()
		}
		if m.cmdPrompt == "/" {
			m.libraryView.SetSearch(m.cmdInput)
		}
		return m, nil
	}
}

func (m *Model) executeCommand(input string) tea.Cmd {
	if input == "" {
		return nil
	}
	parts := strings.Fields(input)
	cmd := strings.ToLower(parts[0])
	args := parts[1:]

	switch cmd {
	case "q", "quit", "exit":
		m.saveConfig()
		return tea.Quit
	case "play":
		_ = m.player.Play()
	case "pause":
		_ = m.player.Pause()
	case "stop":
		_ = m.player.Stop()
	case "next":
		if next, ok := m.queue.Next(false); ok {
			return m.playSong(next, false)
		}
	case "prev":
		if prev, ok := m.queue.Prev(); ok {
			return m.playSong(prev, false)
		}
	case "shuffle":
		if len(args) > 0 {
			if on, ok := parseToggleArg(args[0]); ok {
				m.queue.SetShuffle(on)
			} else {
				m.setStatus("Usage: :shuffle [on|off]", true)
				return nil
			}
		} else {
			m.queue.ToggleShuffle()
		}
		m.preloadNextTrack()
		m.saveConfig()
		m.setStatus(fmt.Sprintf("Shuffle: %v", m.queue.Shuffle()), false)
	case "repeat":
		if len(args) > 0 {
			switch strings.ToLower(args[0]) {
			case "off":
				m.queue.SetRepeat(config.RepeatOff)
			case "all":
				m.queue.SetRepeat(config.RepeatAll)
			case "one":
				m.queue.SetRepeat(config.RepeatOne)
			}
		} else {
			m.queue.CycleRepeat()
		}
		m.preloadNextTrack()
		m.saveConfig()
		m.setStatus("Repeat: "+string(m.queue.Repeat()), false)
	case "replaygain", "rg":
		mode := m.cfg.ReplayGain
		if len(args) == 0 {
			switch mode {
			case "track":
				mode = "album"
			case "album":
				mode = "off"
			default:
				mode = "track"
			}
		} else {
			arg := strings.ToLower(args[0])
			switch arg {
			case "off", "track", "album":
				mode = arg
			default:
				m.setStatus("Usage: :replaygain [off|track|album]", true)
				return nil
			}
		}
		m.cfg.ReplayGain = mode
		if cur := m.queue.Current(); cur != nil {
			m.applyReplayGain(cur.Path)
		}
		m.saveConfig()
		if m.player.BitPerfect() && mode != "off" {
			m.setStatus("ReplayGain: "+mode+" (bypassed in Bit-Perfect)", false)
		} else {
			m.setStatus("ReplayGain: "+mode, false)
		}
	case "vol", "volume":
		if len(args) > 0 {
			if v, err := strconv.Atoi(strings.TrimSuffix(args[0], "%")); err == nil {
				m.setVolumePercent(v)
			}
		}
	case "bitperfect", "bp":
		if len(args) == 0 {
			m.requestBitPerfect(!m.player.BitPerfect())
		} else if on, ok := parseToggleArg(args[0]); ok {
			m.requestBitPerfect(on)
		} else {
			m.setStatus("Usage: :bitperfect [on|off]", true)
		}
	case "device":
		if len(args) == 0 {
			dev := m.player.AudioDevice()
			if dev == "" {
				dev = "auto"
			}
			m.setStatus("Audio device: "+dev+" (available: "+strings.Join(audio.ListOutputDevices(), ", ")+")", false)
		} else {
			m.setAudioDevice(strings.Join(args, " "))
		}
	case "seek":
		if len(args) > 0 {
			if d, ok := parseTimestamp(args[0]); ok {
				if err := m.player.Seek(d); err != nil {
					m.setStatus("Seek failed: "+err.Error(), true)
				}
			} else {
				m.setStatus("Usage: :seek <mm:ss> or <seconds>", true)
			}
		}
	case "open", "load":
		if len(args) == 0 {
			m.setStatus("Usage: :open <directory-or-file>", true)
			return nil
		}
		target := strings.Join(args, " ")
		if strings.HasPrefix(target, "~") {
			if home, err := os.UserHomeDir(); err == nil {
				target = filepath.Join(home, strings.TrimPrefix(target, "~"))
			}
		}
		m.libraryView.SetLoading(true)
		m.view = ViewLibrary
		m.setStatus("Scanning "+target+"...", false)
		return m.loadLibraryCmd([]string{target})
	case "save":
		if len(args) == 0 {
			m.setStatus("Usage: :save <playlist.m3u>", true)
			return nil
		}
		out := strings.Join(args, " ")
		if !strings.HasSuffix(strings.ToLower(out), ".m3u") && !strings.HasSuffix(strings.ToLower(out), ".m3u8") {
			out += ".m3u"
		}
		if err := library.SaveM3U(out, m.libraryView.OrderedSongs()); err != nil {
			m.setStatus("Save failed: "+err.Error(), true)
		} else {
			m.setStatus("Saved playlist: "+out, false)
		}
	case "search":
		m.libraryView.SetSearch(strings.Join(args, " "))
		m.queue.SetSource(m.libraryView.OrderedSongs())
		m.view = ViewLibrary
	case "clear":
		m.queue.Clear()
		m.player.ClearPreload()
		m.setStatus("Queue cleared", false)
	case "queue":
		m.view = ViewQueue
	case "art":
		if len(args) == 0 {
			m.cycleArtMode()
			return nil
		}
		switch strings.ToLower(args[0]) {
		case "on", "off":
			m.cfg.ShowArt = strings.ToLower(args[0]) == "on"
			m.saveConfig()
			m.setStatus("Art: "+strings.ToLower(args[0]), false)
		case "+", "larger", "big":
			m.adjustArtSize(1)
		case "-", "smaller", "small":
			m.adjustArtSize(-1)
		case "reset":
			m.adjustArtSize(-m.cfg.ArtSize)
		case "halfblock", "half", "quadrant", "quad", "hq", "sextant", "sex",
			"image", "img", "native", "graphics", "kitty", "iterm", "iterm2", "sixel",
			"braille", "dots", "ascii", "char", "text", "shade", "blocks":
			mode := ParseArtMode(args[0])
			if mode == ArtImage && !SupportsImageGraphics() {
				m.setStatus("Terminal image graphics not supported by this terminal", true)
				return nil
			}
			m.cfg.ArtMode = string(mode)
			m.cfg.ShowArt = true
			m.saveConfig()
			m.rerenderCachedArt()
			m.setStatus("Art: "+string(mode), false)
		default:
			modes := AvailableArtModes()
			names := make([]string, 0, len(modes))
			for _, am := range modes {
				names = append(names, string(am))
			}
			m.setStatus("Usage: :art <"+strings.Join(names, "|")+"|on|off|+|-|reset>", true)
		}
	case "info":
		m.toggleInfo()
	case "help":
		m.setView(ViewHelp)
		m.helpView.Reset()
	case "version":
		m.setStatus("kanade "+m.version, false)
	case "update":
		m.setStatus("Checking for updates...", false)
		return m.checkUpdateCmd(true)
	default:
		m.setStatus("Unknown command: :"+cmd, true)
	}
	return nil
}

func parseToggleArg(s string) (bool, bool) {
	switch strings.ToLower(s) {
	case "on", "true", "1":
		return true, true
	case "off", "false", "0":
		return false, true
	default:
		return false, false
	}
}

func parseTimestamp(s string) (time.Duration, bool) {
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		if len(parts) == 2 {
			mins, e1 := strconv.Atoi(parts[0])
			secs, e2 := strconv.Atoi(parts[1])
			if e1 == nil && e2 == nil && mins >= 0 && secs >= 0 {
				return time.Duration(mins)*time.Minute + time.Duration(secs)*time.Second, true
			}
		}
		return 0, false
	}
	if secs, err := strconv.Atoi(s); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second, true
	}
	return 0, false
}
