package tui

import (
	"bytes"
	"encoding/json"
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

type wtSettings struct {
	Profiles struct {
		Defaults struct {
			Font wtFontSettings `json:"font"`
		} `json:"defaults"`
	} `json:"profiles"`
}

type wtFontSettings struct {
	Size       float64         `json:"size"`
	CellHeight json.RawMessage `json:"cellHeight"`
	CellWidth  json.RawMessage `json:"cellWidth"`
}

func parseWTSettingsCellAspect(data []byte) float64 {
	var cfg wtSettings
	if err := json.Unmarshal(stripJSONC(data), &cfg); err != nil {
		return 0
	}
	font := cfg.Profiles.Defaults.Font
	size := font.Size
	if size <= 0 {
		size = 12
	}
	h, hasH := parseWTCellDim(font.CellHeight, size)
	w, hasW := parseWTCellDim(font.CellWidth, size)
	if !hasH && !hasW {
		return 0
	}
	if !hasH {
		h = 1.2
	}
	if !hasW {
		w = 0.6
	}
	if w <= 0 {
		return 0
	}
	aspect := h / w
	if aspect < 1.2 || aspect > 4.0 {
		return 0
	}
	return aspect
}

func parseWTCellDim(raw json.RawMessage, fontSize float64) (float64, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false
	}
	if unq, err := strconv.Unquote(s); err == nil {
		s = strings.TrimSpace(unq)
	}
	if s == "" {
		return 0, false
	}
	lower := strings.ToLower(s)
	switch {
	case strings.HasSuffix(lower, "%"):
		v, err := strconv.ParseFloat(strings.TrimSpace(lower[:len(lower)-1]), 64)
		if err != nil || v <= 0 {
			return 0, false
		}
		return v / 100.0, true
	case strings.HasSuffix(lower, "px"):
		v, err := strconv.ParseFloat(strings.TrimSpace(lower[:len(lower)-2]), 64)
		if err != nil || v <= 0 {
			return 0, false
		}
		return v / (fontSize * 96.0 / 72.0), true
	case strings.HasSuffix(lower, "pt"):
		v, err := strconv.ParseFloat(strings.TrimSpace(lower[:len(lower)-2]), 64)
		if err != nil || v <= 0 {
			return 0, false
		}
		return v / fontSize, true
	case strings.HasSuffix(lower, "ch"):
		v, err := strconv.ParseFloat(strings.TrimSpace(lower[:len(lower)-2]), 64)
		if err != nil || v <= 0 {
			return 0, false
		}
		return v * 0.6, true
	default:
		v, err := strconv.ParseFloat(lower, 64)
		if err != nil || v <= 0 {
			return 0, false
		}
		return v, true
	}
}

func stripJSONC(data []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(data))
	inStr := false
	esc := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inStr {
			out.WriteByte(c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			out.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(data) && data[i+1] == '/' {
			i += 2
			for i < len(data) && data[i] != '\n' {
				i++
			}
			if i < len(data) {
				out.WriteByte('\n')
			}
			continue
		}
		if c == '/' && i+1 < len(data) && data[i+1] == '*' {
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(data) && (data[j] == ' ' || data[j] == '\t' || data[j] == '\r' || data[j] == '\n') {
				j++
			}
			if j < len(data) && (data[j] == '}' || data[j] == ']') {
				continue
			}
		}
		out.WriteByte(c)
	}
	return out.Bytes()
}
