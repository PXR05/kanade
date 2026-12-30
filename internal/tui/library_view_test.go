package tui

import (
	"testing"

	"kanade/internal/library"
)

func TestLibraryViewGroupAlbumSortsByDiscAndTrack(t *testing.T) {
	songs := []library.Song{
		{Title: "Track 2 (Artist A)", Artist: "Artist A", Album: "OST", DiscNum: 1, TrackNum: 2, Path: "/a2.flac"},
		{Title: "Disc 2 Track 1", Artist: "Artist A", Album: "OST", DiscNum: 2, TrackNum: 1, Path: "/d2t1.flac"},
		{Title: "Track 1 (Artist Z)", Artist: "Artist Z", Album: "OST", DiscNum: 1, TrackNum: 1, Path: "/z1.flac"},
		{Title: "Untagged Bonus", Artist: "Artist A", Album: "OST", DiscNum: 1, TrackNum: 0, Path: "/u.flac"},
		{Title: "Track 3 (No Disc Tag)", Artist: "Artist B", Album: "OST", DiscNum: 0, TrackNum: 3, Path: "/b3.flac"},
	}

	lv := NewLibraryView(songs)

	lv.SetGrouping(GroupAlbum)

	ordered := lv.OrderedSongs()
	want := []string{
		"Track 1 (Artist Z)",
		"Track 2 (Artist A)",
		"Track 3 (No Disc Tag)",
		"Untagged Bonus",
		"Disc 2 Track 1",
	}
	if len(ordered) != len(want) {
		t.Fatalf("got %d songs, want %d", len(ordered), len(want))
	}
	for i, w := range want {
		if ordered[i].Title != w {
			t.Errorf("pos %d: got %q (D%d T%d), want %q", i, ordered[i].Title, ordered[i].DiscNum, ordered[i].TrackNum, w)
		}
	}
}
