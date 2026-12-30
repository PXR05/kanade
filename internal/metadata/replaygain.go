package metadata

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dhowden/tag"
)

type ReplayGain struct {
	TrackGainDB  float64
	AlbumGainDB  float64
	TrackPeak    float64
	AlbumPeak    float64
	HasTrackGain bool
	HasAlbumGain bool
}

func (rg ReplayGain) GainDB(mode string) (float64, bool) {
	var gain, peak float64
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "album":
		if rg.HasAlbumGain {
			gain, peak = rg.AlbumGainDB, rg.AlbumPeak
		} else if rg.HasTrackGain {
			gain, peak = rg.TrackGainDB, rg.TrackPeak
		} else {
			return 0, false
		}
	case "track":
		if rg.HasTrackGain {
			gain, peak = rg.TrackGainDB, rg.TrackPeak
		} else if rg.HasAlbumGain {
			gain, peak = rg.AlbumGainDB, rg.AlbumPeak
		} else {
			return 0, false
		}
	default:
		return 0, false
	}

	if peak > 0 {
		maxGain := -20.0 * math.Log10(peak)
		if gain > maxGain {
			gain = maxGain
		}
	}
	return gain, true
}

func ReadReplayGain(filePath string) ReplayGain {
	lowExt := strings.ToLower(filepath.Ext(filePath))
	if lowExt == ".opus" || lowExt == ".oga" {
		return readOggOpusReplayGain(filePath)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return ReplayGain{}
	}
	defer f.Close()

	m, err := tag.ReadFrom(f)
	if err != nil || m == nil {
		return ReplayGain{}
	}
	var rg ReplayGain
	for k, v := range m.Raw() {
		applyReplayGainTag(&rg, k, fmt.Sprint(v))
	}
	return rg
}

func readOggOpusReplayGain(filePath string) ReplayGain {
	f, err := os.Open(filePath)
	if err != nil {
		return ReplayGain{}
	}
	defer f.Close()

	buf := make([]byte, 64*1024)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return ReplayGain{}
	}
	buf = buf[:n]

	var payload []byte
	if idx := bytes.Index(buf, []byte("OpusTags")); idx >= 0 {
		payload = buf[idx+8:]
	} else if idx := bytes.Index(buf, []byte("\x03vorbis")); idx >= 0 {
		payload = buf[idx+7:]
	} else {
		return ReplayGain{}
	}
	if len(payload) < 8 {
		return ReplayGain{}
	}
	vendorLen := int(binary.LittleEndian.Uint32(payload[0:4]))
	off := 4 + vendorLen
	if vendorLen < 0 || off+4 > len(payload) {
		return ReplayGain{}
	}
	count := min(max(int(binary.LittleEndian.Uint32(payload[off:off+4])), 0), 256)
	off += 4

	var rg ReplayGain
	for range count {
		if off+4 > len(payload) {
			break
		}
		cLen := int(binary.LittleEndian.Uint32(payload[off : off+4]))
		off += 4
		if cLen < 0 || off+cLen > len(payload) {
			break
		}
		entry := string(payload[off : off+cLen])
		off += cLen
		if k, v, ok := strings.Cut(entry, "="); ok {
			applyReplayGainTag(&rg, k, v)
		}
	}
	return rg
}

func applyReplayGainTag(rg *ReplayGain, rawKey, rawVal string) {
	key := strings.ToUpper(strings.TrimSpace(rawKey))
	key = strings.TrimPrefix(key, "TXXX:")
	key = strings.TrimPrefix(key, "----:COM.APPLE.ITUNES:")
	val := strings.TrimSpace(rawVal)

	switch key {
	case "REPLAYGAIN_TRACK_GAIN":
		if db, ok := parseGainDB(val); ok {
			rg.TrackGainDB = db
			rg.HasTrackGain = true
		}
	case "REPLAYGAIN_ALBUM_GAIN":
		if db, ok := parseGainDB(val); ok {
			rg.AlbumGainDB = db
			rg.HasAlbumGain = true
		}
	case "REPLAYGAIN_TRACK_PEAK":
		if p, ok := parsePeak(val); ok {
			rg.TrackPeak = p
		}
	case "REPLAYGAIN_ALBUM_PEAK":
		if p, ok := parsePeak(val); ok {
			rg.AlbumPeak = p
		}
	case "R128_TRACK_GAIN":
		if !rg.HasTrackGain {
			if db, ok := parseR128GainDB(val); ok {
				rg.TrackGainDB = db
				rg.HasTrackGain = true
			}
		}
	case "R128_ALBUM_GAIN":
		if !rg.HasAlbumGain {
			if db, ok := parseR128GainDB(val); ok {
				rg.AlbumGainDB = db
				rg.HasAlbumGain = true
			}
		}
	}
}

func parseGainDB(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "dB")
	s = strings.TrimSuffix(s, "db")
	s = strings.TrimSuffix(s, "DB")
	s = strings.TrimSpace(s)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func parseR128GainDB(s string) (float64, bool) {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, false
	}
	return float64(v)/256.0 + 5.0, true
}

func parsePeak(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, false
	}
	return v, true
}
