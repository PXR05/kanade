package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"kanade/internal/audio"
	"kanade/internal/config"
	"kanade/internal/library"
	"kanade/internal/metadata"
	"kanade/internal/queue"
	"kanade/internal/updater"

	tea "github.com/charmbracelet/bubbletea"
)

type View int

const (
	ViewLibrary View = iota
	ViewPlayer
	ViewQueue
	ViewHelp
)

type (
	tickMsg          time.Time
	trackEndedMsg    struct{}
	playbackErrMsg   struct{ err error }
	updateCheckedMsg struct {
		info *updater.Info
		err  error
	}
	artLoadedMsg struct {
		path   string
		raw    []byte
		result ArtResult
		lyrics *metadata.Lyrics
	}
	libraryLoadedMsg struct {
		songs []library.Song
		err   error
	}
	scanProgressMsg struct {
		done  int
		total int
	}
	externalControlMsg struct {
		action  string
		delta   time.Duration
		pos     time.Duration
		volume  float64
		shuffle bool
		repeat  config.RepeatMode
	}
)

type Model struct {
	version      string
	cfg          config.Config
	lib          *library.Library
	player       *audio.Player
	queue        *queue.Queue
	initialPaths []string

	view     View
	prevView View
	width    int
	height   int

	libraryView *LibraryView
	queueView   *QueueView
	helpView    *HelpView

	accentColor     string
	artCachePath    string
	artCacheW       int
	artCacheH       int
	artCacheMode    ArtMode
	artRawBytes     []byte
	artRendered     string
	artOverlay      string
	kittyActive     bool
	lyrics          *metadata.Lyrics
	lyricsScroll    int
	showVolumeUntil time.Time
	hwVol           float64
	hwMuted         bool
	hwVolLabel      string

	cmdActive      bool
	cmdPrompt      string
	cmdInput       string
	cmdMatches     []string
	cmdMatchIdx    int
	restorePending bool

	bpConfirmOpen   bool
	bpConfirmAccept bool

	statusMsg   string
	statusIsErr bool
	statusUntil time.Time

	updateInfo *updater.Info
	program    *tea.Program
}

func NewModel(version string, cfg config.Config, lib *library.Library, player *audio.Player, initialPaths []string) *Model {
	if ParseArtMode(cfg.ArtMode) == ArtImage && !SupportsImageGraphics() {
		cfg.ArtMode = string(ArtASCII)
	}
	songs := lib.ListSongs()
	lv := NewLibraryView(songs)
	lv.SetGrouping(ParseGroupingMode(cfg.GroupMode))
	lv.SetSort(ParseSortField(cfg.SortField))
	if len(songs) == 0 && len(initialPaths) > 0 {
		lv.SetLoading(true)
	}
	if cfg.Muted && !player.IsMuted() {
		player.ToggleMute()
	}
	q := queue.New(lv.OrderedSongs(), cfg.Shuffle, cfg.Repeat)
	m := &Model{
		version:        version,
		cfg:            cfg,
		lib:            lib,
		player:         player,
		queue:          q,
		initialPaths:   initialPaths,
		view:           ViewLibrary,
		prevView:       ViewLibrary,
		libraryView:    lv,
		queueView:      NewQueueView(),
		helpView:       NewHelpView(),
		accentColor:    ColorSignalTeal,
		cmdMatchIdx:    -1,
		restorePending: cfg.LastTrack != "" || cfg.LastView != "" || len(cfg.LastQueue) > 0,
	}
	return m
}

func (m *Model) SetProgram(p *tea.Program) {
	m.program = p
}

func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		m.tickCmd(),
		m.waitTrackEndCmd(),
		m.waitPlaybackErrCmd(),
		m.checkUpdateCmd(false),
	}
	if len(m.initialPaths) > 0 {
		cmds = append(cmds, m.loadLibraryCmd(m.initialPaths))
	}
	return tea.Batch(cmds...)
}

func (m *Model) loadLibraryCmd(paths []string) tea.Cmd {
	lib := m.lib
	recursive := m.cfg.Recursive
	prog := m.program
	return func() tea.Msg {
		songs, err := lib.LoadPathsWithProgress(paths, recursive, func(done, total int) {
			if prog != nil {
				prog.Send(scanProgressMsg{done: done, total: total})
			}
		})
		return libraryLoadedMsg{songs: songs, err: err}
	}
}

func (m *Model) tickCmd() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m *Model) waitTrackEndCmd() tea.Cmd {
	done := m.player.DoneChan()
	return func() tea.Msg {
		<-done
		return trackEndedMsg{}
	}
}

func (m *Model) waitPlaybackErrCmd() tea.Cmd {
	errCh := m.player.ErrChan()
	return func() tea.Msg {
		err := <-errCh
		return playbackErrMsg{err: err}
	}
}

func (m *Model) checkUpdateCmd(notifyUpToDate bool) tea.Cmd {
	ver := m.version
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		info, err := updater.Check(ctx, ver)
		if !notifyUpToDate && err != nil {
			return updateCheckedMsg{}
		}
		return updateCheckedMsg{info: info, err: err}
	}
}

func (m *Model) loadArtAndLyricsCmd(song library.Song, artW, artH int, mode ArtMode) tea.Cmd {
	return func() tea.Msg {
		imgData := metadata.ExtractPicture(song.Path)
		art := RenderAlbumArt(imgData, artW, artH, mode)
		lyr := metadata.LoadSidecarLyrics(song.Path)
		return artLoadedMsg{
			path:   song.Path,
			raw:    imgData,
			result: art,
			lyrics: lyr,
		}
	}
}

func (m *Model) theme() Theme {
	if m.cfg.DynamicAccent && m.accentColor != "" {
		return NewTheme(m.accentColor)
	}
	return NewTheme(ColorSignalTeal)
}

func (m *Model) artDimensions() (int, int) {
	cellAspect := cellAspectRatio()

	reserve := 11
	if m.cfg.ShowInfo {
		reserve = 17
	}
	maxRows := max(m.height-reserve, 4)
	baseRows := clampInt(maxRows, 6, 18)
	rows := clampInt(baseRows+m.cfg.ArtSize, 4, max(maxRows, 4))

	maxCols := max(m.width-8, 8)
	if m.cfg.ShowLyrics && m.width >= 92 {
		coreW := m.width * 40 / 100
		maxCols = max(coreW-6, 8)
	}
	cols := int(float64(rows)*cellAspect + 0.5)
	if cols > maxCols {
		cols = maxCols
		rows = max(int(float64(cols)/cellAspect), 4)
		cols = min(int(float64(rows)*cellAspect+0.5), maxCols)
	}
	if cols < 8 {
		cols = 8
	}
	return cols, rows
}

func (m *Model) rerenderCachedArt() {
	if m.queue.Current() == nil {
		return
	}
	artW, artH := m.artDimensions()
	mode := ParseArtMode(m.cfg.ArtMode)
	if artW == m.artCacheW && artH == m.artCacheH && mode == m.artCacheMode && m.artRendered != "" {
		return
	}
	m.artCacheW = artW
	m.artCacheH = artH
	m.artCacheMode = mode
	res := RenderAlbumArt(m.artRawBytes, artW, artH, mode)
	m.artRendered = res.Rendered
	m.artOverlay = res.Overlay
	if res.DominantColor != "" {
		m.accentColor = res.DominantColor
	}
}

func (m *Model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusIsErr = isErr
	m.statusUntil = time.Now().Add(3 * time.Second)
}

func (m *Model) SaveState() {
	m.saveConfig()
}

func (m *Model) saveConfig() {
	m.cfg.Volume = m.player.Volume()
	m.cfg.Muted = m.player.IsMuted()
	m.cfg.BitPerfect = m.player.BitPerfect()
	m.cfg.AudioDevice = m.player.AudioDevice()
	m.cfg.Shuffle = m.queue.Shuffle()
	m.cfg.Repeat = m.queue.Repeat()
	m.cfg.GroupMode = strings.ToLower(m.libraryView.Grouping().String())
	m.cfg.SortField = strings.ToLower(m.libraryView.SortField().String())

	v := m.view
	if v == ViewHelp {
		v = m.prevView
	}
	switch v {
	case ViewPlayer:
		m.cfg.LastView = "player"
	case ViewQueue:
		m.cfg.LastView = "queue"
	default:
		m.cfg.LastView = "library"
	}

	if m.lib.RootDir != "" {
		m.cfg.LastDir = m.lib.RootDir
	}
	if cur := m.queue.Current(); cur != nil {
		m.cfg.LastTrack = cur.Path
		m.cfg.LastPosition = int(m.player.Position().Seconds())
	}
	items := m.queue.Items()
	if len(items) > 0 {
		limit := min(len(items), 500)
		paths := make([]string, limit)
		for i := range limit {
			paths[i] = items[i].Path
		}
		m.cfg.LastQueue = paths
	} else {
		m.cfg.LastQueue = nil
	}
	_ = m.cfg.Save()
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if cur := m.queue.Current(); cur != nil && m.cfg.ShowArt {
			if m.artCachePath == cur.Path && m.artRendered != "" {
				m.rerenderCachedArt()
			} else {
				artW, artH := m.artDimensions()
				mode := ParseArtMode(m.cfg.ArtMode)
				m.artCacheW = artW
				m.artCacheH = artH
				m.artCacheMode = mode
				return m, m.loadArtAndLyricsCmd(*cur, artW, artH, mode)
			}
		}
		return m, nil

	case tickMsg:
		if m.statusMsg != "" && time.Now().After(m.statusUntil) {
			m.statusMsg = ""
		}
		return m, m.tickCmd()

	case trackEndedMsg:
		var cmds []tea.Cmd
		cmds = append(cmds, m.waitTrackEndCmd())
		if next, ok := m.queue.Next(true); ok {
			cmds = append(cmds, m.playSong(next, false))
		}
		return m, tea.Batch(cmds...)

	case playbackErrMsg:
		m.handlePlaybackError(msg.err)
		return m, m.waitPlaybackErrCmd()

	case updateCheckedMsg:
		if msg.err != nil {
			m.setStatus("Update check failed: "+msg.err.Error(), true)
			return m, nil
		}
		if msg.info != nil {
			m.updateInfo = msg.info
			if msg.info.HasUpdate {
				m.setStatus(fmt.Sprintf("Update available: %s (run `kanade update`)", msg.info.Latest), false)
			}
		}
		return m, nil

	case scanProgressMsg:
		m.libraryView.SetScanProgress(msg.done, msg.total)
		return m, nil

	case libraryLoadedMsg:
		m.libraryView.SetLoading(false)
		if msg.err != nil {
			m.setStatus("Load failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.libraryView.SetSongs(msg.songs)
		ordered := m.libraryView.OrderedSongs()
		m.queue.SetSource(ordered)

		if m.restorePending {
			m.restorePending = false
			if len(m.cfg.LastQueue) > 0 {
				byPath := make(map[string]library.Song, len(ordered))
				for _, s := range ordered {
					byPath[s.Path] = s
				}
				restored := make([]library.Song, 0, len(m.cfg.LastQueue))
				for _, p := range m.cfg.LastQueue {
					if s, ok := byPath[p]; ok {
						restored = append(restored, s)
					}
				}
				if len(restored) > 0 {
					m.queue.SetSource(restored)
				}
			}
			if m.cfg.LastTrack != "" && m.queue.Current() == nil {
				for _, s := range ordered {
					if s.Path == m.cfg.LastTrack {
						cmd := m.restoreSongPaused(s, m.cfg.LastPosition)
						switch m.cfg.LastView {
						case "player":
							m.view = ViewPlayer
						case "queue":
							m.view = ViewQueue
						}
						m.saveConfig()
						return m, cmd
					}
				}
			}
			if m.cfg.LastView == "queue" {
				m.view = ViewQueue
			}
		}

		if len(msg.songs) == 1 && m.queue.Current() == nil {
			return m, m.playSong(msg.songs[0], true)
		}
		m.saveConfig()
		return m, nil

	case artLoadedMsg:
		if cur := m.queue.Current(); cur != nil && cur.Path == msg.path {
			m.artRawBytes = msg.raw
			m.artRendered = msg.result.Rendered
			m.artOverlay = msg.result.Overlay
			if msg.result.DominantColor != "" {
				m.accentColor = msg.result.DominantColor
			}
			m.lyrics = msg.lyrics
		}
		return m, nil

	case externalControlMsg:
		return m.handleExternalControl(msg)

	case tea.MouseMsg:
		if m.bpConfirmOpen {
			return m, nil
		}
		return m.handleMouse(msg)

	case tea.KeyMsg:
		if m.bpConfirmOpen {
			return m.handleBitPerfectConfirmKey(msg)
		}
		if m.cmdActive {
			return m.handleCommandInput(msg)
		}
		return m.handleKey(msg)
	}

	return m, nil
}
