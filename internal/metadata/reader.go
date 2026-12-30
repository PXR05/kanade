package metadata

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dhowden/tag"
)

type TrackMeta struct {
	Title      string
	Artist     string
	Album      string
	Genre      string
	Year       int
	TrackNum   int
	DiscNum    int
	Duration   time.Duration
	Format     string
	SampleRate int
	BitDepth   int
	Bitrate    int
	Channels   int
	HasArt     bool
}

func Extract(filePath string) TrackMeta {
	ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(filePath)), ".")
	meta := TrackMeta{
		Format: ext,
	}

	lowExt := strings.ToLower(filepath.Ext(filePath))
	if lowExt == ".opus" || lowExt == ".oga" {
		if opusMeta, ok := readOggOpusTags(filePath); ok {
			meta = opusMeta
			if meta.Format == "" {
				meta.Format = ext
			}
		}
	} else if f, err := os.Open(filePath); err == nil {

		var hdr [64 * 1024]byte
		n, rerr := io.ReadFull(f, hdr[:])
		if n > 0 && (rerr == nil || rerr == io.EOF || rerr == io.ErrUnexpectedEOF) {
			if m, err := tag.ReadFrom(bytes.NewReader(hdr[:n])); err == nil && m != nil {
				applyTagMeta(&meta, m)
			} else if n == len(hdr) {

				if _, serr := f.Seek(0, io.SeekStart); serr == nil {
					if m, err := tag.ReadFrom(f); err == nil && m != nil {
						applyTagMeta(&meta, m)
					}
				}
			}
		}
		_ = f.Close()
	}

	if meta.Title == "" {
		base := filepath.Base(filePath)
		meta.Title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if meta.Artist == "" {
		meta.Artist = "Unknown Artist"
	}
	if meta.Album == "" {
		meta.Album = "Unknown Album"
	}
	if meta.Genre == "" {
		meta.Genre = "Unknown"
	}

	return meta
}

func applyTagMeta(meta *TrackMeta, m tag.Metadata) {
	meta.Title = strings.TrimSpace(m.Title())
	meta.Artist = strings.TrimSpace(m.Artist())
	meta.Album = strings.TrimSpace(m.Album())
	meta.Genre = strings.TrimSpace(m.Genre())
	meta.Year = m.Year()
	meta.TrackNum, _ = m.Track()
	meta.DiscNum, _ = m.Disc()
	meta.HasArt = m.Picture() != nil && len(m.Picture().Data) > 0
	if ft := string(m.FileType()); ft != "" && ft != "Unknown" {
		meta.Format = ft
	}
}

func readOggOpusTags(filePath string) (TrackMeta, bool) {
	f, err := os.Open(filePath)
	if err != nil {
		return TrackMeta{}, false
	}
	defer f.Close()

	buf := make([]byte, 64*1024)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return TrackMeta{}, false
	}
	buf = buf[:n]

	var payload []byte
	if idx := bytes.Index(buf, []byte("OpusTags")); idx >= 0 {
		payload = buf[idx+8:]
	} else if idx := bytes.Index(buf, []byte("\x03vorbis")); idx >= 0 {
		payload = buf[idx+7:]
	} else {
		return TrackMeta{}, false
	}

	if len(payload) < 8 {
		return TrackMeta{}, false
	}
	vendorLen := int(binary.LittleEndian.Uint32(payload[0:4]))
	off := 4 + vendorLen
	if vendorLen < 0 || off+4 > len(payload) {
		return TrackMeta{}, false
	}
	count := int(binary.LittleEndian.Uint32(payload[off : off+4]))
	off += 4
	if count < 0 || count > 256 {
		count = min(max(count, 0), 256)
	}

	meta := TrackMeta{Format: "OPUS"}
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
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.ToUpper(strings.TrimSpace(k)) {
		case "TITLE":
			if meta.Title == "" {
				meta.Title = v
			}
		case "ARTIST", "ALBUMARTIST", "ALBUM_ARTIST":
			if meta.Artist == "" {
				meta.Artist = v
			}
		case "ALBUM":
			if meta.Album == "" {
				meta.Album = v
			}
		case "GENRE":
			if meta.Genre == "" {
				meta.Genre = v
			}
		case "DATE", "YEAR":
			if meta.Year == 0 && len(v) >= 4 {
				if y, err := strconv.Atoi(v[:4]); err == nil {
					meta.Year = y
				}
			}
		case "TRACKNUMBER", "TRACK":
			if meta.TrackNum == 0 {
				numStr, _, _ := strings.Cut(v, "/")
				if t, err := strconv.Atoi(strings.TrimSpace(numStr)); err == nil {
					meta.TrackNum = t
				}
			}
		case "DISCNUMBER", "DISC":
			if meta.DiscNum == 0 {
				numStr, _, _ := strings.Cut(v, "/")
				if d, err := strconv.Atoi(strings.TrimSpace(numStr)); err == nil {
					meta.DiscNum = d
				}
			}
		case "METADATA_BLOCK_PICTURE":
			meta.HasArt = true
		}
	}

	return meta, true
}
