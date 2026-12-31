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
	"math"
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

var ArtModes = []ArtMode{ArtASCII, ArtHalfBlock, ArtQuadrant, ArtKitty, ArtBraille, ArtShade}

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
	case "halfblock", "half":
		return ArtHalfBlock
	case "quadrant", "quad", "hq":
		return ArtQuadrant
	case "kitty":
		return ArtKitty
	case "braille", "dots":
		return ArtBraille
	case "shade", "blocks":
		return ArtShade
	default:
		return ArtASCII
	}
}

func NextArtMode(cur ArtMode) ArtMode {
	modes := AvailableArtModes()
	for i, m := range modes {
		if m == cur {
			return modes[(i+1)%len(modes)]
		}
	}
	return ArtASCII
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
	case ArtHalfBlock:
		rendered = renderHalfBlocks(img, cellWidth, cellHeight)
	case ArtQuadrant:
		rendered = renderQuadrant(img, cellWidth, cellHeight)
	case ArtKitty:
		rendered = renderKitty(img, cellWidth, cellHeight)
	case ArtBraille:
		rendered = renderBraille(img, cellWidth, cellHeight)
	case ArtShade:
		rendered = renderRamp(img, cellWidth, cellHeight, []rune("░▒▓█"), 0.45)
	default:
		rendered = renderRamp(img, cellWidth, cellHeight, []rune(".,:;-=+*ox#%@"), 0.25)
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
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return renderArtPlaceholder(cols, rows)
	}

	sample := sampleSquareRegion(img, cols, rows*2)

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
				solidErr += 2*dr*dr + 4*dg*dg + db*db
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
					errSum += 2*dr*dr + 4*dg*dg + db*db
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

var bayer4 = [4][4]float64{
	{-0.46875, 0.03125, -0.34375, 0.15625},
	{0.28125, -0.21875, 0.40625, -0.09375},
	{-0.28125, 0.21875, -0.40625, 0.09375},
	{0.46875, -0.03125, 0.34375, -0.15625},
}

func pixelLuma(r, g, b uint8) float64 {
	return 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
}

func lumaBounds(lumas []float64) (float64, float64) {
	if len(lumas) == 0 {
		return 0, 255
	}
	var hist [256]int
	for _, l := range lumas {
		hist[clampInt(int(math.Round(l)), 0, 255)]++
	}
	loTarget := max(len(lumas)*2/100, 1)
	hiTarget := max(len(lumas)*98/100, 1)
	pLo, pHi := 0, 255
	acc := 0
	for i := range 256 {
		acc += hist[i]
		if acc >= loTarget {
			pLo = i
			break
		}
	}
	acc = 0
	for i := range 256 {
		acc += hist[i]
		if acc >= hiTarget {
			pHi = i
			break
		}
	}
	lo := float64(pLo) * 0.65
	hi := 255.0 - (255.0-float64(pHi))*0.65
	if hi-lo < 48 {
		mid := (lo + hi) / 2
		lo = max(mid-24, 0)
		hi = min(lo+48, 255)
		lo = max(hi-48, 0)
	}
	return lo, hi
}

func toneMapLuma(lum, lo, hi float64) float64 {
	t := (lum - lo) / (hi - lo)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return 0.55*math.Pow(t, 0.55) + 0.45*t*t
}

func liftDarkColor(r, g, b uint8) (uint8, uint8, uint8) {
	lum := pixelLuma(r, g, b)
	if lum >= 72 {
		return r, g, b
	}
	t := lum / 72.0
	boost := (1.0 - t) * (1.0 - t) * 42.0
	nr := clampInt(int(math.Round(float64(r)+boost)), 0, 255)
	ng := clampInt(int(math.Round(float64(g)+boost)), 0, 255)
	nb := clampInt(int(math.Round(float64(b)+boost)), 0, 255)
	return uint8(nr), uint8(ng), uint8(nb)
}

func renderRamp(img image.Image, cols, rows int, ramp []rune, ditherAmp float64) string {
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return renderArtPlaceholder(cols, rows)
	}
	sample := sampleSquareRegion(img, cols, rows)

	type px struct{ r, g, b uint8 }
	pixels := make([]px, cols*rows)
	lumas := make([]float64, cols*rows)
	for row := range rows {
		for col := range cols {
			r, g, b := sample(col, row)
			i := row*cols + col
			pixels[i] = px{r, g, b}
			lumas[i] = pixelLuma(r, g, b)
		}
	}
	lo, hi := lumaBounds(lumas)
	maxIdx := float64(len(ramp) - 1)

	var out strings.Builder
	out.Grow(rows * cols * 22)
	for row := range rows {
		for col := range cols {
			i := row*cols + col
			p := pixels[i]
			mapped := toneMapLuma(lumas[i], lo, hi)
			pos := mapped*maxIdx + bayer4[row&3][col&3]*ditherAmp
			idx := clampInt(int(math.Round(pos)), 0, len(ramp)-1)
			r, g, b := liftDarkColor(p.r, p.g, p.b)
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

	type px struct{ r, g, b uint8 }
	grid := make([]px, pixW*pixH)
	lumas := make([]float64, pixW*pixH)
	for y := range pixH {
		for x := range pixW {
			r, g, b := sample(x, y)
			i := y*pixW + x
			grid[i] = px{r, g, b}
			lumas[i] = pixelLuma(r, g, b)
		}
	}
	lo, hi := lumaBounds(lumas)

	work := make([]float64, pixW*pixH)
	for i, l := range lumas {
		work[i] = 0.13 + 0.85*toneMapLuma(l, lo, hi)
	}

	litMask := make([]bool, pixW*pixH)
	diffuse := func(x, y int, delta float64) {
		if x >= 0 && x < pixW && y >= 0 && y < pixH {
			work[y*pixW+x] += delta
		}
	}
	for y := range pixH {
		for x := range pixW {
			i := y*pixW + x
			oldVal := work[i]
			var newVal float64
			if oldVal >= 0.5 {
				newVal = 1.0
				litMask[i] = true
			}
			errVal := oldVal - newVal
			diffuse(x+1, y, errVal*(7.0/16.0))
			diffuse(x-1, y+1, errVal*(3.0/16.0))
			diffuse(x, y+1, errVal*(5.0/16.0))
			diffuse(x+1, y+1, errVal*(1.0/16.0))
		}
	}

	var out strings.Builder
	out.Grow(rows * cols * 24)
	for row := range rows {
		for col := range cols {
			var mask rune
			var fr, fg, fb, lit uint32
			var ar, ag, ab uint32
			for dy := range 4 {
				py := row*4 + dy
				for dx := range 2 {
					pxIdx := py*pixW + (col*2 + dx)
					p := grid[pxIdx]
					ar += uint32(p.r)
					ag += uint32(p.g)
					ab += uint32(p.b)
					if litMask[pxIdx] {
						mask |= dotBit[dy][dx]
						fr += uint32(p.r)
						fg += uint32(p.g)
						fb += uint32(p.b)
						lit++
					}
				}
			}
			var r, g, b uint8
			if lit > 0 {
				r, g, b = liftDarkColor(uint8(fr/lit), uint8(fg/lit), uint8(fb/lit))
			} else {
				r, g, b = liftDarkColor(uint8(ar/8), uint8(ag/8), uint8(ab/8))
			}
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm%c", r, g, b, rune(0x2800)+mask)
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
