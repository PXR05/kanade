package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strings"
	"testing"

	"kanade/internal/audio"
	"kanade/internal/config"
	"kanade/internal/library"
)

var ansiSeqRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func encodeSolidOrGradientPNG(t *testing.T, w, h int, fn func(x, y int) color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, fn(x, y))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestAlbumArtDarkVisibility(t *testing.T) {
	darkPNG := encodeSolidOrGradientPNG(t, 32, 32, func(x, y int) color.NRGBA {
		v := uint8(16 + (x*24)/32)
		return color.NRGBA{R: v, G: v, B: v + 4, A: 255}
	})

	for _, mode := range []ArtMode{ArtASCII, ArtShade, ArtBraille} {
		res := RenderAlbumArt(darkPNG, 16, 8, mode)
		plain := ansiSeqRe.ReplaceAllString(res.Rendered, "")
		visible := 0
		for _, r := range plain {
			if r != '\n' && r != ' ' && r != '\u2800' {
				visible++
			}
		}
		if visible == 0 {
			t.Errorf("mode %s rendered dark image as completely invisible", mode)
		}
	}
}

func TestAlbumArtDarkBackgroundWithBrightSubject(t *testing.T) {
	coverPNG := encodeSolidOrGradientPNG(t, 32, 32, func(x, y int) color.NRGBA {
		if x >= 10 && x < 22 && y >= 10 && y < 22 {
			return color.NRGBA{R: 255, G: 144, B: 64, A: 255}
		}
		return color.NRGBA{R: 6, G: 6, B: 14, A: 255}
	})

	for _, mode := range []ArtMode{ArtASCII, ArtShade} {
		res := RenderAlbumArt(coverPNG, 16, 8, mode)
		lines := strings.Split(res.Rendered, "\n")
		topRow := ansiSeqRe.ReplaceAllString(lines[0], "")
		visible := 0
		for _, r := range topRow {
			if r != ' ' && r != '\u2800' {
				visible++
			}
		}
		if visible == 0 {
			t.Errorf("mode %s made dark background row completely invisible", mode)
		}
	}
}

func TestAlbumArtHighlightContrast(t *testing.T) {
	brightPNG := encodeSolidOrGradientPNG(t, 32, 32, func(x, y int) color.NRGBA {
		v := uint8(170 + (x*85)/31)
		return color.NRGBA{R: v, G: v, B: v, A: 255}
	})

	for _, mode := range []ArtMode{ArtASCII, ArtShade} {
		res := RenderAlbumArt(brightPNG, 20, 10, mode)
		plain := ansiSeqRe.ReplaceAllString(res.Rendered, "")
		uniq := make(map[rune]struct{})
		for _, r := range plain {
			if r != '\n' {
				uniq[r] = struct{}{}
			}
		}
		if len(uniq) < 2 {
			t.Errorf("mode %s collapsed bright gradient into %d unique glyph(s)", mode, len(uniq))
		}
	}

	brailleRes := RenderAlbumArt(brightPNG, 20, 10, ArtBraille)
	if !strings.Contains(brailleRes.Rendered, "\x1b[38;2;") || !strings.Contains(brailleRes.Rendered, "\x1b[48;2;") {
		t.Errorf("braille mode should include both foreground and background ANSI colors")
	}
}

func TestToneMapAndLiftDarkColor(t *testing.T) {
	if got := toneMapLuma(0, 0, 255); got != 0 {
		t.Fatalf("toneMapLuma(0) = %v, want 0", got)
	}
	if got := toneMapLuma(255, 0, 255); got != 1 {
		t.Fatalf("toneMapLuma(255) = %v, want 1", got)
	}
	shadow := toneMapLuma(25.5, 0, 255)
	if shadow <= 0.10 {
		t.Fatalf("expected shadow lift above linear 0.10, got %v", shadow)
	}
	highlight := toneMapLuma(216.75, 0, 255)
	if highlight >= 0.85 {
		t.Fatalf("expected highlight headroom below linear 0.85, got %v", highlight)
	}

	lr, lg, lb := liftDarkColor(16, 20, 24)
	if lr <= 16 || lg <= 20 || lb <= 24 {
		t.Fatalf("expected dark color lift, got (%d,%d,%d)", lr, lg, lb)
	}
	mr, mg, mb := liftDarkColor(120, 140, 160)
	if mr != 120 || mg != 140 || mb != 160 {
		t.Fatalf("expected midtone color unchanged, got (%d,%d,%d)", mr, mg, mb)
	}
}

func TestImageProtocolsAndSextant(t *testing.T) {
	clearEnv := func() {
		for _, k := range []string{"KITTY_WINDOW_ID", "TERM", "TERM_PROGRAM", "GHOSTTY_RESOURCES_DIR", "ITERM_SESSION_ID", "LC_TERMINAL", "WT_SESSION"} {
			t.Setenv(k, "")
		}
	}

	pngBytes := encodeSolidOrGradientPNG(t, 32, 32, func(x, y int) color.NRGBA {
		return color.NRGBA{R: uint8(x * 8), G: uint8(y * 8), B: 160, A: 255}
	})

	clearEnv()
	t.Setenv("KITTY_WINDOW_ID", "1")
	if got := DetectImageProtocol(); got != ProtoKitty {
		t.Fatalf("expected ProtoKitty, got %q", got)
	}
	resKitty := RenderAlbumArt(pngBytes, 16, 8, ArtImage)
	if !strings.Contains(resKitty.Rendered, "\x1b_Ga=T") || len(strings.Split(resKitty.Rendered, "\n")) != 8 {
		t.Fatalf("unexpected kitty render output")
	}

	clearEnv()
	t.Setenv("ITERM_SESSION_ID", "w0t0p0")
	if got := DetectImageProtocol(); got != ProtoITerm2 {
		t.Fatalf("expected ProtoITerm2, got %q", got)
	}
	resITerm := RenderAlbumArt(pngBytes, 16, 8, ArtImage)
	if !strings.Contains(resITerm.Overlay, "\x1b]1337;File=inline=1;") || len(strings.Split(resITerm.Rendered, "\n")) != 8 {
		t.Fatalf("unexpected iTerm2 render output")
	}

	clearEnv()
	t.Setenv("WT_SESSION", "abc-123")
	if got := DetectImageProtocol(); got != ProtoSixel {
		t.Fatalf("expected ProtoSixel, got %q", got)
	}
	resSixel := RenderAlbumArt(pngBytes, 16, 8, ArtImage)
	if !strings.Contains(resSixel.Overlay, "\x1bP9;1;0q") || !strings.Contains(resSixel.Overlay, "\x1b\\") || len(strings.Split(resSixel.Rendered, "\n")) != 8 {
		t.Fatalf("unexpected Sixel render output")
	}

	cfg := config.Default()
	cfg.ArtMode = string(ArtImage)
	lib := library.New()
	p := audio.NewPlayer(cfg.Volume)
	defer p.Close()
	m := NewModel("1.0.2", cfg, lib, p, nil)
	m.width = 100
	m.height = 30
	m.view = ViewPlayer
	m.queue.Select(library.Song{Title: "Resonance", Artist: "HOME", Path: "/tmp/res.flac"})
	m.artRendered = resSixel.Rendered
	m.artOverlay = resSixel.Overlay
	view := m.View()
	if strings.Contains(view, artOverlayMarker) {
		t.Fatal("expected artOverlayMarker to be stripped from View()")
	}
	viewLines := strings.Split(view, "\n")
	lastLine := viewLines[len(viewLines)-1]
	if !strings.HasPrefix(lastLine, "\x1b[s\x1b[") || !strings.Contains(lastLine, "\x1bP9;1;0q") || !strings.Contains(lastLine, "\x1b\\\x1b[u") {
		t.Fatalf("expected Sixel overlay at start of footer line, got prefix %q", lastLine[:min(len(lastLine), 64)])
	}

	resSex := RenderAlbumArt(pngBytes, 16, 8, ArtSextant)
	if !strings.Contains(resSex.Rendered, "\x1b[38;2;") || len(strings.Split(resSex.Rendered, "\n")) != 8 {
		t.Fatalf("unexpected sextant render output")
	}

	if sextantRune(0) != ' ' || sextantRune(1) != 0x1FB00 || sextantRune(21) != '▌' ||
		sextantRune(42) != '▐' || sextantRune(62) != 0x1FB3B || sextantRune(63) != '█' {
		t.Fatalf("sextantRune mapping mismatch")
	}

	for _, alias := range []string{"image", "kitty", "iterm2", "sixel", "native", "graphics"} {
		if ParseArtMode(alias) != ArtImage {
			t.Fatalf("expected ParseArtMode(%q) == ArtImage", alias)
		}
	}
	if ParseArtMode("sextant") != ArtSextant {
		t.Fatalf("expected ParseArtMode(sextant) == ArtSextant")
	}
}

func TestParseProbeResponse(t *testing.T) {
	cases := []struct {
		name string
		resp string
		want ImageProtocol
	}{
		{"kitty ok", "\x1b_Gi=31;OK\x1b\\\x1b[?62;22c", ProtoKitty},
		{"sixel da1", "\x1b[?61;4;6;7;14;21;22;23;24;28;32;42c", ProtoSixel},
		{"sixel trailing 4", "\x1b[?62;4c", ProtoSixel},
		{"no sixel 42", "\x1b[?62;42;22c", ProtoNone},
		{"empty", "", ProtoNone},
	}
	for _, tc := range cases {
		if got := parseProbeResponse(tc.resp); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}

	if cw, ch := parseCellSizeResponse("\x1b[6;22;11t\x1b[?61;4c"); cw != 11 || ch != 22 {
		t.Errorf("parseCellSizeResponse got (%d,%d), want (11,22)", cw, ch)
	}
	if cw, ch := parseCellSizeResponse("\x1b[?61;4c"); cw != 0 || ch != 0 {
		t.Errorf("parseCellSizeResponse empty got (%d,%d), want (0,0)", cw, ch)
	}
}
