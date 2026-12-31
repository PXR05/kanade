package tui

import (
	"fmt"
	"strings"
	"time"

	"kanade/internal/audio"
	"kanade/internal/config"
	"kanade/internal/library"
	"kanade/internal/metadata"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) applyReplayGain(path string) {
	mode := strings.ToLower(strings.TrimSpace(m.cfg.ReplayGain))
	if mode == "" || mode == "off" || m.player.BitPerfect() || path == "" {
		m.player.SetReplayGainDB(0)
		return
	}
	rg := metadata.ReadReplayGain(path)
	if db, ok := rg.GainDB(mode); ok {
		m.player.SetReplayGainDB(db)
	} else {
		m.player.SetReplayGainDB(0)
	}
}

func (m *Model) preloadNextTrack() {
	if m.player.BitPerfect() {
		return
	}
	if next := m.queue.PeekNext(); next != nil {
		go func(p string) {
			_ = m.player.Preload(p)
		}(next.Path)
	}
}

func (m *Model) reloadCurrentTrackPreservingState() error {
	cur := m.queue.Current()
	if cur == nil {
		return nil
	}
	wasPlaying := m.player.IsPlaying()
	pos := m.player.Position()
	m.applyReplayGain(cur.Path)
	if err := m.player.Load(cur.Path); err != nil {
		return err
	}
	if pos > 0 {
		if dur := m.player.Duration(); dur <= 0 || pos < dur {
			_ = m.player.Seek(pos)
		}
	}
	if wasPlaying {
		if err := m.player.Play(); err != nil {
			return err
		}
	}
	m.preloadNextTrack()
	return nil
}

func (m *Model) requestBitPerfect(enabled bool) {
	if !enabled {
		m.bpConfirmOpen = false
		m.setBitPerfect(false)
		return
	}
	if m.player.BitPerfect() {
		m.setStatus("Bit-Perfect: ON", false)
		return
	}
	m.bpConfirmOpen = true
	m.bpConfirmAccept = false
}

func (m *Model) fallbackFromBitPerfect(reason string, pos time.Duration, resume bool) bool {
	m.cfg.BitPerfect = false
	m.player.SetBitPerfect(false)
	cur := m.queue.Current()
	recovered := true
	if cur != nil {
		if err := m.player.Load(cur.Path); err != nil {
			m.saveConfig()
			m.setStatus("Bit-Perfect off ("+reason+"); reload failed: "+err.Error(), true)
			return false
		}
		if pos > 0 {
			if dur := m.player.Duration(); dur <= 0 || pos < dur {
				_ = m.player.Seek(pos)
			}
		}
		if resume {
			if err := m.player.Play(); err != nil {
				m.saveConfig()
				m.setStatus("Bit-Perfect off ("+reason+"); play failed: "+err.Error(), true)
				return false
			}
		}
		m.preloadNextTrack()
	}
	m.saveConfig()
	m.setStatus("Bit-Perfect off ("+reason+")", true)
	return recovered
}

func (m *Model) handlePlaybackError(err error) {
	if err == nil {
		return
	}
	cur := m.queue.Current()
	if cur == nil {
		if m.player.BitPerfect() {
			m.fallbackFromBitPerfect(err.Error(), 0, false)
		}
		return
	}
	pos := m.player.Position()
	if m.player.BitPerfect() {
		if m.player.AudioDevice() == "" {
			if lerr := m.player.Load(cur.Path); lerr == nil {
				if pos > 0 {
					if dur := m.player.Duration(); dur <= 0 || pos < dur {
						_ = m.player.Seek(pos)
					}
				}
				if perr := m.player.Play(); perr == nil {
					m.setStatus("Audio device changed, resumed Bit-Perfect", false)
					return
				}
			}
		}
		m.fallbackFromBitPerfect(err.Error(), pos, true)
		return
	}
	m.setStatus("Playback error: "+err.Error(), true)
}

func (m *Model) togglePlayPause() {
	wasPlaying := m.player.IsPlaying()
	pos := m.player.Position()
	if _, err := m.player.TogglePlayPause(); err != nil {
		if m.player.BitPerfect() && !wasPlaying {
			m.fallbackFromBitPerfect(err.Error(), pos, true)
			return
		}
		m.setStatus("Playback failed: "+err.Error(), true)
	}
}

func (m *Model) setBitPerfect(enabled bool) {
	wasPlaying := m.player.IsPlaying()
	pos := m.player.Position()
	m.cfg.BitPerfect = enabled
	m.player.SetBitPerfect(enabled)
	if err := m.reloadCurrentTrackPreservingState(); err != nil {
		if enabled {
			m.fallbackFromBitPerfect(err.Error(), pos, wasPlaying)
			return
		}
		m.setStatus("Bit-Perfect reload failed: "+err.Error(), true)
		m.saveConfig()
		return
	}
	m.saveConfig()
	if !enabled {
		m.setStatus("Bit-Perfect: OFF", false)
		return
	}
	info := m.player.Info()
	switch info.OutputBackend {
	case "", "standard":
		m.setStatus("Bit-Perfect: ON", false)
	case "direct":
		m.setStatus("Bit-Perfect: ON (direct unity gain)", false)
	default:
		m.setStatus("Bit-Perfect: ON ("+info.OutputBackend+")", false)
	}
}

func (m *Model) setAudioDevice(dev string) {
	dev = strings.TrimSpace(dev)
	if strings.EqualFold(dev, "auto") {
		dev = ""
	}
	wasPlaying := m.player.IsPlaying()
	pos := m.player.Position()
	m.cfg.AudioDevice = dev
	m.player.SetAudioDevice(dev)
	if m.player.BitPerfect() {
		if err := m.reloadCurrentTrackPreservingState(); err != nil {
			m.fallbackFromBitPerfect(err.Error(), pos, wasPlaying)
			return
		}
	}
	m.saveConfig()
	label := dev
	if label == "" {
		label = "auto"
	}
	m.setStatus("Audio device: "+label, false)
}

func (m *Model) applyHardwareVolume(st audio.HWVolumeState) {
	m.hwVol = st.Scalar
	m.hwMuted = st.Muted
	m.hwVolLabel = st.Label()
	m.showVolumeUntil = time.Now().Add(2 * time.Second)
	if m.view != ViewPlayer {
		m.setStatus(m.hwVolLabel, false)
	}
}

func (m *Model) applySoftwareVolume(v float64) {
	m.player.SetVolume(v)
	m.showVolumeUntil = time.Now().Add(2 * time.Second)
	m.saveConfig()
	if m.view != ViewPlayer {
		m.setStatus(fmt.Sprintf("Volume %d%%", int(m.player.Volume()*100+0.5)), false)
	}
}

func (m *Model) adjustVolume(delta float64) {
	if m.player.BitPerfect() {
		st, err := audio.StepHardwareVolume(m.player.AudioDevice(), delta > 0)
		if err != nil {
			m.setStatus("Hardware volume unavailable: "+err.Error(), true)
			return
		}
		m.applyHardwareVolume(st)
		return
	}
	m.applySoftwareVolume(m.player.Volume() + delta)
}

func (m *Model) setVolumePercent(pct int) {
	if m.player.BitPerfect() {
		st, err := audio.SetHardwareVolume(m.player.AudioDevice(), float64(pct)/100.0)
		if err != nil {
			m.setStatus("Hardware volume unavailable: "+err.Error(), true)
			return
		}
		m.applyHardwareVolume(st)
		return
	}
	m.applySoftwareVolume(float64(pct) / 100.0)
}

func (m *Model) toggleMute() {
	if m.player.BitPerfect() {
		st, err := audio.ToggleHardwareMute(m.player.AudioDevice())
		if err != nil {
			m.setStatus("Hardware mute unavailable: "+err.Error(), true)
			return
		}
		m.applyHardwareVolume(st)
		return
	}
	muted := m.player.ToggleMute()
	m.showVolumeUntil = time.Now().Add(2 * time.Second)
	m.saveConfig()
	if m.view != ViewPlayer {
		if muted {
			m.setStatus("Muted", false)
		} else {
			m.setStatus(fmt.Sprintf("Volume %d%%", int(m.player.Volume()*100+0.5)), false)
		}
	}
}

func (m *Model) setQueueSourceFromCursor() {
	if groupSongs, ok := m.libraryView.GroupSongsForCursor(); ok {
		m.queue.SetSource(groupSongs)
		return
	}
	m.queue.SetSource(m.libraryView.OrderedSongs())
}

func (m *Model) resetAndLoadTrackMedia(song library.Song) tea.Cmd {
	artW, artH := m.artDimensions()
	mode := ParseArtMode(m.cfg.ArtMode)
	m.artCachePath = song.Path
	m.artCacheW = artW
	m.artCacheH = artH
	m.artCacheMode = mode
	m.artRawBytes = nil
	m.artRendered = ""
	m.artOverlay = ""
	m.lyrics = nil
	m.lyricsScroll = 0
	return m.loadArtAndLyricsCmd(song, artW, artH, mode)
}

func (m *Model) playSong(song library.Song, switchToPlayer bool) tea.Cmd {
	m.queue.Select(song)
	m.applyReplayGain(song.Path)
	if err := m.player.Load(song.Path); err != nil {
		if m.player.BitPerfect() {
			if !m.fallbackFromBitPerfect(err.Error(), 0, true) {
				return nil
			}
		} else {
			m.setStatus("Load failed: "+err.Error(), true)
			return nil
		}
	} else if err := m.player.Play(); err != nil {
		if m.player.BitPerfect() {
			if !m.fallbackFromBitPerfect(err.Error(), 0, true) {
				return nil
			}
		} else {
			m.setStatus("Playback failed: "+err.Error(), true)
			return nil
		}
	}
	if switchToPlayer {
		m.prevView = m.view
		m.view = ViewPlayer
	}
	m.preloadNextTrack()
	m.saveConfig()
	return m.resetAndLoadTrackMedia(song)
}

func (m *Model) restoreSongPaused(song library.Song, posSec int) tea.Cmd {
	m.queue.Select(song)
	m.libraryView.JumpToSong(&song)
	m.applyReplayGain(song.Path)
	if err := m.player.Load(song.Path); err != nil {
		return nil
	}
	if posSec > 0 {
		pos := time.Duration(posSec) * time.Second
		if dur := m.player.Duration(); dur <= 0 || pos < dur {
			_ = m.player.Seek(pos)
		}
	}
	m.preloadNextTrack()
	return m.resetAndLoadTrackMedia(song)
}

func (m *Model) handleExternalControl(msg externalControlMsg) (tea.Model, tea.Cmd) {
	switch msg.action {
	case "play":
		pos := m.player.Position()
		if err := m.player.Play(); err != nil && m.player.BitPerfect() {
			m.fallbackFromBitPerfect(err.Error(), pos, true)
		}
	case "pause":
		_ = m.player.Pause()
	case "playpause":
		if m.queue.Current() == nil {
			if songs := m.libraryView.OrderedSongs(); len(songs) > 0 {
				return m, m.playSong(songs[0], false)
			}
			return m, nil
		}
		m.togglePlayPause()
	case "stop":
		_ = m.player.Stop()
	case "next":
		if next, ok := m.queue.Next(false); ok {
			return m, m.playSong(next, false)
		}
	case "prev":
		if m.player.Position() > 3*time.Second {
			_ = m.player.Seek(0)
			return m, nil
		}
		if prev, ok := m.queue.Prev(); ok {
			return m, m.playSong(prev, false)
		}
	case "seek_rel":
		_ = m.player.SeekRelative(msg.delta)
	case "set_pos":
		_ = m.player.Seek(msg.pos)
	case "set_volume":
		if m.player.BitPerfect() {
			if st, err := audio.SetHardwareVolume(m.player.AudioDevice(), msg.volume); err == nil {
				m.applyHardwareVolume(st)
			}
		} else {
			m.applySoftwareVolume(msg.volume)
		}
	case "set_shuffle":
		m.queue.SetShuffle(msg.shuffle)
		m.preloadNextTrack()
		m.saveConfig()
	case "set_repeat":
		m.queue.SetRepeat(msg.repeat)
		m.preloadNextTrack()
		m.saveConfig()
	}
	return m, nil
}

func (m *Model) sendExternal(msg externalControlMsg) {
	if m.program != nil {
		m.program.Send(msg)
	}
}

func (m *Model) Play()      { m.sendExternal(externalControlMsg{action: "play"}) }
func (m *Model) Pause()     { m.sendExternal(externalControlMsg{action: "pause"}) }
func (m *Model) PlayPause() { m.sendExternal(externalControlMsg{action: "playpause"}) }
func (m *Model) Stop()      { m.sendExternal(externalControlMsg{action: "stop"}) }
func (m *Model) Next()      { m.sendExternal(externalControlMsg{action: "next"}) }
func (m *Model) Prev()      { m.sendExternal(externalControlMsg{action: "prev"}) }
func (m *Model) SeekRelative(d time.Duration) {
	m.sendExternal(externalControlMsg{action: "seek_rel", delta: d})
}
func (m *Model) SetPosition(pos time.Duration) {
	m.sendExternal(externalControlMsg{action: "set_pos", pos: pos})
}
func (m *Model) CurrentSong() *library.Song { return m.queue.Current() }
func (m *Model) IsPlaying() bool            { return m.player.IsPlaying() }
func (m *Model) Position() time.Duration    { return m.player.Position() }
func (m *Model) Duration() time.Duration    { return m.player.Duration() }
func (m *Model) Volume() float64            { return m.player.Volume() }
func (m *Model) SetVolume(v float64) {
	m.sendExternal(externalControlMsg{action: "set_volume", volume: v})
}
func (m *Model) Shuffle() bool { return m.queue.Shuffle() }
func (m *Model) SetShuffle(enabled bool) {
	m.sendExternal(externalControlMsg{action: "set_shuffle", shuffle: enabled})
}
func (m *Model) Repeat() config.RepeatMode { return m.queue.Repeat() }
func (m *Model) SetRepeat(mode config.RepeatMode) {
	m.sendExternal(externalControlMsg{action: "set_repeat", repeat: mode})
}
