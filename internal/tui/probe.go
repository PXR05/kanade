package tui

import (
	"strconv"
	"strings"
)

func parseProbeResponse(resp string) ImageProtocol {
	if strings.Contains(resp, "\x1b_Gi=31;OK") {
		return ProtoKitty
	}
	if idx := strings.Index(resp, "\x1b[?"); idx >= 0 {
		rest := resp[idx+3:]
		if end := strings.IndexByte(rest, 'c'); end >= 0 {
			for _, tok := range strings.Split(rest[:end], ";") {
				if tok == "4" {
					return ProtoSixel
				}
			}
		}
	}
	return ProtoNone
}

func parseCellSizeResponse(resp string) (int, int) {
	idx := strings.Index(resp, "\x1b[6;")
	if idx < 0 {
		return 0, 0
	}
	rest := resp[idx+4:]
	end := strings.IndexByte(rest, 't')
	if end < 0 {
		return 0, 0
	}
	parts := strings.Split(rest[:end], ";")
	if len(parts) != 2 {
		return 0, 0
	}
	cellH, errH := strconv.Atoi(parts[0])
	cellW, errW := strconv.Atoi(parts[1])
	if errH != nil || errW != nil || cellW <= 0 || cellH <= 0 || cellW > 64 || cellH > 128 {
		return 0, 0
	}
	return cellW, cellH
}
