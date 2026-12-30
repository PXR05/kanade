package tui

import (
	"strings"
	"testing"
	"time"

	"kanade/internal/audio"
	"kanade/internal/config"
	"kanade/internal/library"

	tea "github.com/charmbracelet/bubbletea"
)

func TestLibraryViewSearchGroupingCollapseAndRender(t *testing.T) {
	songs := []library.Song{
		{Title: "Kanade", Artist: "Sukima Switch", Album: "Natsugumo", TrackNum: 1, Path: "/a/01.flac"},
		{Title: "Rasen", Artist: "Sukima Switch", Album: "Natsugumo", TrackNum: 2, Path: "/a/02.flac"},
		{Title: "Shiori", Artist: "Sekai No Owari", Album: "Moshimo", TrackNum: 1, Path: "/b/01.flac"},
	}
	lv := NewLibraryView(songs)
	theme := NewTheme(ColorSignalTeal)

	for _, mode := range []GroupingMode{GroupNone, GroupAlbum, GroupArtist, GroupFolder} {
		lv.SetGrouping(mode)
		if lv.Grouping() != mode {
			t.Fatalf("expected grouping %v, got %v", mode, lv.Grouping())
		}
		out := lv.Render(theme, &songs[0], true, 100, 20)
		if !strings.Contains(out, "Kanade") {
			t.Fatalf("expected Kanade in rendered library (%v)", mode)
		}
	}

	lv.SetGrouping(GroupAlbum)
	lv.Home()
	if !lv.SelectedIsGroup() {
		t.Fatal("expected first row in GroupAlbum to be a group header")
	}
	before := lv.RowCount()
	if !lv.ToggleGroupAtCursor() {
		t.Fatal("expected ToggleGroupAtCursor to expand group")
	}
	if lv.RowCount() <= before {
		t.Fatalf("expected more rows after expanding group: before=%d after=%d", before, lv.RowCount())
	}
	lv.ToggleGroupAtCursor()
	if lv.RowCount() != before {
		t.Fatalf("expected original row count after collapsing: got=%d want=%d", lv.RowCount(), before)
	}

	lv.SetSearch("shiori")
	if len(lv.OrderedSongs()) != 1 || lv.OrderedSongs()[0].Title != "Shiori" {
		t.Fatalf("expected search to filter to Shiori, got %+v", lv.OrderedSongs())
	}
	lv.SetSearch("")
	if len(lv.OrderedSongs()) != 3 {
		t.Fatalf("expected 3 songs after clearing search, got %d", len(lv.OrderedSongs()))
	}

	lv.CycleSort()
	lv.JumpToSong(&songs[2])
	if sel := lv.SelectedSong(); sel == nil || sel.Title != "Shiori" {
		t.Fatalf("expected JumpToSong to select Shiori, got %+v", sel)
	}
}

func TestQueueAndHelpViewsRegression(t *testing.T) {
	theme := NewTheme(ColorSignalTeal)
	qv := NewQueueView()
	empty := qv.Render(theme, -1, false, nil, 90, 20)
	if !strings.Contains(empty, "Queue is empty") {
		t.Fatalf("expected empty queue message, got:\n%s", empty)
	}

	items := []library.Song{
		{Title: "First", Artist: "Artist A", Duration: 3 * time.Minute},
		{Title: "Second", Artist: "Artist B", Duration: 4 * time.Minute},
	}
	qv.MoveDown(len(items))
	if qv.Cursor() != 1 {
		t.Fatalf("expected queue cursor 1, got %d", qv.Cursor())
	}
	qv.MoveUp()
	if qv.Cursor() != 0 {
		t.Fatalf("expected queue cursor 0, got %d", qv.Cursor())
	}
	rendered := qv.Render(theme, 0, true, items, 90, 20)
	if !strings.Contains(rendered, "First") || !strings.Contains(rendered, "Second") {
		t.Fatalf("expected items in rendered queue, got:\n%s", rendered)
	}

	hv := NewHelpView()
	wide := hv.Render(theme, "1.0.0", true, 110, 20)
	if !strings.Contains(wide, "PLAYBACK") || !strings.Contains(wide, "COMMANDS") {
		t.Fatalf("expected wide help sections, got:\n%s", wide)
	}
	hv.ScrollDown()
	hv.PageDown(5)
	hv.End()
	hv.ScrollUp()
	hv.PageUp(5)
	hv.Home()
	narrow := hv.Render(theme, "1.0.0", false, 60, 20)
	if !strings.Contains(narrow, "PLAYBACK") {
		t.Fatalf("expected narrow help sections, got:\n%s", narrow)
	}
}

func TestModelKeybindingsAndCommandsRegression(t *testing.T) {
	cfg := config.Default()
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()

	m := NewModel("1.0.0", cfg, lib, p, nil)
	m.width = 100
	m.height = 30

	for _, tc := range []struct {
		key  rune
		want View
	}{
		{'2', ViewPlayer},
		{'3', ViewQueue},
		{'?', ViewHelp},
		{'1', ViewLibrary},
	} {
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{tc.key}})
		if m.view != tc.want {
			t.Fatalf("key %q: expected view %v, got %v", tc.key, tc.want, m.view)
		}
	}

	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.view != ViewPlayer {
		t.Fatalf("expected Tab from Library to switch to Player, got %v", m.view)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.view != ViewLibrary {
		t.Fatalf("expected Tab from Player to switch to Library, got %v", m.view)
	}

	m.executeCommand("shuffle on")
	if !m.queue.Shuffle() {
		t.Fatal("expected :shuffle on to enable shuffle")
	}
	m.executeCommand("repeat one")
	if m.queue.Repeat() != config.RepeatOne {
		t.Fatalf("expected :repeat one, got %v", m.queue.Repeat())
	}
	m.executeCommand("vol 45")
	if got := int(m.player.Volume()*100 + 0.5); got != 45 {
		t.Fatalf("expected :vol 45 -> 45%%, got %d%%", got)
	}
	m.executeCommand("art braille")
	if m.cfg.ArtMode != "braille" {
		t.Fatalf("expected :art braille, got %q", m.cfg.ArtMode)
	}
	m.executeCommand("bp on")
	if !m.bpConfirmOpen || m.player.BitPerfect() {
		t.Fatal("expected :bp on to open confirmation dialog before enabling")
	}
	m.executeCommand("bp off")
	if m.bpConfirmOpen || m.player.BitPerfect() {
		t.Fatal("expected :bp off to close dialog and keep bit-perfect off")
	}

	if d, ok := parseTimestamp("2:15"); !ok || d != 2*time.Minute+15*time.Second {
		t.Fatalf("expected 2:15 -> 2m15s, got %v (%v)", d, ok)
	}
	if d, ok := parseTimestamp("90"); !ok || d != 90*time.Second {
		t.Fatalf("expected 90 -> 90s, got %v (%v)", d, ok)
	}
	if _, ok := parseTimestamp("bad"); ok {
		t.Fatal("expected invalid timestamp to fail")
	}
}

func TestAlbumArtModesRegression(t *testing.T) {
	pngBytes := makeTestPNG(t)
	for _, mode := range []ArtMode{ArtHalfBlock, ArtQuadrant, ArtBraille, ArtShade, ArtASCII} {
		res := RenderAlbumArt(pngBytes, 20, 10, mode)
		if res.Rendered == "" {
			t.Fatalf("mode %v returned empty render", mode)
		}
		if res.DominantColor == "" {
			t.Fatalf("mode %v returned empty dominant color", mode)
		}
	}
	placeholder := RenderAlbumArt(nil, 20, 10, ArtHalfBlock)
	if placeholder.Rendered == "" {
		t.Fatal("expected non-empty placeholder for nil image bytes")
	}
	if ParseArtMode("braille") != ArtBraille {
		t.Fatal("expected ParseArtMode(braille) == ArtBraille")
	}
	if ParseArtMode("unknown") != ArtHalfBlock {
		t.Fatal("expected unknown art mode to default to ArtHalfBlock")
	}
}

func TestReplayGainExternalControlAndSessionResume(t *testing.T) {
	songs := []library.Song{
		{Title: "A", Artist: "Art1", Album: "Alb1", Path: "/music/a.flac"},
		{Title: "B", Artist: "Art1", Album: "Alb1", Path: "/music/b.flac"},
		{Title: "C", Artist: "Art2", Album: "Alb2", Path: "/music/c.flac"},
	}
	cfg := config.Default()
	cfg.LastQueue = []string{"/music/c.flac", "/music/a.flac"}
	cfg.LastView = "queue"

	lib := library.New()
	player := audio.NewPlayer(0.8)
	defer player.Close()

	m := NewModel("1.0.0", cfg, lib, player, nil)
	m.Update(libraryLoadedMsg{songs: songs})

	items := m.queue.Items()
	if len(items) != 2 || items[0].Path != "/music/c.flac" || items[1].Path != "/music/a.flac" {
		t.Fatalf("expected restored queue [c, a], got %+v", items)
	}
	if m.view != ViewQueue {
		t.Fatalf("expected restored ViewQueue, got %v", m.view)
	}

	m.executeCommand("replaygain track")
	if m.cfg.ReplayGain != "track" {
		t.Fatalf("expected replaygain=track, got %q", m.cfg.ReplayGain)
	}
	m.executeCommand("rg")
	if m.cfg.ReplayGain != "album" {
		t.Fatalf("expected replaygain cycle to album, got %q", m.cfg.ReplayGain)
	}
	if comps := commandCompletions("replaygain t"); len(comps) != 1 || comps[0] != "replaygain track" {
		t.Fatalf("unexpected replaygain completions: %v", comps)
	}

	m.handleExternalControl(externalControlMsg{action: "set_volume", volume: 0.4})
	if v := m.Volume(); v < 0.39 || v > 0.41 {
		t.Fatalf("expected Volume ~0.4 after external control, got %v", v)
	}
	m.handleExternalControl(externalControlMsg{action: "set_shuffle", shuffle: true})
	if !m.Shuffle() {
		t.Fatal("expected Shuffle=true after external control")
	}
	m.handleExternalControl(externalControlMsg{action: "set_repeat", repeat: config.RepeatOne})
	if m.Repeat() != config.RepeatOne {
		t.Fatalf("expected RepeatOne after external control, got %v", m.Repeat())
	}
}
