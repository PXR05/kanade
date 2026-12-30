package library

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kanade/internal/config"
	"kanade/internal/metadata"
)

type Song struct {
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
	Bitrate    int
	Channels   int
	HasArt     bool
	Path       string
	Folder     string
}

type SortField int

const (
	SortByTitle SortField = iota
	SortByArtist
	SortByAlbum
	SortByFormat
	SortByPath
)

func (s SortField) String() string {
	switch s {
	case SortByArtist:
		return "Artist"
	case SortByAlbum:
		return "Album"
	case SortByFormat:
		return "Format"
	case SortByPath:
		return "Path"
	default:
		return "Title"
	}
}

var supportedExtensions = map[string]bool{
	".mp3":  true,
	".flac": true,
	".wav":  true,
	".ogg":  true,
	".oga":  true,
	".opus": true,
	".m4a":  true,
	".aac":  true,
	".alac": true,
	".m4b":  true,
	".wma":  true,
	".webm": true,
	".mka":  true,
	".aiff": true,
	".aif":  true,
	".ape":  true,
	".wv":   true,
	".dsf":  true,
	".dff":  true,
	".mpc":  true,
	".ac3":  true,
	".caf":  true,
	".mp2":  true,
	".spx":  true,
}

func IsSupportedAudioFile(path string) bool {
	return supportedExtensions[strings.ToLower(filepath.Ext(path))]
}

func IsNativeFormat(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".flac", ".wav", ".ogg":
		return true
	default:
		return false
	}
}

type Library struct {
	mu      sync.RWMutex
	Songs   []Song
	RootDir string
}

func New() *Library {
	return &Library{}
}

func (l *Library) ListSongs() []Song {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Song, len(l.Songs))
	copy(out, l.Songs)
	return out
}

func (l *Library) Count() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.Songs)
}

func (l *Library) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Songs = nil
}

type scannedFile struct {
	path    string
	size    int64
	modTime int64
}

type cacheEntry struct {
	Size    int64
	ModTime int64
	Meta    metadata.TrackMeta
}

func cachePath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, config.AppName(), "library-cache.json")
}

func loadMetaCache() map[string]cacheEntry {
	p := cachePath()
	if p == "" {
		return nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	var m map[string]cacheEntry
	if err := json.NewDecoder(bufio.NewReaderSize(f, 64*1024)).Decode(&m); err != nil {
		return nil
	}
	return m
}

func saveMetaCache(m map[string]cacheEntry) {
	p := cachePath()
	if p == "" || len(m) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	tmp := p + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return
	}
	bw := bufio.NewWriterSize(f, 64*1024)
	if err := json.NewEncoder(bw).Encode(m); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return
	}
	if err := bw.Flush(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return
	}
	_ = os.Rename(tmp, p)
}

func (l *Library) LoadPaths(paths []string, recursive bool) ([]Song, error) {
	return l.LoadPathsWithProgress(paths, recursive, nil)
}

func (l *Library) LoadPathsWithProgress(paths []string, recursive bool, onProgress func(done, total int)) ([]Song, error) {
	var files []scannedFile
	seen := make(map[string]bool)

	addFile := func(p string, info fs.FileInfo) {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		if seen[abs] {
			return
		}
		if info == nil {
			var serr error
			info, serr = os.Stat(abs)
			if serr != nil {
				return
			}
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return
		}
		if IsSupportedAudioFile(abs) {
			seen[abs] = true
			files = append(files, scannedFile{
				path:    abs,
				size:    info.Size(),
				modTime: info.ModTime().UnixNano(),
			})
		}
	}

	var rootDir string
	for _, raw := range paths {
		if raw == "" {
			continue
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			abs = raw
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("cannot access %q: %w", raw, err)
		}

		if !info.IsDir() {
			ext := strings.ToLower(filepath.Ext(abs))
			if ext == ".m3u" || ext == ".m3u8" {
				entries, err := LoadM3U(abs)
				if err != nil {
					return nil, err
				}
				for _, e := range entries {
					addFile(e, nil)
				}
				if rootDir == "" {
					rootDir = filepath.Dir(abs)
				}
				continue
			}
			addFile(abs, info)
			if rootDir == "" {
				rootDir = filepath.Dir(abs)
			}
			continue
		}

		if rootDir == "" {
			rootDir = abs
		}
		if recursive {
			_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				name := d.Name()
				if d.IsDir() {
					if p != abs && strings.HasPrefix(name, ".") {
						return filepath.SkipDir
					}
					return nil
				}
				if strings.HasPrefix(name, ".") || !IsSupportedAudioFile(name) {
					return nil
				}
				fi, err := d.Info()
				if err != nil {
					return nil
				}
				addFile(p, fi)
				return nil
			})
		} else {
			entries, err := os.ReadDir(abs)
			if err != nil {
				return nil, err
			}
			for _, e := range entries {
				if e.IsDir() || strings.HasPrefix(e.Name(), ".") || !IsSupportedAudioFile(e.Name()) {
					continue
				}
				fi, err := e.Info()
				if err != nil {
					continue
				}
				addFile(filepath.Join(abs, e.Name()), fi)
			}
		}
	}

	songs := extractParallel(files, rootDir, onProgress)
	SortSongs(songs, SortByArtist)

	l.mu.Lock()
	l.RootDir = rootDir
	l.Songs = songs
	l.mu.Unlock()

	return songs, nil
}

func extractParallel(files []scannedFile, rootDir string, onProgress func(done, total int)) []Song {
	if len(files) == 0 {
		return nil
	}

	cache := loadMetaCache()
	if cache == nil {
		cache = make(map[string]cacheEntry, len(files))
	}

	results := make([]Song, len(files))
	var uncached []int

	buildSong := func(sf scannedFile, m metadata.TrackMeta) Song {
		folder := filepath.Base(filepath.Dir(sf.path))
		if rootDir != "" {
			if rel, err := filepath.Rel(rootDir, filepath.Dir(sf.path)); err == nil && rel != "" && rel != "." {
				folder = rel
			}
		}
		return Song{
			Title:      m.Title,
			Artist:     m.Artist,
			Album:      m.Album,
			Genre:      m.Genre,
			Year:       m.Year,
			TrackNum:   m.TrackNum,
			DiscNum:    m.DiscNum,
			Duration:   m.Duration,
			Format:     m.Format,
			SampleRate: m.SampleRate,
			Bitrate:    m.Bitrate,
			Channels:   m.Channels,
			HasArt:     m.HasArt,
			Path:       sf.path,
			Folder:     folder,
		}
	}

	for i, sf := range files {
		if ce, ok := cache[sf.path]; ok && ce.Size == sf.size && ce.ModTime == sf.modTime {
			results[i] = buildSong(sf, ce.Meta)
		} else {
			uncached = append(uncached, i)
		}
	}

	if len(uncached) > 0 {
		total := len(files)
		var doneCount atomic.Int64
		doneCount.Store(int64(total - len(uncached)))
		if onProgress != nil {
			onProgress(int(doneCount.Load()), total)
		}

		workers := min(max(runtime.NumCPU(), 2), 8)
		if len(uncached) < workers {
			workers = len(uncached)
		}

		extracted := make([]metadata.TrackMeta, len(uncached))
		jobs := make(chan int, len(uncached))
		for pos := range uncached {
			jobs <- pos
		}
		close(jobs)

		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for pos := range jobs {
					idx := uncached[pos]
					sf := files[idx]
					m := metadata.Extract(sf.path)
					extracted[pos] = m
					results[idx] = buildSong(sf, m)
					if onProgress != nil {
						cur := int(doneCount.Add(1))
						if cur%50 == 0 || cur == total {
							onProgress(cur, total)
						}
					}
				}
			}()
		}
		wg.Wait()

		for pos, idx := range uncached {
			sf := files[idx]
			cache[sf.path] = cacheEntry{
				Size:    sf.size,
				ModTime: sf.modTime,
				Meta:    extracted[pos],
			}
		}
		go saveMetaCache(cache)
	}

	return results
}

func CompareAlbumOrder(a, b Song) bool {
	da := a.DiscNum
	if da <= 0 {
		da = 1
	}
	db := b.DiscNum
	if db <= 0 {
		db = 1
	}
	if da != db {
		return da < db
	}
	if a.TrackNum != b.TrackNum {
		if a.TrackNum <= 0 {
			return false
		}
		if b.TrackNum <= 0 {
			return true
		}
		return a.TrackNum < b.TrackNum
	}
	if at, bt := strings.ToLower(a.Title), strings.ToLower(b.Title); at != bt {
		return at < bt
	}
	return a.Path < b.Path
}

func SortSongs(songs []Song, field SortField) {
	sort.SliceStable(songs, func(i, j int) bool {
		a, b := songs[i], songs[j]
		switch field {
		case SortByArtist:
			if al, bl := strings.ToLower(a.Artist), strings.ToLower(b.Artist); al != bl {
				return al < bl
			}
			if al, bl := strings.ToLower(a.Album), strings.ToLower(b.Album); al != bl {
				return al < bl
			}
			return CompareAlbumOrder(a, b)
		case SortByAlbum:
			if al, bl := strings.ToLower(a.Album), strings.ToLower(b.Album); al != bl {
				return al < bl
			}
			return CompareAlbumOrder(a, b)
		case SortByFormat:
			if a.Format != b.Format {
				return a.Format < b.Format
			}
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		case SortByPath:
			return strings.ToLower(a.Path) < strings.ToLower(b.Path)
		default:
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		}
	})
}

func LoadM3U(playlistPath string) ([]string, error) {
	f, err := os.Open(playlistPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	baseDir := filepath.Dir(playlistPath)
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !filepath.IsAbs(line) {
			line = filepath.Join(baseDir, line)
		}
		out = append(out, line)
	}
	return out, sc.Err()
}

func SaveM3U(playlistPath string, songs []Song) error {
	var b strings.Builder
	b.WriteString("#EXTM3U\n")
	for _, s := range songs {
		dur := int(s.Duration.Seconds())
		if dur <= 0 {
			dur = -1
		}
		fmt.Fprintf(&b, "#EXTINF:%d,%s - %s\n%s\n", dur, s.Artist, s.Title, s.Path)
	}
	return os.WriteFile(playlistPath, []byte(b.String()), 0o644)
}
