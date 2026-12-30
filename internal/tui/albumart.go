package tui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	_ "golang.org/x/image/webp"
)

type ArtMode string

const (
	ArtHalfBlock ArtMode = "halfblock"
	ArtQuadrant  ArtMode = "quadrant"
	ArtKitty     ArtMode = "kitty"
	ArtBraille   ArtMode = "braille"
	ArtASCII     ArtMode = "ascii"
	ArtShade     ArtMode = "shade"
)

var ArtModes = []ArtMode{ArtHalfBlock, ArtQuadrant, ArtKitty, ArtBraille, ArtASCII, ArtShade}

func isKittyOrGhostty() bool {
	if os.Getenv("KITTY_WINDOW_ID") != "" || os.Getenv("GHOSTTY_RESOURCES_DIR") != "" {
		return true
	}
	term := strings.ToLower(os.Getenv("TERM"))
	if strings.Contains(term, "kitty") || strings.Contains(term, "ghostty") {
		return true
	}
	prog := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	return prog == "kitty" || prog == "ghostty"
}

func SupportsKittyGraphics() bool {
	if isKittyOrGhostty() {
		return true
	}
	prog := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	return prog == "wezterm" || prog == "konsole"
}

func SupportsKittyTextSizing() bool {
	return isKittyOrGhostty()
}

func AvailableArtModes() []ArtMode {
	if SupportsKittyGraphics() {
		return ArtModes
	}
	out := make([]ArtMode, 0, len(ArtModes)-1)
	for _, m := range ArtModes {
		if m != ArtKitty {
			out = append(out, m)
		}
	}
	return out
}

func ParseArtMode(s string) ArtMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "quadrant", "quad", "hq":
		return ArtQuadrant
	case "kitty":
		return ArtKitty
	case "braille", "dots":
		return ArtBraille
	case "ascii", "char", "text":
		return ArtASCII
	case "shade", "blocks":
		return ArtShade
	default:
		return ArtHalfBlock
	}
}

func NextArtMode(cur ArtMode) ArtMode {
	modes := AvailableArtModes()
	for i, m := range modes {
		if m == cur {
			return modes[(i+1)%len(modes)]
		}
	}
	return ArtHalfBlock
}

func KittyClearSeq() string {
	return "\x1b_Ga=d,d=a,q=2\x1b\\"
}

type ArtResult struct {
	Rendered      string
	DominantColor string
}

func RenderAlbumArt(imgBytes []byte, cellWidth, cellHeight int, mode ArtMode) ArtResult {
	if cellWidth < 8 {
		cellWidth = 8
	}
	if cellHeight < 4 {
		cellHeight = 4
	}
	if len(imgBytes) == 0 {
		return ArtResult{
			Rendered:      renderArtPlaceholder(cellWidth, cellHeight),
			DominantColor: ColorSignalTeal,
		}
	}

	img, _, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		return ArtResult{
			Rendered:      renderArtPlaceholder(cellWidth, cellHeight),
			DominantColor: ColorSignalTeal,
		}
	}

	dominant := extractDominantColor(img)
	var rendered string
	switch mode {
	case ArtQuadrant:
		rendered = renderQuadrant(img, cellWidth, cellHeight)
	case ArtKitty:
		rendered = renderKitty(img, cellWidth, cellHeight)
	case ArtBraille:
		rendered = renderBraille(img, cellWidth, cellHeight)
	case ArtASCII:
		rendered = renderRamp(img, cellWidth, cellHeight, []rune(" .:-=+*#%@"))
	case ArtShade:
		rendered = renderRamp(img, cellWidth, cellHeight, []rune(" ░▒▓█"))
	default:
		rendered = renderHalfBlocks(img, cellWidth, cellHeight)
	}
	return ArtResult{
		Rendered:      rendered,
		DominantColor: AdjustForContrast(dominant),
	}
}

func renderArtPlaceholder(w, h int) string {
	return lipgloss.NewStyle().
		Width(w).
		Height(h).
		Border(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(ColorBorder)).
		Foreground(lipgloss.Color(ColorMuted)).
		Align(lipgloss.Center, lipgloss.Center).
		Render("♪\nNO COVER")
}

func renderHalfBlocks(img image.Image, cols, rows int) string {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return renderArtPlaceholder(cols, rows)
	}

	sq := min(srcW, srcH)
	offX := bounds.Min.X + (srcW-sq)/2
	offY := bounds.Min.Y + (srcH-sq)/2

	pixW := cols
	pixH := rows * 2

	sample := func(px, py int) (uint8, uint8, uint8) {
		x0 := offX + (px*sq)/pixW
		y0 := offY + (py*sq)/pixH
		x1 := offX + ((px+1)*sq)/pixW
		y1 := offY + ((py+1)*sq)/pixH
		if x1 <= x0 {
			x1 = x0 + 1
		}
		if y1 <= y0 {
			y1 = y0 + 1
		}
		stepX := max((x1-x0)/3, 1)
		stepY := max((y1-y0)/3, 1)

		var sr, sg, sb, count uint32
		for y := y0; y < y1 && y < offY+sq; y += stepY {
			for x := x0; x < x1 && x < offX+sq; x += stepX {
				r, g, b, _ := img.At(x, y).RGBA()
				sr += r >> 8
				sg += g >> 8
				sb += b >> 8
				count++
			}
		}
		if count == 0 {
			return 0, 0, 0
		}
		return uint8(sr / count), uint8(sg / count), uint8(sb / count)
	}

	var out strings.Builder
	out.Grow(rows * cols * 28)

	for row := range rows {
		topY := row * 2
		botY := topY + 1
		for col := range cols {
			tr, tg, tb := sample(col, topY)
			br, bg, bb := sample(col, botY)
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", tr, tg, tb, br, bg, bb)
		}
		out.WriteString("\x1b[0m")
		if row < rows-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func sampleSquareRegion(img image.Image, pixW, pixH int) func(px, py int) (uint8, uint8, uint8) {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	sq := min(srcW, srcH)
	offX := bounds.Min.X + (srcW-sq)/2
	offY := bounds.Min.Y + (srcH-sq)/2

	return func(px, py int) (uint8, uint8, uint8) {
		x0 := offX + (px*sq)/pixW
		y0 := offY + (py*sq)/pixH
		x1 := offX + ((px+1)*sq)/pixW
		y1 := offY + ((py+1)*sq)/pixH
		if x1 <= x0 {
			x1 = x0 + 1
		}
		if y1 <= y0 {
			y1 = y0 + 1
		}
		stepX := max((x1-x0)/6, 1)
		stepY := max((y1-y0)/6, 1)

		var sr, sg, sb, count uint32
		for y := y0; y < y1 && y < offY+sq; y += stepY {
			for x := x0; x < x1 && x < offX+sq; x += stepX {
				r, g, b, _ := img.At(x, y).RGBA()
				sr += r >> 8
				sg += g >> 8
				sb += b >> 8
				count++
			}
		}
		if count == 0 {
			return 0, 0, 0
		}
		return uint8(sr / count), uint8(sg / count), uint8(sb / count)
	}
}

func renderQuadrant(img image.Image, cols, rows int) string {
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return renderArtPlaceholder(cols, rows)
	}

	quadChars := [16]rune{
		' ', '▘', '▝', '▀',
		'▖', '▌', '▞', '▛',
		'▗', '▚', '▐', '▜',
		'▄', '▙', '▟', '█',
	}

	sample := sampleSquareRegion(img, cols*2, rows*2)
	var out strings.Builder
	out.Grow(rows * cols * 32)

	type rgb struct{ r, g, b int }
	for row := range rows {
		for col := range cols {
			var p [4]rgb
			r0, g0, b0 := sample(col*2, row*2)
			r1, g1, b1 := sample(col*2+1, row*2)
			r2, g2, b2 := sample(col*2, row*2+1)
			r3, g3, b3 := sample(col*2+1, row*2+1)
			p[0] = rgb{int(r0), int(g0), int(b0)}
			p[1] = rgb{int(r1), int(g1), int(b1)}
			p[2] = rgb{int(r2), int(g2), int(b2)}
			p[3] = rgb{int(r3), int(g3), int(b3)}

			bestMask := 15
			bestErr := int(1<<31 - 1)
			var bestFG, bestBG rgb

			avgR := (p[0].r + p[1].r + p[2].r + p[3].r) / 4
			avgG := (p[0].g + p[1].g + p[2].g + p[3].g) / 4
			avgB := (p[0].b + p[1].b + p[2].b + p[3].b) / 4
			solidErr := 0
			for i := range 4 {
				dr, dg, db := p[i].r-avgR, p[i].g-avgG, p[i].b-avgB
				solidErr += dr*dr + dg*dg + db*db
			}
			bestErr = solidErr
			bestFG = rgb{avgR, avgG, avgB}
			bestBG = bestFG

			for mask := 1; mask <= 7; mask++ {
				var fr, fg, fb, fc int
				var br, bg, bb, bc int
				for i := range 4 {
					if (mask>>i)&1 == 1 {
						fr += p[i].r
						fg += p[i].g
						fb += p[i].b
						fc++
					} else {
						br += p[i].r
						bg += p[i].g
						bb += p[i].b
						bc++
					}
				}
				fCol := rgb{fr / fc, fg / fc, fb / fc}
				bCol := rgb{br / bc, bg / bc, bb / bc}
				errSum := 0
				for i := range 4 {
					target := bCol
					if (mask>>i)&1 == 1 {
						target = fCol
					}
					dr, dg, db := p[i].r-target.r, p[i].g-target.g, p[i].b-target.b
					errSum += dr*dr + dg*dg + db*db
				}
				if errSum < bestErr {
					bestErr = errSum
					bestMask = mask
					bestFG = fCol
					bestBG = bCol
				}
			}

			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm%c",
				bestFG.r, bestFG.g, bestFG.b, bestBG.r, bestBG.g, bestBG.b, quadChars[bestMask])
		}
		out.WriteString("\x1b[0m")
		if row < rows-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func renderRamp(img image.Image, cols, rows int, ramp []rune) string {
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return renderArtPlaceholder(cols, rows)
	}
	sample := sampleSquareRegion(img, cols, rows)

	var out strings.Builder
	out.Grow(rows * cols * 22)
	for row := range rows {
		for col := range cols {
			r, g, b := sample(col, row)
			lum := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
			idx := clampInt(int(lum*float64(len(ramp)-1)/255.0), 0, len(ramp)-1)
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm%c", r, g, b, ramp[idx])
		}
		out.WriteString("\x1b[0m")
		if row < rows-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func renderBraille(img image.Image, cols, rows int) string {
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return renderArtPlaceholder(cols, rows)
	}
	pixW := cols * 2
	pixH := rows * 4
	sample := sampleSquareRegion(img, pixW, pixH)

	dotBit := [4][2]rune{
		{0x01, 0x08},
		{0x02, 0x10},
		{0x04, 0x20},
		{0x40, 0x80},
	}

	type px struct{ r, g, b, l uint8 }
	grid := make([]px, pixW*pixH)
	for y := range pixH {
		for x := range pixW {
			r, g, b := sample(x, y)
			l := uint8(0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b))
			grid[y*pixW+x] = px{r, g, b, l}
		}
	}

	var out strings.Builder
	out.Grow(rows * cols * 34)
	for row := range rows {
		for col := range cols {

			minL, maxL := uint8(255), uint8(0)
			for dy := range 4 {
				py := row*4 + dy
				for dx := range 2 {
					l := grid[py*pixW+(col*2+dx)].l
					if l < minL {
						minL = l
					}
					if l > maxL {
						maxL = l
					}
				}
			}
			thresh := uint8((int(minL) + int(maxL)) / 2)

			var mask rune
			var fr, fg, fb, lit uint32
			var br, bg, bb, unlit uint32
			for dy := range 4 {
				py := row*4 + dy
				for dx := range 2 {
					p := grid[py*pixW+(col*2+dx)]
					if p.l > thresh || (maxL == minL && p.l >= 128) {
						mask |= dotBit[dy][dx]
						fr += uint32(p.r)
						fg += uint32(p.g)
						fb += uint32(p.b)
						lit++
					} else {
						br += uint32(p.r)
						bg += uint32(p.g)
						bb += uint32(p.b)
						unlit++
					}
				}
			}
			var fcr, fcg, fcb, bcr, bcg, bcb uint8
			if lit > 0 {
				fcr, fcg, fcb = uint8(fr/lit), uint8(fg/lit), uint8(fb/lit)
			}
			if unlit > 0 {
				bcr, bcg, bcb = uint8(br/unlit), uint8(bg/unlit), uint8(bb/unlit)
			}
			if lit == 0 {
				fcr, fcg, fcb = bcr, bcg, bcb
			}
			if unlit == 0 {
				bcr, bcg, bcb = fcr, fcg, fcb
			}
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm%c", fcr, fcg, fcb, bcr, bcg, bcb, rune(0x2800)+mask)
		}
		out.WriteString("\x1b[0m")
		if row < rows-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func renderKitty(img image.Image, cols, rows int) string {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return renderArtPlaceholder(cols, rows)
	}

	target := min(min(srcW, srcH), 320)
	if target < 64 {
		target = 64
	}
	dst := image.NewNRGBA(image.Rect(0, 0, target, target))
	sample := sampleSquareRegion(img, target, target)
	for y := range target {
		for x := range target {
			r, g, b := sample(x, y)
			dst.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, dst); err != nil {
		return renderHalfBlocks(img, cols, rows)
	}

	encoded := base64.StdEncoding.EncodeToString(pngBuf.Bytes())
	const chunkSize = 4096

	var out strings.Builder
	out.Grow(len(encoded) + rows*(cols+2) + 128)
	out.WriteString(KittyClearSeq())

	for i := 0; i < len(encoded); i += chunkSize {
		end := min(i+chunkSize, len(encoded))
		more := 1
		if end == len(encoded) {
			more = 0
		}
		if i == 0 {
			fmt.Fprintf(&out, "\x1b_Ga=T,f=100,c=%d,r=%d,C=1,q=2,m=%d;%s\x1b\\", cols, rows, more, encoded[i:end])
		} else {
			fmt.Fprintf(&out, "\x1b_Gm=%d;%s\x1b\\", more, encoded[i:end])
		}
	}

	blankRow := strings.Repeat(" ", cols)
	for row := range rows {
		out.WriteString(blankRow)
		if row < rows-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func extractDominantColor(img image.Image) string {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	stepX := max(w/24, 1)
	stepY := max(h/24, 1)

	buckets := make(map[uint32]int, 256)
	var bestKey uint32
	bestScore := 0

	for y := bounds.Min.Y; y < bounds.Max.Y; y += stepY {
		for x := bounds.Min.X; x < bounds.Max.X; x += stepX {
			r, g, b, a := img.At(x, y).RGBA()
			if a < 0x8000 {
				continue
			}
			r8 := uint8((r >> 8) & 0xE0)
			g8 := uint8((g >> 8) & 0xE0)
			b8 := uint8((b >> 8) & 0xE0)

			maxC := max(r8, max(g8, b8))
			minC := min(r8, min(g8, b8))
			if maxC < 40 {
				continue
			}

			satBonus := 1 + int(maxC-minC)/32
			key := uint32(r8)<<16 | uint32(g8)<<8 | uint32(b8)
			buckets[key] += satBonus
			if buckets[key] > bestScore {
				bestScore = buckets[key]
				bestKey = key
			}
		}
	}

	if bestScore == 0 {
		return ColorSignalTeal
	}
	r := uint8((bestKey >> 16) & 0xFF)
	g := uint8((bestKey >> 8) & 0xFF)
	b := uint8(bestKey & 0xFF)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}
