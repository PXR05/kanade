package metadata

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dhowden/tag"
)

type LyricLine struct {
	Time time.Duration
	Text string
}

type Lyrics struct {
	Lines  []LyricLine
	Synced bool
}

var lrcTagRe = regexp.MustCompile(`\[(\d{1,2}):(\d{2})(?:[.:](\d{1,3}))?\]`)

func LoadSidecarLyrics(audioPath string) *Lyrics {
	ext := filepath.Ext(audioPath)
	base := strings.TrimSuffix(audioPath, ext)
	for _, candidate := range []string{base + ".lrc", base + ".LRC", base + ".txt"} {
		data, err := os.ReadFile(candidate)
		if err != nil || len(data) == 0 {
			continue
		}
		parsed := ParseLRC(string(data))
		if len(parsed.Lines) > 0 {
			return parsed
		}
	}
	return loadEmbeddedLyrics(audioPath)
}

func loadEmbeddedLyrics(audioPath string) *Lyrics {
	raw := readTagLyrics(audioPath)
	if raw == "" {
		raw = readFFprobeLyrics(audioPath)
	}
	if raw == "" {
		return nil
	}
	parsed := ParseLRC(raw)
	if len(parsed.Lines) == 0 {
		return nil
	}
	return parsed
}

func readTagLyrics(audioPath string) string {
	f, err := os.Open(audioPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	m, err := tag.ReadFrom(f)
	if err != nil {
		return ""
	}
	if raw := strings.TrimSpace(m.Lyrics()); raw != "" {
		return raw
	}
	for k, v := range m.Raw() {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "lyric") || lk == "uslt" {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func readFFprobeLyrics(audioPath string) string {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		audioPath,
	).Output()
	if err != nil {
		return ""
	}
	var res struct {
		Format struct {
			Tags map[string]string `json:"tags"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return ""
	}
	for k, v := range res.Format.Tags {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "lyric") || lk == "uslt" {
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func ParseLRC(raw string) *Lyrics {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")

	var synced []LyricLine
	var plain []LyricLine

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		matches := lrcTagRe.FindAllStringSubmatch(line, -1)
		if len(matches) == 0 {
			if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
				continue
			}
			plain = append(plain, LyricLine{Text: line})
			continue
		}
		text := strings.TrimSpace(lrcTagRe.ReplaceAllString(line, ""))
		for _, m := range matches {
			mins, _ := strconv.Atoi(m[1])
			secs, _ := strconv.Atoi(m[2])
			ms := 0
			if m[3] != "" {
				frac := m[3]
				switch len(frac) {
				case 1:
					ms, _ = strconv.Atoi(frac)
					ms *= 100
				case 2:
					ms, _ = strconv.Atoi(frac)
					ms *= 10
				default:
					ms, _ = strconv.Atoi(frac[:3])
				}
			}
			ts := time.Duration(mins)*time.Minute + time.Duration(secs)*time.Second + time.Duration(ms)*time.Millisecond
			synced = append(synced, LyricLine{Time: ts, Text: text})
		}
	}

	if len(synced) > 0 {
		sort.SliceStable(synced, func(i, j int) bool {
			return synced[i].Time < synced[j].Time
		})
		cleaned := make([]LyricLine, 0, len(synced))
		for i, line := range synced {
			if line.Text == "" {
				if i+1 < len(synced) && synced[i+1].Time-line.Time < 3*time.Second {
					continue
				}
				if i+1 == len(synced) {
					continue
				}
			}
			cleaned = append(cleaned, line)
		}
		if len(cleaned) > 0 {
			synced = cleaned
		}
		return &Lyrics{Lines: synced, Synced: true}
	}

	return &Lyrics{Lines: plain, Synced: false}
}

func (l *Lyrics) ActiveIndex(pos time.Duration) int {
	if l == nil || !l.Synced || len(l.Lines) == 0 {
		return -1
	}
	idx := -1
	for i, line := range l.Lines {
		if line.Time <= pos {
			idx = i
		} else {
			break
		}
	}
	return idx
}
