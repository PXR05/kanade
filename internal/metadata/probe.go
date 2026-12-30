package metadata

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ffprobeOnce sync.Once
	ffprobePath string
)

func FFprobePath() string {
	ffprobeOnce.Do(func() {
		if p, err := exec.LookPath("ffprobe"); err == nil {
			ffprobePath = p
		}
	})
	return ffprobePath
}

func ProbeAudio(filePath string) (TrackMeta, bool) {
	return probeWithFFprobe(filePath)
}

func probeWithFFprobe(filePath string) (TrackMeta, bool) {
	bin := FFprobePath()
	if bin == "" {
		return TrackMeta{}, false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin,
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		filePath,
	)
	out, err := cmd.Output()
	if err != nil {
		return TrackMeta{}, false
	}

	var parsed ffprobeOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return TrackMeta{}, false
	}

	var meta TrackMeta
	if sec, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil && sec > 0 {
		meta.Duration = time.Duration(sec * float64(time.Second))
	}
	if br, err := strconv.Atoi(parsed.Format.BitRate); err == nil && br > 0 {
		meta.Bitrate = br / 1000
	}

	for _, s := range parsed.Streams {
		if s.CodecType == "audio" {
			if s.CodecName != "" {
				meta.Format = strings.ToUpper(s.CodecName)
			}
			if sr, err := strconv.Atoi(s.SampleRate); err == nil && sr > 0 {
				meta.SampleRate = sr
			}
			if s.Channels > 0 {
				meta.Channels = s.Channels
			}
			if s.BitsPerSample > 0 {
				meta.BitDepth = s.BitsPerSample
			} else if bd, err := strconv.Atoi(s.BitsPerRawSample); err == nil && bd > 0 {
				meta.BitDepth = bd
			}
			if meta.Bitrate == 0 {
				if br, err := strconv.Atoi(s.BitRate); err == nil && br > 0 {
					meta.Bitrate = br / 1000
				}
			}
			break
		}
	}

	tags := make(map[string]string, len(parsed.Format.Tags))
	for k, v := range parsed.Format.Tags {
		tags[strings.ToLower(k)] = strings.TrimSpace(v)
	}
	meta.Title = tags["title"]
	meta.Artist = firstNonEmpty(tags["artist"], tags["album_artist"])
	meta.Album = tags["album"]
	meta.Genre = tags["genre"]
	if y := firstNonEmpty(tags["date"], tags["year"]); len(y) >= 4 {
		if yr, err := strconv.Atoi(y[:4]); err == nil {
			meta.Year = yr
		}
	}
	if tr := tags["track"]; tr != "" {
		if idx := strings.IndexByte(tr, '/'); idx >= 0 {
			tr = tr[:idx]
		}
		if n, err := strconv.Atoi(strings.TrimSpace(tr)); err == nil {
			meta.TrackNum = n
		}
	}
	if dc := tags["disc"]; dc != "" {
		if idx := strings.IndexByte(dc, '/'); idx >= 0 {
			dc = dc[:idx]
		}
		if n, err := strconv.Atoi(strings.TrimSpace(dc)); err == nil {
			meta.DiscNum = n
		}
	}

	return meta, true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
