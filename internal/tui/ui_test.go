package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kanade/internal/audio"
	"kanade/internal/config"
	"kanade/internal/library"
	"kanade/internal/metadata"

	tea "github.com/charmbracelet/bubbletea"
)

func makeTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 8), G: uint8(y * 8), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPlayerVolumeNoLayoutShift(t *testing.T) {
	theme := NewTheme(ColorSignalTeal)
	song := &library.Song{Title: "Nightfall", Artist: "Kanade", Album: "Demo", Format: "FLAC"}
	snap := PlayerSnapshot{
		Song:      song,
		IsPlaying: true,
		Position:  30 * time.Second,
		Duration:  3 * time.Minute,
		Volume:    0.75,
		Art:       renderArtPlaceholder(16, 8),
		ShowArt:   true,
	}

	hidden := RenderPlayerView(theme, snap, 100, 30)
	snap.ShowVolume = true
	shown := RenderPlayerView(theme, snap, 100, 30)

	findLine := func(s, needle string) int {
		for i, line := range strings.Split(s, "\n") {
			if strings.Contains(line, needle) {
				return i
			}
		}
		return -1
	}

	if findLine(hidden, "Nightfall") != findLine(shown, "Nightfall") {
		t.Fatalf("title row shifted when volume bar toggled: hidden=%d shown=%d",
			findLine(hidden, "Nightfall"), findLine(shown, "Nightfall"))
	}
}

func TestHelpViewScrollableOnNarrowWindow(t *testing.T) {
	hv := NewHelpView()
	theme := NewTheme(ColorSignalTeal)

	top := hv.Render(theme, "1.0.0", true, 42, 16)
	if hv.totalLines <= hv.lastVisH {
		t.Fatalf("expected narrow help view to require scrolling: total=%d vis=%d", hv.totalLines, hv.lastVisH)
	}
	hv.ScrollDown()
	hv.ScrollDown()
	scrolled := hv.Render(theme, "1.0.0", true, 42, 16)
	if top == scrolled {
		t.Fatal("expected help view output to change after scrolling")
	}
	hv.End()
	_ = hv.Render(theme, "1.0.0", true, 42, 16)
	if hv.offset == 0 {
		t.Fatal("expected non-zero offset at End()")
	}
	hv.Home()
	if hv.offset != 0 {
		t.Fatalf("expected offset 0 after Home(), got %d", hv.offset)
	}
}

func TestQuitAndBackKeyBindings(t *testing.T) {
	cfg := config.Default()
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()

	m := NewModel("1.0.0", cfg, lib, p, nil)
	m.view = ViewPlayer

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd != nil {
		t.Fatal("q should not quit from Player view")
	}
	if m.view != ViewLibrary {
		t.Fatalf("expected q in Player to return to Library, got view=%d", m.view)
	}

	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd != nil {
		t.Fatal("q should not quit from Library view")
	}

	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil {
		t.Fatal("esc should not quit from Library view")
	}

	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c should return tea.Quit")
	}
}

func TestAlbumArtModesAndInfoView(t *testing.T) {
	pngBytes := makeTestPNG(t)
	for _, mode := range ArtModes {
		res := RenderAlbumArt(pngBytes, 20, 10, mode)
		lines := strings.Split(res.Rendered, "\n")
		if len(lines) != 10 {
			t.Errorf("mode %s: got %d lines, want 10", mode, len(lines))
		}
		if mode == ArtASCII && !strings.Contains(res.Rendered, "\x1b[38;2;") {
			t.Errorf("ascii mode should contain 24-bit ANSI foreground colors")
		}
		if mode == ArtQuadrant && !strings.Contains(res.Rendered, "\x1b[38;2;") {
			t.Errorf("quadrant mode should contain 24-bit ANSI colors")
		}
		if mode == ArtImage && DetectImageProtocol() == ProtoKitty && !strings.Contains(res.Rendered, "\x1b_Ga=T") {
			t.Errorf("image mode missing Kitty graphics protocol sequence")
		}
	}

	theme := NewTheme(ColorSignalTeal)
	snap := PlayerSnapshot{
		Song: &library.Song{
			Title:    "Track",
			Artist:   "Artist",
			Album:    "Album",
			Year:     2025,
			TrackNum: 3,
			Genre:    "Electronic",
			Format:   "FLAC",
			Path:     "/music/album/03_track.flac",
		},
		AudioInfo: audio.AudioInfo{
			Codec:      "FLAC",
			SampleRate: 48000,
			BitDepth:   24,
			Channels:   2,
			Bitrate:    1411,
			FileSize:   4 * 1024 * 1024,
			Backend:    "native",
		},
		IsPlaying: true,
		Duration:  2 * time.Minute,
		Repeat:    config.RepeatAll,
		Shuffle:   true,
		ArtMode:   ArtBraille,
		ShowInfo:  true,
	}
	out := RenderPlayerView(theme, snap, 100, 30)
	for _, want := range []string{"FLAC (native)", "48.0 kHz · 24-bit", "1411 kbps", "Stereo (2ch)", "4.0 MiB"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected technical info %q in player view, got:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{"03_track.flac", "File", "Shuffle", "Repeat", "Playing", "braille"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("technical info view should not contain %q, got:\n%s", forbidden, out)
		}
	}
}

func TestPlayerToastNoLayoutShift(t *testing.T) {
	cfg := config.Default()
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()

	m := NewModel("1.0.0", cfg, lib, p, nil)
	m.width = 100
	m.height = 30
	m.view = ViewPlayer
	m.queue.Select(library.Song{Title: "Nightfall", Artist: "Kanade", Album: "Demo", Format: "FLAC"})

	findLine := func(s, needle string) int {
		for i, line := range strings.Split(s, "\n") {
			if strings.Contains(line, needle) {
				return i
			}
		}
		return -1
	}

	plain := m.View()
	m.statusMsg = "art: quadrant"
	m.statusUntil = time.Now().Add(5 * time.Second)
	withToast := m.View()

	if findLine(plain, "Nightfall") != findLine(withToast, "Nightfall") {
		t.Fatalf("title row shifted when status toast appeared: plain=%d toast=%d",
			findLine(plain, "Nightfall"), findLine(withToast, "Nightfall"))
	}
}

func TestArtDimensionsAspectRatio(t *testing.T) {
	cfg := config.Default()
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()

	m := NewModel("1.0.0", cfg, lib, p, nil)
	cases := []struct {
		w, h, size int
	}{
		{100, 34, 0},
		{50, 40, 12},
		{36, 40, 20},
		{140, 50, 16},
	}
	for _, tc := range cases {
		m.width = tc.w
		m.height = tc.h
		m.cfg.ArtSize = tc.size
		cols, rows := m.artDimensions()
		ratio := float64(cols) / float64(rows)
		if ratio < 1.9 || ratio > 2.4 {
			t.Errorf("w=%d h=%d size=%d -> cols=%d rows=%d ratio=%.2f (expected ~2.15 square)",
				tc.w, tc.h, tc.size, cols, rows, ratio)
		}
	}
}

func TestCommandAutocomplete(t *testing.T) {

	if got := commandCompletions("op"); len(got) != 1 || got[0] != "open" {
		t.Fatalf("expected [open], got %v", got)
	}

	if got := commandCompletions("art qu"); len(got) != 1 || got[0] != "art quadrant" {
		t.Fatalf("expected [art quadrant], got %v", got)
	}
	if got := commandCompletions("repeat o"); len(got) != 2 || got[0] != "repeat off" || got[1] != "repeat one" {
		t.Fatalf("expected [repeat off, repeat one], got %v", got)
	}

	tmp := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmp, "albums"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "song.flac"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := commandCompletions("open " + tmp + "/")
	if len(got) != 2 || !strings.HasSuffix(got[0], "/albums/") || !strings.HasSuffix(got[1], "/song.flac") {
		t.Fatalf("unexpected path completions: %v", got)
	}

	cfg := config.Default()
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()

	m := NewModel("1.0.0", cfg, lib, p, nil)
	m.cmdActive = true
	m.cmdPrompt = ":"
	m.cmdInput = "op"
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.cmdInput != "open" {
		t.Fatalf("expected Tab to complete 'op' -> 'open', got %q", m.cmdInput)
	}
}

func TestSidecarCoverExtraction(t *testing.T) {
	tmp := t.TempDir()
	audioPath := filepath.Join(tmp, "abc123.opus")
	imgPath := filepath.Join(tmp, "abc123_image.png")
	if err := os.WriteFile(audioPath, []byte("not-ogg"), 0o644); err != nil {
		t.Fatal(err)
	}
	pngBytes := makeTestPNG(t)
	if err := os.WriteFile(imgPath, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	got := metadata.ExtractPicture(audioPath)
	if len(got) == 0 {
		t.Fatal("expected ExtractPicture to find <stem>_image.png sidecar")
	}
	res := RenderAlbumArt(got, 16, 8, ArtHalfBlock)
	if strings.Contains(res.Rendered, "NO COVER") {
		t.Fatal("expected valid rendered art, got NO COVER placeholder")
	}
}

func TestStateRestoreOnInit(t *testing.T) {
	cfg := config.Default()
	cfg.GroupMode = "album"
	cfg.SortField = "title"
	cfg.Muted = true

	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()

	m := NewModel("1.0.0", cfg, lib, p, nil)
	if m.libraryView.Grouping() != GroupAlbum {
		t.Fatalf("expected GroupAlbum restored, got %v", m.libraryView.Grouping())
	}
	if m.libraryView.SortField() != library.SortByTitle {
		t.Fatalf("expected SortByTitle restored, got %v", m.libraryView.SortField())
	}
	if !m.player.IsMuted() {
		t.Fatal("expected muted state restored")
	}
}

func TestKittyClearWhenTrackHasNoCover(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "1")
	cfg := config.Default()
	cfg.ArtMode = string(ArtImage)
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()

	m := NewModel("1.0.0", cfg, lib, p, nil)
	m.width = 100
	m.height = 30
	m.view = ViewPlayer

	s1 := library.Song{Title: "With Cover", Path: "/tmp/a.flac"}
	m.queue.Select(s1)
	res1 := RenderAlbumArt(makeTestPNG(t), 16, 8, ArtImage)
	m.artRendered = res1.Rendered
	v1 := m.View()
	if !strings.Contains(v1, "\x1b_Ga=T") || !m.kittyActive {
		t.Fatal("expected Kitty graphics to be active for track with cover")
	}

	s2 := library.Song{Title: "No Cover", Path: "/tmp/b.opus"}
	m.queue.Select(s2)
	res2 := RenderAlbumArt(nil, 16, 8, ArtImage)
	m.artRendered = res2.Rendered
	v2 := m.View()
	if !strings.Contains(v2, KittyClearSeq()) {
		t.Fatal("expected KittyClearSeq() when switching to track without cover")
	}
	if m.kittyActive {
		t.Fatal("expected kittyActive to be false when track has no cover")
	}
}

func TestBitPerfectUIAndAutocomplete(t *testing.T) {

	bpCands := commandCompletions("bitp")
	if len(bpCands) != 1 || bpCands[0] != "bitperfect" {
		t.Fatalf("expected bitperfect completion, got %v", bpCands)
	}
	subCands := commandCompletions("bp o")
	if len(subCands) != 2 || subCands[0] != "bp on" || subCands[1] != "bp off" {
		t.Fatalf("expected bp on/off completions, got %v", subCands)
	}
	devCands := commandCompletions("device a")
	if len(devCands) == 0 || devCands[0] != "device auto" {
		t.Fatalf("expected device auto completion, got %v", devCands)
	}

	theme := NewTheme(ColorSignalTeal)
	snap := PlayerSnapshot{
		Song: &library.Song{Title: "HiRes", Artist: "Kanade", Format: "FLAC"},
		AudioInfo: audio.AudioInfo{
			Codec:         "FLAC",
			SampleRate:    96000,
			BitDepth:      24,
			Channels:      2,
			BitPerfect:    true,
			OutputRate:    96000,
			OutputDepth:   24,
			OutputBackend: "pipewire",
		},
		ShowInfo: true,
	}
	out := RenderPlayerView(theme, snap, 100, 30)
	if !strings.Contains(out, "Bit-Perfect · pipewire · 96.0 kHz · 24-bit") {
		t.Fatalf("expected Bit-Perfect output line in info view, got:\n%s", out)
	}

	snap.AudioInfo.OutputBackend = "direct"
	snap.AudioInfo.OutputRate = 44100
	directOut := RenderPlayerView(theme, snap, 100, 30)
	if !strings.Contains(directOut, "Direct · unity gain · 44.1 kHz") {
		t.Fatalf("expected Direct unity gain output line in info view, got:\n%s", directOut)
	}

	cfg := config.Default()
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()

	m := NewModel("1.0.0", cfg, lib, p, nil)
	m.width = 100
	m.height = 30
	m.view = ViewPlayer

	if m.player.BitPerfect() {
		t.Fatal("expected bit-perfect mode to default to off")
	}

	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'B'}})
	if !m.bpConfirmOpen {
		t.Fatal("expected B key to open bit-perfect confirm dialog")
	}
	if m.player.BitPerfect() {
		t.Fatal("expected bit-perfect to remain off until confirmed")
	}
	if m.bpConfirmAccept {
		t.Fatal("expected confirm dialog to default selection to Cancel")
	}
	dialogView := m.View()
	if !strings.Contains(dialogView, "Enable Bit-Perfect Mode?") || !strings.Contains(dialogView, "Exclusive device access") {
		t.Fatalf("expected confirm dialog warnings in view, got:\n%s", dialogView)
	}

	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.bpConfirmOpen || m.player.BitPerfect() {
		t.Fatal("expected Enter on default Cancel to close dialog and keep bit-perfect off")
	}

	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.bpConfirmOpen || !m.player.BitPerfect() {
		t.Fatal("expected selecting Enable and pressing Enter to enable bit-perfect mode")
	}

	m.statusMsg = ""
	bar := m.renderBottomBar(theme, 100)
	if !strings.Contains(bar, "BP") {
		t.Fatalf("expected BP badge in bottom bar, got %q", bar)
	}

	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	if m.bpConfirmOpen || m.player.BitPerfect() {
		t.Fatal("expected b key while enabled to disable bit-perfect immediately without dialog")
	}

	snap.ShowVolume = true
	snap.Volume = 0.64
	snap.VolumeLabel = "HW 64% (-12.0 dB)"
	hwOut := RenderPlayerView(theme, snap, 100, 30)
	if !strings.Contains(hwOut, "HW 64% (-12.0 dB)") {
		t.Fatalf("expected hardware volume label in player view, got:\n%s", hwOut)
	}
}

func TestGroupQueueAndAutoSource(t *testing.T) {
	songs := []library.Song{
		{Title: "A1", Artist: "Alpha", Album: "Album A", TrackNum: 1, Path: "/tmp/a1.flac"},
		{Title: "A2", Artist: "Alpha", Album: "Album A", TrackNum: 2, Path: "/tmp/a2.flac"},
		{Title: "B1", Artist: "Beta", Album: "Album B", TrackNum: 1, Path: "/tmp/b1.flac"},
		{Title: "B2", Artist: "Beta", Album: "Album B", TrackNum: 2, Path: "/tmp/b2.flac"},
	}
	cfg := config.Default()
	cfg.GroupMode = "album"
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()

	m := NewModel("1.0.0", cfg, lib, p, nil)
	m.libraryView.SetSongs(songs)
	m.libraryView.SetGrouping(GroupAlbum)

	if !m.libraryView.SelectedIsGroup() {
		t.Fatal("expected cursor on first group header")
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if got := m.queue.Len(); got != 2 {
		t.Fatalf("expected 2 tracks queued from group 'a', got %d", got)
	}

	m.libraryView.MoveDown()
	if !m.libraryView.SelectedIsGroup() {
		t.Fatal("expected cursor on second group header")
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	items := m.queue.Items()
	if len(items) != 4 || items[0].Title != "B1" || items[1].Title != "B2" {
		t.Fatalf("expected group B inserted at front as play-next, got %+v", items)
	}

	m.libraryView.ToggleGroupAtCursor()
	m.libraryView.MoveDown()
	if m.libraryView.SelectedIsGroup() {
		t.Fatal("expected cursor on song inside expanded group B")
	}
	selected := *m.libraryView.SelectedSong()
	m.setQueueSourceFromCursor()
	m.queue.Select(selected)
	if qItems := m.queue.Items(); len(qItems) != 2 || qItems[0].Title != "B1" || qItems[1].Title != "B2" {
		t.Fatalf("expected entire group B [B1, B2] in queue, got %+v", qItems)
	}
	next, ok := m.queue.Next(true)
	if !ok || next.Title != "B2" {
		t.Fatalf("expected next track in group B to be B2, got %+v (ok=%v)", next, ok)
	}
	if m.queue.Len() != 2 {
		t.Fatalf("expected non-consuming queue to retain both tracks, got %d", m.queue.Len())
	}
	prev, ok := m.queue.Prev()
	if !ok || prev.Title != "B1" {
		t.Fatalf("expected Prev to go back to B1, got %+v (ok=%v)", prev, ok)
	}
	_, _ = m.queue.Next(true)
	m.queue.SetRepeat(config.RepeatOff)
	if _, ok := m.queue.Next(true); ok {
		t.Fatal("expected group queue to end after last track of group B")
	}
}

func TestAppleMusicLyricsViewNarrowAndWide(t *testing.T) {
	theme := NewTheme(ColorSignalTeal)
	lyr := metadata.ParseLRC("[00:00.00] First line\n[00:05.00] Second active line\n[00:10.00] Third upcoming line")
	snap := PlayerSnapshot{
		Song:       &library.Song{Title: "Shiori", Artist: "Sekai No Owari", Format: "FLAC"},
		IsPlaying:  true,
		Position:   6 * time.Second,
		Duration:   4 * time.Minute,
		ShowLyrics: true,
		Lyrics:     lyr,
	}

	wide := RenderPlayerView(theme, snap, 110, 30)
	if !strings.Contains(wide, "┃") || !strings.Contains(wide, "Second active line") {
		t.Fatalf("expected Apple Music active indicator in wide lyrics view, got:\n%s", wide)
	}

	narrow := RenderPlayerView(theme, snap, 70, 24)
	if !strings.Contains(narrow, "┃") || !strings.Contains(narrow, "Second active line") {
		t.Fatalf("expected lyrics view to render even on narrow terminals (<88 cols), got:\n%s", narrow)
	}

	t.Setenv("KITTY_WINDOW_ID", "1")
	kittyWide := RenderPlayerView(theme, snap, 110, 30)
	if !strings.Contains(kittyWide, "\x1b[1;38;2;255;255;255m\x1b]66;s=2;Second active line\x07\x1b[0m") {
		t.Fatalf("expected styled Kitty OSC 66 text sizing on active line, got:\n%s", kittyWide)
	}

	var manyLines []string
	for i := range 25 {
		manyLines = append(manyLines, "Unsynced lyric line "+string(rune('A'+i)))
	}
	unsynced := metadata.ParseLRC(strings.Join(manyLines, "\n"))
	snap.Lyrics = unsynced
	snap.LyricsScroll = 10
	unsyncedOut := RenderPlayerView(theme, snap, 110, 20)
	if !strings.Contains(unsyncedOut, "UNSYNCED LYRICS") {
		t.Fatalf("expected sticky UNSYNCED LYRICS header when scrolled, got:\n%s", unsyncedOut)
	}
	if LyricsMaxScroll(unsynced, 110, 20) <= 0 {
		t.Fatal("expected positive LyricsMaxScroll for long unsynced lyrics")
	}

	snap.Lyrics = nil
	empty := RenderPlayerView(theme, snap, 70, 24)
	if !strings.Contains(empty, "No lyrics available") {
		t.Fatalf("expected 'No lyrics available' fallback, got:\n%s", empty)
	}
}

func TestImageHiddenWhenUnsupported(t *testing.T) {
	for _, k := range []string{"KITTY_WINDOW_ID", "TERM", "TERM_PROGRAM", "GHOSTTY_RESOURCES_DIR", "WEZTERM_EXECUTABLE", "ITERM_SESSION_ID", "LC_TERMINAL", "WT_SESSION"} {
		t.Setenv(k, "")
	}
	if SupportsImageGraphics() {
		t.Fatal("expected SupportsImageGraphics to be false with cleared env")
	}
	for _, mode := range AvailableArtModes() {
		if mode == ArtImage {
			t.Fatal("expected ArtImage to be excluded from AvailableArtModes")
		}
	}
	for _, cand := range commandCompletions("art ") {
		if strings.Contains(cand, "image") {
			t.Fatalf("expected image excluded from autocomplete, got %q", cand)
		}
	}
	cfg := config.Default()
	cfg.ArtMode = string(ArtImage)
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()
	m := NewModel("1.0.0", cfg, lib, p, nil)
	if ParseArtMode(m.cfg.ArtMode) == ArtImage {
		t.Fatal("expected NewModel to fall back from image when unsupported")
	}
}
