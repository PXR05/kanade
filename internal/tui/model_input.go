package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) setView(v View) {
	if v != ViewLibrary {
		m.prevView = m.view
	}
	m.view = v
}

func (m *Model) adjustArtSize(delta int) {
	next := clampInt(m.cfg.ArtSize+delta, -6, 20)
	if next == m.cfg.ArtSize {
		return
	}
	m.cfg.ArtSize = next
	m.saveConfig()
	m.rerenderCachedArt()
}

func (m *Model) cycleArtMode() {
	next := NextArtMode(ParseArtMode(m.cfg.ArtMode))
	m.cfg.ArtMode = string(next)
	m.saveConfig()
	m.rerenderCachedArt()
	m.setStatus("Art: "+string(next), false)
}

func (m *Model) toggleInfo() {
	m.cfg.ShowInfo = !m.cfg.ShowInfo
	m.saveConfig()
	m.rerenderCachedArt()
}

func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	var dir int
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		dir = -1
	case tea.MouseButtonWheelDown:
		dir = 1
	default:
		return m, nil
	}
	switch m.view {
	case ViewLibrary:
		if dir < 0 {
			m.libraryView.MoveUp()
		} else {
			m.libraryView.MoveDown()
		}
	case ViewQueue:
		if dir < 0 {
			m.queueView.MoveUp()
		} else {
			m.queueView.MoveDown(m.queue.Len())
		}
	case ViewPlayer:
		if m.cfg.ShowLyrics && m.lyrics != nil && !m.lyrics.Synced {
			m.scrollLyrics(dir * 2)
		}
	case ViewHelp:
		if dir < 0 {
			m.helpView.ScrollUp()
		} else {
			m.helpView.ScrollDown()
		}
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	switch key {
	case "ctrl+c":
		m.saveConfig()
		return m, tea.Quit
	case "q", "esc":
		if m.view == ViewHelp {
			m.view = m.prevView
			return m, nil
		}
		if m.view == ViewLibrary && m.libraryView.Search() != "" {
			m.libraryView.SetSearch("")
			m.queue.SetSource(m.libraryView.OrderedSongs())
			return m, nil
		}
		if m.view != ViewLibrary {
			m.view = ViewLibrary
			return m, nil
		}
		return m, nil
	case "1":
		m.setView(ViewLibrary)
		return m, nil
	case "2":
		m.setView(ViewPlayer)
		return m, nil
	case "3":
		m.setView(ViewQueue)
		return m, nil
	case "?":
		if m.view == ViewHelp {
			m.view = m.prevView
		} else {
			m.setView(ViewHelp)
			m.helpView.Reset()
		}
		return m, nil
	case "tab":
		if m.view == ViewPlayer {
			m.setView(ViewLibrary)
		} else {
			m.setView(ViewPlayer)
		}
		return m, nil
	case ":":
		m.cmdActive = true
		m.cmdPrompt = ":"
		m.cmdInput = ""
		m.resetCmdCompletion()
		return m, nil
	case "/":
		m.view = ViewLibrary
		m.cmdActive = true
		m.cmdPrompt = "/"
		m.cmdInput = m.libraryView.Search()
		m.resetCmdCompletion()
		return m, nil

	case " ":
		if m.view == ViewLibrary && m.libraryView.SelectedIsGroup() {
			m.libraryView.ToggleGroupAtCursor()
			return m, nil
		}
		if m.queue.Current() == nil {
			if song := m.libraryView.SelectedSong(); song != nil {
				m.setQueueSourceFromCursor()
				return m, m.playSong(*song, false)
			}
			return m, nil
		}
		_, _ = m.player.TogglePlayPause()
		return m, nil

	case "n", "shift+right":
		if next, ok := m.queue.Next(false); ok {
			return m, m.playSong(next, false)
		}
		return m, nil

	case "p", "shift+left":
		if m.player.Position() > 3*time.Second {
			_ = m.player.Seek(0)
			return m, nil
		}
		if prev, ok := m.queue.Prev(); ok {
			return m, m.playSong(prev, false)
		}
		return m, nil

	case "left", "h":
		_ = m.player.SeekRelative(-time.Duration(m.cfg.SeekSeconds) * time.Second)
		return m, nil

	case "right", "l":
		_ = m.player.SeekRelative(time.Duration(m.cfg.SeekSeconds) * time.Second)
		return m, nil

	case "0":
		_ = m.player.Seek(0)
		return m, nil

	case "=", "+":
		m.adjustVolume(0.05)
		return m, nil

	case "-":
		m.adjustVolume(-0.05)
		return m, nil

	case "m":
		m.toggleMute()
		return m, nil

	case "z":
		on := m.queue.ToggleShuffle()
		m.preloadNextTrack()
		m.saveConfig()
		if on {
			m.setStatus("Shuffle: ON", false)
		} else {
			m.setStatus("Shuffle: OFF", false)
		}
		return m, nil

	case "r":
		mode := m.queue.CycleRepeat()
		m.preloadNextTrack()
		m.saveConfig()
		m.setStatus("Repeat: "+strings.ToUpper(string(mode)), false)
		return m, nil

	case "t":
		m.cfg.ShowArt = !m.cfg.ShowArt
		m.saveConfig()
		return m, nil

	case "M":
		m.cycleArtMode()
		return m, nil

	case "[":
		m.adjustArtSize(-1)
		return m, nil

	case "]":
		m.adjustArtSize(1)
		return m, nil

	case "i":
		m.toggleInfo()
		return m, nil

	case "y", "Y":
		m.cfg.ShowLyrics = !m.cfg.ShowLyrics
		m.lyricsScroll = 0
		m.saveConfig()
		m.rerenderCachedArt()
		if m.cfg.ShowLyrics {
			if m.view != ViewPlayer && m.queue.Current() != nil {
				m.prevView = m.view
				m.view = ViewPlayer
			} else if m.view != ViewPlayer {
				m.setStatus("Lyrics: ON", false)
			}
		} else if m.view != ViewPlayer {
			m.setStatus("Lyrics: OFF", false)
		}
		return m, nil

	case "b", "B":
		m.requestBitPerfect(!m.player.BitPerfect())
		return m, nil

	case "D":
		m.cfg.DynamicAccent = !m.cfg.DynamicAccent
		m.saveConfig()
		return m, nil
	}

	switch m.view {
	case ViewLibrary:
		return m.handleLibraryKey(key)
	case ViewPlayer:
		return m.handlePlayerKey(key)
	case ViewQueue:
		return m.handleQueueKey(key)
	case ViewHelp:
		return m.handleHelpKey(key)
	}
	return m, nil
}

func (m *Model) handleBitPerfectConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.saveConfig()
		return m, tea.Quit
	case "left", "h", "right", "l", "tab", "shift+tab":
		m.bpConfirmAccept = !m.bpConfirmAccept
	case "y", "Y":
		m.bpConfirmOpen = false
		m.setBitPerfect(true)
	case "n", "N", "esc", "q":
		m.bpConfirmOpen = false
		m.setStatus("Bit-Perfect cancelled", false)
	case "enter", " ":
		m.bpConfirmOpen = false
		if m.bpConfirmAccept {
			m.setBitPerfect(true)
		} else {
			m.setStatus("Bit-Perfect cancelled", false)
		}
	}
	return m, nil
}

func (m *Model) handleHelpKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.helpView.ScrollUp()
	case "down", "j":
		m.helpView.ScrollDown()
	case "pgup", "ctrl+u":
		m.helpView.PageUp(max(m.height/2, 5))
	case "pgdown", "ctrl+d":
		m.helpView.PageDown(max(m.height/2, 5))
	case "home":
		m.helpView.Home()
	case "end":
		m.helpView.End()
	}
	return m, nil
}

func (m *Model) handleLibraryKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.libraryView.MoveUp()
	case "down", "j":
		m.libraryView.MoveDown()
	case "pgup", "ctrl+u":
		m.libraryView.PageUp(max(m.height/2, 5))
	case "pgdown", "ctrl+d":
		m.libraryView.PageDown(max(m.height/2, 5))
	case "home":
		m.libraryView.Home()
	case "end":
		m.libraryView.End()
	case "g":
		mode := m.libraryView.CycleGrouping()
		m.queue.SetSource(m.libraryView.OrderedSongs())
		m.saveConfig()
		m.setStatus("Group: "+mode.String(), false)
	case "s":
		field := m.libraryView.CycleSort()
		m.queue.SetSource(m.libraryView.OrderedSongs())
		m.saveConfig()
		m.setStatus("Sort: "+field.String(), false)
	case "c":
		m.libraryView.JumpToSong(m.queue.Current())
	case "a":
		if name, songs := m.libraryView.SelectedGroupSongs(); len(songs) > 0 {
			m.queue.EnqueueAll(songs)
			m.preloadNextTrack()
			m.setStatus(fmt.Sprintf("Queued %d tracks: %s", len(songs), name), false)
		} else if song := m.libraryView.SelectedSong(); song != nil {
			m.queue.Enqueue(*song)
			m.preloadNextTrack()
			m.setStatus("Queued: "+song.Title, false)
		}
	case "A":
		if name, songs := m.libraryView.SelectedGroupSongs(); len(songs) > 0 {
			m.queue.PlayNextAll(songs)
			m.preloadNextTrack()
			m.setStatus(fmt.Sprintf("Play next (%d tracks): %s", len(songs), name), false)
		} else if song := m.libraryView.SelectedSong(); song != nil {
			m.queue.PlayNext(*song)
			m.preloadNextTrack()
			m.setStatus("Play next: "+song.Title, false)
		}
	case "R":
		if m.lib.RootDir != "" {
			m.libraryView.SetLoading(true)
			m.setStatus("Rescanning...", false)
			return m, m.loadLibraryCmd([]string{m.lib.RootDir})
		}
	case "enter":
		if m.libraryView.SelectedIsGroup() {
			m.libraryView.ToggleGroupAtCursor()
			return m, nil
		}
		if song := m.libraryView.SelectedSong(); song != nil {
			m.setQueueSourceFromCursor()
			return m, m.playSong(*song, true)
		}
	}
	return m, nil
}

func (m *Model) scrollLyrics(delta int) {
	maxScroll := LyricsMaxScroll(m.lyrics, m.width, m.height)
	m.lyricsScroll = clampInt(m.lyricsScroll+delta, 0, maxScroll)
}

func (m *Model) handlePlayerKey(key string) (tea.Model, tea.Cmd) {
	unsyncedLyrics := m.cfg.ShowLyrics && m.lyrics != nil && !m.lyrics.Synced
	switch key {
	case "up", "k":
		if unsyncedLyrics {
			m.scrollLyrics(-2)
			return m, nil
		}
		m.adjustVolume(0.05)
	case "down", "j":
		if unsyncedLyrics {
			m.scrollLyrics(2)
			return m, nil
		}
		m.adjustVolume(-0.05)
	case "home":
		if unsyncedLyrics {
			m.lyricsScroll = 0
		}
	case "end":
		if unsyncedLyrics {
			m.lyricsScroll = LyricsMaxScroll(m.lyrics, m.width, m.height)
		}
	case "pgup", "ctrl+u":
		if unsyncedLyrics {
			m.scrollLyrics(-5)
		}
	case "pgdown", "ctrl+d":
		if unsyncedLyrics {
			m.scrollLyrics(5)
		}
	}
	return m, nil
}

func (m *Model) handleQueueKey(key string) (tea.Model, tea.Cmd) {
	n := m.queue.Len()
	switch key {
	case "up", "k":
		m.queueView.MoveUp()
	case "down", "j":
		m.queueView.MoveDown(n)
	case "d", "x":
		if n > 0 {
			m.queue.RemoveAt(m.queueView.Cursor())
			m.queueView.Clamp(m.queue.Len())
			m.preloadNextTrack()
		}
	case "K":
		cur := m.queueView.Cursor()
		if m.queue.Move(cur, cur-1) {
			m.queueView.SetCursor(cur - 1)
			m.preloadNextTrack()
		}
	case "J":
		cur := m.queueView.Cursor()
		if m.queue.Move(cur, cur+1) {
			m.queueView.SetCursor(cur + 1)
			m.preloadNextTrack()
		}
	case "C":
		m.queue.Clear()
		m.player.ClearPreload()
		m.queueView.Clamp(0)
		m.setStatus("Queue cleared", false)
	case "enter":
		if song, ok := m.queue.PlayAt(m.queueView.Cursor()); ok {
			return m, m.playSong(song, false)
		}
	}
	return m, nil
}
