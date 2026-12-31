package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strings"
	"testing"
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

	for _, mode := range []ArtMode{ArtASCII, ArtShade, ArtBraille} {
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

	for _, mode := range []ArtMode{ArtASCII, ArtShade, ArtBraille} {
		res := RenderAlbumArt(brightPNG, 20, 10, mode)
		if mode == ArtBraille && strings.Contains(res.Rendered, "\x1b[48;2;") {
			t.Errorf("braille mode should not flood cells with background ANSI color")
		}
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
