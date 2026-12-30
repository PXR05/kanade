package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"kanade/internal/library"

	"github.com/charmbracelet/lipgloss"
)

type GroupingMode int

const (
	GroupNone GroupingMode = iota
	GroupAlbum
	GroupArtist
	GroupFolder
)

func (g GroupingMode) String() string {
	switch g {
	case GroupAlbum:
		return "Album"
	case GroupArtist:
		return "Artist"
	case GroupFolder:
		return "Folder"
	default:
		return "Flat"
	}
}

type groupBucket struct {
	Name        string
	SongIndices []int
	Expanded    bool
}

type libraryRow struct {
	IsGroup  bool
	GroupIdx int
	SongIdx  int
}

type LibraryView struct {
	allSongs   []library.Song
	searchKeys []string
	filtered   []int
	rows       []libraryRow
	groups     []groupBucket
	expanded   map[string]bool
	grouping   GroupingMode
	sortField  library.SortField
	search     string
	cursor     int
	loading    bool
	scanDone   int
	scanTotal  int
}

func NewLibraryView(songs []library.Song) *LibraryView {
	lv := &LibraryView{
		expanded:  make(map[string]bool),
		grouping:  GroupNone,
		sortField: library.SortByArtist,
	}
	lv.SetSongs(songs)
	return lv
}

func (lv *LibraryView) SetLoading(loading bool) {
	lv.loading = loading
	if !loading {
		lv.scanDone = 0
		lv.scanTotal = 0
	}
}

func (lv *LibraryView) SetScanProgress(done, total int) {
	lv.scanDone = done
	lv.scanTotal = total
}

func (lv *LibraryView) SetSongs(songs []library.Song) {
	lv.allSongs = slices.Clone(songs)
	library.SortSongs(lv.allSongs, lv.sortField)
	lv.buildSearchKeys()
	lv.rebuild()
}

func (lv *LibraryView) buildSearchKeys() {
	lv.searchKeys = make([]string, len(lv.allSongs))
	for i, s := range lv.allSongs {
		lv.searchKeys[i] = strings.ToLower(s.Title + " " + s.Artist + " " + s.Album + " " + s.Folder + " " + s.Path)
	}
}

func (lv *LibraryView) SetSearch(q string) {
	q = strings.TrimSpace(q)
	if q == lv.search {
		return
	}
	lv.search = q
	lv.rebuild()
}

func (lv *LibraryView) Search() string               { return lv.search }
func (lv *LibraryView) Cursor() int                  { return lv.cursor }
func (lv *LibraryView) RowCount() int                { return len(lv.rows) }
func (lv *LibraryView) Grouping() GroupingMode       { return lv.grouping }
func (lv *LibraryView) SortField() library.SortField { return lv.sortField }

func ParseGroupingMode(s string) GroupingMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "album":
		return GroupAlbum
	case "artist":
		return GroupArtist
	case "folder":
		return GroupFolder
	default:
		return GroupNone
	}
}

func ParseSortField(s string) library.SortField {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "title":
		return library.SortByTitle
	case "album":
		return library.SortByAlbum
	case "format":
		return library.SortByFormat
	case "path":
		return library.SortByPath
	default:
		return library.SortByArtist
	}
}

func (lv *LibraryView) CycleGrouping() GroupingMode {
	lv.SetGrouping((lv.grouping + 1) % 4)
	return lv.grouping
}

func (lv *LibraryView) SetGrouping(mode GroupingMode) {
	lv.grouping = mode
	lv.rebuild()
	lv.cursor = 0
}

func (lv *LibraryView) CycleSort() library.SortField {
	lv.SetSort((lv.sortField + 1) % 5)
	return lv.sortField
}

func (lv *LibraryView) SetSort(field library.SortField) {
	lv.sortField = field
	library.SortSongs(lv.allSongs, lv.sortField)
	lv.buildSearchKeys()
	lv.rebuild()
}

func (lv *LibraryView) MoveUp() {
	if lv.cursor > 0 {
		lv.cursor--
	}
}

func (lv *LibraryView) MoveDown() {
	if lv.cursor < len(lv.rows)-1 {
		lv.cursor++
	}
}

func (lv *LibraryView) PageUp(n int) {
	lv.cursor = max(0, lv.cursor-n)
}

func (lv *LibraryView) PageDown(n int) {
	if len(lv.rows) == 0 {
		return
	}
	lv.cursor = min(len(lv.rows)-1, lv.cursor+n)
}

func (lv *LibraryView) Home() { lv.cursor = 0 }

func (lv *LibraryView) End() {
	if len(lv.rows) > 0 {
		lv.cursor = len(lv.rows) - 1
	}
}

func (lv *LibraryView) SelectedIsGroup() bool {
	if lv.cursor < 0 || lv.cursor >= len(lv.rows) {
		return false
	}
	return lv.rows[lv.cursor].IsGroup
}

func (lv *LibraryView) SelectedSong() *library.Song {
	if lv.cursor < 0 || lv.cursor >= len(lv.rows) {
		return nil
	}
	r := lv.rows[lv.cursor]
	if r.IsGroup || r.SongIdx < 0 || r.SongIdx >= len(lv.allSongs) {
		return nil
	}
	cp := lv.allSongs[r.SongIdx]
	return &cp
}

func (lv *LibraryView) groupSongs(g groupBucket) []library.Song {
	songs := make([]library.Song, 0, len(g.SongIndices))
	for _, idx := range g.SongIndices {
		if idx >= 0 && idx < len(lv.allSongs) {
			songs = append(songs, lv.allSongs[idx])
		}
	}
	return songs
}

func (lv *LibraryView) SelectedGroupSongs() (string, []library.Song) {
	if lv.cursor < 0 || lv.cursor >= len(lv.rows) {
		return "", nil
	}
	r := lv.rows[lv.cursor]
	if !r.IsGroup || r.GroupIdx < 0 || r.GroupIdx >= len(lv.groups) {
		return "", nil
	}
	g := lv.groups[r.GroupIdx]
	return g.Name, lv.groupSongs(g)
}

func (lv *LibraryView) GroupSongsForCursor() ([]library.Song, bool) {
	if lv.grouping == GroupNone || lv.cursor < 0 || lv.cursor >= len(lv.rows) {
		return nil, false
	}
	r := lv.rows[lv.cursor]
	if r.IsGroup || r.GroupIdx < 0 || r.GroupIdx >= len(lv.groups) {
		return nil, false
	}
	songs := lv.groupSongs(lv.groups[r.GroupIdx])
	return songs, len(songs) > 0
}

func (lv *LibraryView) ToggleGroupAtCursor() bool {
	if lv.cursor < 0 || lv.cursor >= len(lv.rows) {
		return false
	}
	r := lv.rows[lv.cursor]
	if !r.IsGroup || r.GroupIdx < 0 || r.GroupIdx >= len(lv.groups) {
		return false
	}
	name := lv.groups[r.GroupIdx].Name
	lv.expanded[name] = !lv.expanded[name]
	lv.rebuild()
	return true
}

func (lv *LibraryView) JumpToSong(song *library.Song) {
	if song == nil {
		return
	}
	if lv.grouping != GroupNone {
		for _, g := range lv.groups {
			for _, idx := range g.SongIndices {
				if lv.allSongs[idx].Path == song.Path {
					if !lv.expanded[g.Name] {
						lv.expanded[g.Name] = true
						lv.rebuild()
					}
					break
				}
			}
		}
	}
	for i, r := range lv.rows {
		if !r.IsGroup && lv.allSongs[r.SongIdx].Path == song.Path {
			lv.cursor = i
			return
		}
	}
}

func (lv *LibraryView) OrderedSongs() []library.Song {
	if lv.grouping == GroupNone {
		out := make([]library.Song, len(lv.filtered))
		for i, idx := range lv.filtered {
			out[i] = lv.allSongs[idx]
		}
		return out
	}
	out := make([]library.Song, 0, len(lv.filtered))
	for _, g := range lv.groups {
		for _, idx := range g.SongIndices {
			out = append(out, lv.allSongs[idx])
		}
	}
	return out
}

func (lv *LibraryView) rebuild() {
	if lv.search == "" {
		if cap(lv.filtered) < len(lv.allSongs) {
			lv.filtered = make([]int, len(lv.allSongs))
		} else {
			lv.filtered = lv.filtered[:len(lv.allSongs)]
		}
		for i := range lv.allSongs {
			lv.filtered[i] = i
		}
	} else {
		terms := strings.Fields(strings.ToLower(lv.search))
		lv.filtered = lv.filtered[:0]
		for i, key := range lv.searchKeys {
			match := true
			for _, term := range terms {
				if !strings.Contains(key, term) {
					match = false
					break
				}
			}
			if match {
				lv.filtered = append(lv.filtered, i)
			}
		}
	}

	lv.rows = lv.rows[:0]
	if lv.grouping == GroupNone {
		lv.groups = nil
		if cap(lv.rows) < len(lv.filtered) {
			lv.rows = make([]libraryRow, 0, len(lv.filtered))
		}
		for _, idx := range lv.filtered {
			lv.rows = append(lv.rows, libraryRow{SongIdx: idx, GroupIdx: -1})
		}
	} else {
		byKey := make(map[string][]int)
		for _, idx := range lv.filtered {
			s := lv.allSongs[idx]
			var k string
			switch lv.grouping {
			case GroupAlbum:
				k = s.Album
			case GroupArtist:
				k = s.Artist
			case GroupFolder:
				k = s.Folder
			}
			if k == "" {
				k = "Unknown"
			}
			byKey[k] = append(byKey[k], idx)
		}
		groups := make([]groupBucket, 0, len(byKey))
		for name, indices := range byKey {
			if lv.grouping == GroupAlbum {
				sort.SliceStable(indices, func(i, j int) bool {
					return library.CompareAlbumOrder(lv.allSongs[indices[i]], lv.allSongs[indices[j]])
				})
			}
			groups = append(groups, groupBucket{
				Name:        name,
				SongIndices: indices,
				Expanded:    lv.expanded[name],
			})
		}
		sort.Slice(groups, func(i, j int) bool {
			return strings.ToLower(groups[i].Name) < strings.ToLower(groups[j].Name)
		})
		lv.groups = groups
		for gi := range lv.groups {
			lv.rows = append(lv.rows, libraryRow{IsGroup: true, GroupIdx: gi})
			if lv.groups[gi].Expanded {
				for _, idx := range lv.groups[gi].SongIndices {
					lv.rows = append(lv.rows, libraryRow{SongIdx: idx, GroupIdx: gi})
				}
			}
		}
	}

	if len(lv.rows) == 0 {
		lv.cursor = 0
	} else if lv.cursor >= len(lv.rows) {
		lv.cursor = len(lv.rows) - 1
	}
}

func (lv *LibraryView) Render(theme Theme, current *library.Song, isPlaying bool, width, height int) string {
	innerW := max(width-6, 24)
	boxH := max(height-4, 5)

	title := lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorText)).
		Bold(true).
		Render("Kanade")

	metaText := fmt.Sprintf("%d songs", len(lv.filtered))
	if lv.loading {
		if lv.scanTotal > 0 {
			metaText = fmt.Sprintf("Scanning %d / %d...", lv.scanDone, lv.scanTotal)
		} else {
			metaText = "Scanning..."
		}
	} else if lv.search != "" {
		metaText = fmt.Sprintf("%d / %d  ·  /%s", len(lv.filtered), len(lv.allSongs), lv.search)
	}
	if lv.grouping != GroupNone {
		metaText += "  ·  " + lv.grouping.String()
	}
	meta := lipgloss.NewStyle().Foreground(lipgloss.Color(ColorMuted)).Render(metaText)

	topLine := "  " + JoinSpace(title, meta, max(width-4, 20))

	if len(lv.rows) == 0 {
		msg := "No songs found"
		if lv.loading {
			if lv.scanTotal > 0 {
				msg = fmt.Sprintf("Scanning library (%d / %d)...", lv.scanDone, lv.scanTotal)
			} else {
				msg = "Scanning library..."
			}
		} else if lv.search != "" {
			msg = "No matches  ·  Esc to clear"
		}
		empty := lipgloss.NewStyle().
			Width(innerW).
			Height(boxH).
			Align(lipgloss.Center, lipgloss.Center).
			Foreground(lipgloss.Color(ColorMuted)).
			Render(msg)
		return topLine + "\n" + theme.Box(innerW, boxH).Margin(0, 2).Render(empty)
	}

	var body strings.Builder
	listH := boxH
	titleW, artistW, albumW := lv.colWidths(innerW)

	if lv.grouping == GroupNone && artistW > 0 {
		hdr := "  " + formatCols("TITLE", "ARTIST", "ALBUM", titleW, artistW, albumW)
		body.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(theme.Accent)).Bold(true).Render(hdr))
		body.WriteByte('\n')
		body.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(ColorBorder)).Render(strings.Repeat("─", innerW)))
		body.WriteByte('\n')
		listH = max(boxH-2, 1)
	}

	start, end := VisibleRange(len(lv.rows), listH, lv.cursor)
	for i := start; i < end; i++ {
		r := lv.rows[i]
		var line string
		var isCurrent bool

		if r.IsGroup {
			g := lv.groups[r.GroupIdx]
			arrow := "▶"
			if g.Expanded {
				arrow = "▼"
			}
			line = fmt.Sprintf(" %s %s (%d)", arrow, g.Name, len(g.SongIndices))
			line = Pad(line, innerW)
		} else {
			s := &lv.allSongs[r.SongIdx]
			isCurrent = current != nil && current.Path == s.Path
			prefix := "  "
			if isCurrent {
				if isPlaying {
					prefix = "♪ "
				} else {
					prefix = "· "
				}
			}
			if lv.grouping != GroupNone {
				prefix = "  " + prefix
			}
			if lv.grouping == GroupNone && artistW > 0 {
				line = prefix + formatCols(s.Title, s.Artist, s.Album, titleW, artistW, albumW)
			} else {
				label := s.Title
				if s.Artist != "" && s.Artist != "Unknown Artist" {
					label = s.Artist + " - " + s.Title
				}
				if lv.grouping == GroupAlbum && s.TrackNum > 0 {
					if s.DiscNum > 1 {
						label = fmt.Sprintf("%d-%02d  %s", s.DiscNum, s.TrackNum, label)
					} else {
						label = fmt.Sprintf("%02d  %s", s.TrackNum, label)
					}
				}
				line = prefix + Truncate(label, max(innerW-4, 12))
			}
			line = Pad(line, innerW)
		}

		switch {
		case i == lv.cursor:
			body.WriteString(theme.SelectedRow(innerW).Render(line))
		case r.IsGroup:
			body.WriteString(theme.AccentText().Width(innerW).Render(line))
		case isCurrent:
			body.WriteString(theme.PlayingRow(innerW).Render(line))
		default:
			body.WriteString(theme.NormalRow(innerW).Render(line))
		}
		if i < end-1 {
			body.WriteByte('\n')
		}
	}

	return topLine + "\n" + theme.Box(innerW, boxH).Margin(0, 2).Render(body.String())
}

func (lv *LibraryView) colWidths(innerW int) (titleW, artistW, albumW int) {
	usable := innerW - 2
	if usable >= 92 {
		titleW = usable * 42 / 100
		artistW = usable * 30 / 100
		albumW = max(usable-titleW-artistW-4, 10)
		return
	}
	if usable >= 56 {
		titleW = usable * 58 / 100
		artistW = max(usable-titleW-2, 10)
		return
	}
	return usable, 0, 0
}

func formatCols(title, artist, album string, titleW, artistW, albumW int) string {
	if albumW > 0 {
		return fmt.Sprintf("%s  %s  %s", Pad(title, titleW), Pad(artist, artistW), Pad(album, albumW))
	}
	return fmt.Sprintf("%s  %s", Pad(title, titleW), Pad(artist, artistW))
}
