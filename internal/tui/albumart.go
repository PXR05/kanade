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
	ArtSextant   ArtMode = "sextant"
	ArtImage     ArtMode = "image"
	ArtBraille   ArtMode = "braille"
	ArtASCII     ArtMode = "ascii"
	ArtShade     ArtMode = "shade"
)

var ArtModes = []ArtMode{ArtASCII, ArtHalfBlock, ArtQuadrant, ArtSextant, ArtImage, ArtBraille, ArtShade}

type ImageProtocol string

const (
	ProtoNone   ImageProtocol = ""
	ProtoKitty  ImageProtocol = "kitty"
	ProtoITerm2 ImageProtocol = "iterm2"
	ProtoSixel  ImageProtocol = "sixel"
)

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

var (
	probedProtocol   ImageProtocol
	probedCellW      int
	probedCellH      int
	probedCellAspect float64
)

func ProbeImageProtocol() ImageProtocol {
	proto, cw, ch := probeImageProtocolRaw()
	if cw > 0 && ch > 0 {
		probedCellW = cw
		probedCellH = ch
	}
	if aspect := probeCellAspectRaw(); aspect > 0 {
		probedCellAspect = aspect
	} else if cw > 0 && ch > 0 && !(cw == 10 && ch == 20) {
		a := float64(ch) / float64(cw)
		if a >= 1.2 && a <= 4.0 {
			probedCellAspect = a
		}
	}
	if envProto := detectImageProtocolEnv(); envProto != ProtoNone {
		probedProtocol = envProto
		return envProto
	}
	probedProtocol = proto
	return probedProtocol
}

func cellAspectRatio() float64 {
	if probedCellAspect >= 1.2 && probedCellAspect <= 4.0 {
		return probedCellAspect
	}
	return 2.15
}

func cellPixelSize() (int, int) {
	if probedCellW > 0 && probedCellH > 0 {
		return probedCellW, probedCellH
	}
	if os.Getenv("WT_SESSION") != "" {
		return 10, 20
	}
	return 8, 16
}

func detectImageProtocolEnv() ImageProtocol {
	if isKittyOrGhostty() {
		return ProtoKitty
	}
	prog := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	if prog == "wezterm" || prog == "konsole" {
		return ProtoKitty
	}
	if os.Getenv("ITERM_SESSION_ID") != "" || strings.EqualFold(os.Getenv("LC_TERMINAL"), "iterm2") {
		return ProtoITerm2
	}
	switch prog {
	case "iterm.app", "tabby", "rio", "hyper":
		return ProtoITerm2
	case "foot", "mintty":
		return ProtoSixel
	}
	if os.Getenv("WT_SESSION") != "" {
		return ProtoSixel
	}
	term := strings.ToLower(os.Getenv("TERM"))
	if strings.Contains(term, "foot") || strings.Contains(term, "sixel") ||
		strings.Contains(term, "mlterm") || strings.Contains(term, "vt340") {
		return ProtoSixel
	}
	return ProtoNone
}

func DetectImageProtocol() ImageProtocol {
	if proto := detectImageProtocolEnv(); proto != ProtoNone {
		return proto
	}
	return probedProtocol
}

func SupportsImageGraphics() bool {
	return DetectImageProtocol() != ProtoNone
}

func SupportsKittyTextSizing() bool {
	return isKittyOrGhostty()
}

func AvailableArtModes() []ArtMode {
	if SupportsImageGraphics() {
		return ArtModes
	}
	out := make([]ArtMode, 0, len(ArtModes)-1)
	for _, m := range ArtModes {
		if m != ArtImage {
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
	case "sextant", "sex":
		return ArtSextant
	case "image", "img", "native", "graphics", "kitty", "iterm", "iterm2", "sixel":
		return ArtImage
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

const artOverlayMarker = "\x1b]9999;kanade-art\x07"

type ArtResult struct {
	Rendered      string
	Overlay       string
	DominantColor string
}

func placeArtOverlay(body, overlay string) (string, string) {
	if !strings.Contains(body, artOverlayMarker) {
		return body, ""
	}
	lines := strings.Split(body, "\n")
	row, col := 0, 0
	for i, line := range lines {
		if idx := strings.Index(line, artOverlayMarker); idx >= 0 {
			row = i + 1
			col = lipgloss.Width(line[:idx]) + 1
			lines[i] = line[:idx] + line[idx+len(artOverlayMarker):]
			break
		}
	}
	clean := strings.Join(lines, "\n")
	if overlay == "" || row <= 0 || col <= 0 {
		return clean, ""
	}
	return clean, fmt.Sprintf("\x1b[s\x1b[%d;%dH%s\x1b[u", row, col, overlay)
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
	var rendered, overlay string
	switch mode {
	case ArtHalfBlock:
		rendered = renderHalfBlocks(img, cellWidth, cellHeight)
	case ArtQuadrant:
		rendered = renderQuadrant(img, cellWidth, cellHeight)
	case ArtSextant:
		rendered = renderSextant(img, cellWidth, cellHeight)
	case ArtImage:
		rendered, overlay = renderImage(img, cellWidth, cellHeight)
	case ArtBraille:
		rendered = renderBraille(img, cellWidth, cellHeight)
	case ArtShade:
		rendered = renderRamp(img, cellWidth, cellHeight, []rune("░▒▓█"), 0.45)
	default:
		rendered = renderRamp(img, cellWidth, cellHeight, []rune(".,:;-=+*ox#%@"), 0.25)
	}
	return ArtResult{
		Rendered:      rendered,
		Overlay:       overlay,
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

func sextantRune(mask int) rune {
	switch {
	case mask <= 0:
		return ' '
	case mask == 21:
		return '▌'
	case mask == 42:
		return '▐'
	case mask >= 63:
		return '█'
	case mask < 21:
		return rune(0x1FB00 + mask - 1)
	case mask < 42:
		return rune(0x1FB00 + mask - 2)
	default:
		return rune(0x1FB00 + mask - 3)
	}
}

func renderSextant(img image.Image, cols, rows int) string {
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return renderArtPlaceholder(cols, rows)
	}

	sample := sampleSquareRegion(img, cols*2, rows*3)
	var out strings.Builder
	out.Grow(rows * cols * 34)

	type rgb struct{ r, g, b int }
	for row := range rows {
		for col := range cols {
			var p [6]rgb
			for sy := range 3 {
				for sx := range 2 {
					r, g, b := sample(col*2+sx, row*3+sy)
					p[sy*2+sx] = rgb{int(r), int(g), int(b)}
				}
			}

			avgR := (p[0].r + p[1].r + p[2].r + p[3].r + p[4].r + p[5].r) / 6
			avgG := (p[0].g + p[1].g + p[2].g + p[3].g + p[4].g + p[5].g) / 6
			avgB := (p[0].b + p[1].b + p[2].b + p[3].b + p[4].b + p[5].b) / 6
			bestMask := 63
			bestErr := 0
			for i := range 6 {
				dr, dg, db := p[i].r-avgR, p[i].g-avgG, p[i].b-avgB
				bestErr += 2*dr*dr + 4*dg*dg + db*db
			}
			bestFG := rgb{avgR, avgG, avgB}
			bestBG := bestFG

			for mask := 1; mask <= 31; mask++ {
				var fr, fg, fb, fc int
				var br, bg, bb, bc int
				for i := range 6 {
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
				for i := range 6 {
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
				bestFG.r, bestFG.g, bestFG.b, bestBG.r, bestBG.g, bestBG.b, sextantRune(bestMask))
		}
		out.WriteString("\x1b[0m")
		if row < rows-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func renderImage(img image.Image, cols, rows int) (string, string) {
	switch DetectImageProtocol() {
	case ProtoKitty:
		return renderKitty(img, cols, rows), ""
	case ProtoITerm2:
		return renderITerm2(img, cols, rows)
	case ProtoSixel:
		return renderSixel(img, cols, rows)
	default:
		return renderHalfBlocks(img, cols, rows), ""
	}
}

func encodeSquarePNG(img image.Image, maxDim int) ([]byte, bool) {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, false
	}

	target := min(min(srcW, srcH), maxDim)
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
		return nil, false
	}
	return pngBuf.Bytes(), true
}

func writeBlankBox(out *strings.Builder, cols, rows int) {
	blankRow := strings.Repeat(" ", cols)
	for row := range rows {
		out.WriteString(blankRow)
		if row < rows-1 {
			out.WriteByte('\n')
		}
	}
}

func renderKitty(img image.Image, cols, rows int) string {
	pngBytes, ok := encodeSquarePNG(img, 320)
	if !ok {
		return renderHalfBlocks(img, cols, rows)
	}

	encoded := base64.StdEncoding.EncodeToString(pngBytes)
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

	writeBlankBox(&out, cols, rows)
	return out.String()
}

func renderITerm2(img image.Image, cols, rows int) (string, string) {
	pngBytes, ok := encodeSquarePNG(img, 320)
	if !ok {
		return renderHalfBlocks(img, cols, rows), ""
	}

	encoded := base64.StdEncoding.EncodeToString(pngBytes)
	overlay := fmt.Sprintf("\x1b]1337;File=inline=1;size=%d;width=%d;height=%d;preserveAspectRatio=1:%s\x07",
		len(pngBytes), cols, rows, encoded)
	var box strings.Builder
	box.Grow(len(artOverlayMarker) + rows*(cols+1))
	box.WriteString(artOverlayMarker)
	writeBlankBox(&box, cols, rows)
	return box.String(), overlay
}

func renderSixel(img image.Image, cols, rows int) (string, string) {
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return renderArtPlaceholder(cols, rows), ""
	}

	cellW, cellH := cellPixelSize()
	pixW := max(cols*cellW, 64)
	pixH := max(rows*cellH, 64)
	if m := max(pixW, pixH); m > 1536 {
		pixW = pixW * 1536 / m
		pixH = pixH * 1536 / m
	}
	if rem := pixH % 6; rem != 0 {
		pixH -= rem
	}
	if pixH < 6 {
		pixH = 6
	}

	sample := sampleSquareRegion(img, pixW, pixH)
	buf := make([][3]float64, pixW*pixH)
	for y := range pixH {
		for x := range pixW {
			r, g, b := sample(x, y)
			buf[y*pixW+x] = [3]float64{float64(r), float64(g), float64(b)}
		}
	}

	levels := [6]float64{0, 51, 102, 153, 204, 255}
	idxGrid := make([]uint8, pixW*pixH)
	used := [216]bool{}
	diffuse := func(x, y int, er, eg, eb, w float64) {
		if x >= 0 && x < pixW && y >= 0 && y < pixH {
			p := &buf[y*pixW+x]
			p[0] += er * w
			p[1] += eg * w
			p[2] += eb * w
		}
	}
	for y := range pixH {
		for x := range pixW {
			i := y*pixW + x
			r := buf[i][0]
			g := buf[i][1]
			b := buf[i][2]
			ri := clampInt(int(math.Round(r/51.0)), 0, 5)
			gi := clampInt(int(math.Round(g/51.0)), 0, 5)
			bi := clampInt(int(math.Round(b/51.0)), 0, 5)
			ci := uint8(ri*36 + gi*6 + bi)
			idxGrid[i] = ci
			used[ci] = true
			er := r - levels[ri]
			eg := g - levels[gi]
			eb := b - levels[bi]
			diffuse(x+1, y, er, eg, eb, 7.0/16.0)
			diffuse(x-1, y+1, er, eg, eb, 3.0/16.0)
			diffuse(x, y+1, er, eg, eb, 5.0/16.0)
			diffuse(x+1, y+1, er, eg, eb, 1.0/16.0)
		}
	}

	var out strings.Builder
	out.Grow(pixW*pixH/2 + 512)
	fmt.Fprintf(&out, "\x1bP9;1;0q\"1;1;%d;%d", pixW, pixH)

	for ci := range 216 {
		if !used[ci] {
			continue
		}
		ri := ci / 36
		gi := (ci / 6) % 6
		bi := ci % 6
		fmt.Fprintf(&out, "#%d;2;%d;%d;%d", ci, ri*20, gi*20, bi*20)
	}

	bands := pixH / 6
	rowMasks := make([]byte, pixW)
	for band := range bands {
		baseY := band * 6
		bandUsed := [216]bool{}
		for dy := range 6 {
			off := (baseY + dy) * pixW
			for x := range pixW {
				bandUsed[idxGrid[off+x]] = true
			}
		}

		firstColor := true
		for ci := range 216 {
			if !bandUsed[ci] {
				continue
			}
			c := uint8(ci)
			lastNonZero := -1
			for x := range pixW {
				var mask byte
				for dy := range 6 {
					if idxGrid[(baseY+dy)*pixW+x] == c {
						mask |= 1 << dy
					}
				}
				rowMasks[x] = mask
				if mask != 0 {
					lastNonZero = x
				}
			}
			if lastNonZero < 0 {
				continue
			}
			if !firstColor {
				out.WriteByte('$')
			}
			firstColor = false
			fmt.Fprintf(&out, "#%d", ci)

			x := 0
			for x <= lastNonZero {
				ch := byte(0x3F) + rowMasks[x]
				run := 1
				for x+run <= lastNonZero && byte(0x3F)+rowMasks[x+run] == ch {
					run++
				}
				if run >= 4 {
					fmt.Fprintf(&out, "!%d%c", run, ch)
				} else {
					for range run {
						out.WriteByte(ch)
					}
				}
				x += run
			}
		}
		if band < bands-1 {
			out.WriteByte('-')
		}
	}

	out.WriteString("\x1b\\")
	var box strings.Builder
	box.Grow(len(artOverlayMarker) + rows*(cols+1))
	box.WriteString(artOverlayMarker)
	writeBlankBox(&box, cols, rows)
	return box.String(), out.String()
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
