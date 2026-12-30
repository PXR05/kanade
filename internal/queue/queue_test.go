package queue

import (
	"testing"

	"kanade/internal/config"
	"kanade/internal/library"
)

func makeSongs(names ...string) []library.Song {
	out := make([]library.Song, len(names))
	for i, n := range names {
		out[i] = library.Song{Title: n, Path: "/music/" + n + ".flac"}
	}
	return out
}

func TestNextPrevAndRepeatModes(t *testing.T) {
	songs := makeSongs("A", "B", "C")
	q := New(songs, false, config.RepeatOff)

	s, ok := q.Next(true)
	if !ok || s.Title != "A" {
		t.Fatalf("expected A, got %q (%v)", s.Title, ok)
	}
	s, ok = q.Next(true)
	if !ok || s.Title != "B" {
		t.Fatalf("expected B, got %q (%v)", s.Title, ok)
	}
	s, ok = q.Next(true)
	if !ok || s.Title != "C" {
		t.Fatalf("expected C, got %q (%v)", s.Title, ok)
	}
	if _, ok = q.Next(true); ok {
		t.Fatal("expected end of queue with RepeatOff")
	}

	q.SetRepeat(config.RepeatOne)
	s, ok = q.Next(true)
	if !ok || s.Title != "C" {
		t.Fatalf("expected RepeatOne C, got %q (%v)", s.Title, ok)
	}

	q.SetRepeat(config.RepeatAll)
	s, ok = q.Next(true)
	if !ok || s.Title != "A" {
		t.Fatalf("expected RepeatAll wrap to A, got %q (%v)", s.Title, ok)
	}

	s, ok = q.Prev()
	if !ok || s.Title != "C" {
		t.Fatalf("expected Prev C from history, got %q (%v)", s.Title, ok)
	}
}

func TestNonConsumingQueueOperations(t *testing.T) {
	songs := makeSongs("A", "B")
	q := New(songs, false, config.RepeatAll)
	q.Select(songs[0])

	q.Enqueue(library.Song{Title: "Q1", Path: "/q1.mp3"})
	q.Enqueue(library.Song{Title: "Q2", Path: "/q2.mp3"})
	q.PlayNext(library.Song{Title: "Q0", Path: "/q0.mp3"})

	if q.Len() != 5 {
		t.Fatalf("expected 5 items in queue, got %d", q.Len())
	}
	if !q.Move(1, 2) {
		t.Fatal("Move failed")
	}
	if got := q.Items()[1].Title; got != "B" {
		t.Fatalf("expected B at index 1 after swap, got %q", got)
	}
	q.RemoveAt(4)
	if q.Len() != 4 {
		t.Fatalf("expected 4 items after remove, got %d", q.Len())
	}

	next, ok := q.Next(true)
	if !ok || next.Title != "B" {
		t.Fatalf("expected B next, got %q", next.Title)
	}
	if q.Len() != 4 {
		t.Fatalf("queue should not consume tracks on Next, got len=%d", q.Len())
	}
	prev, ok := q.Prev()
	if !ok || prev.Title != "A" {
		t.Fatalf("expected Prev to go back to A, got %q (%v)", prev.Title, ok)
	}
	q.Clear()
	if q.Len() != 0 {
		t.Fatalf("expected empty queue after clear, got %d", q.Len())
	}
}

func TestQueueShufflePlayAtAndPeekNext(t *testing.T) {
	songs := makeSongs("A", "B", "C", "D")
	q := New(songs, false, config.RepeatAll)

	if s, ok := q.PlayAt(2); !ok || s.Title != "C" {
		t.Fatalf("expected PlayAt(2) = C, got %q (%v)", s.Title, ok)
	}
	if q.CurrentIndex() != 2 {
		t.Fatalf("expected CurrentIndex 2, got %d", q.CurrentIndex())
	}
	if peek := q.PeekNext(); peek == nil || peek.Title != "D" {
		t.Fatalf("expected PeekNext D, got %+v", peek)
	}
	if _, ok := q.PlayAt(99); ok {
		t.Fatal("expected out-of-range PlayAt to fail")
	}

	if !q.ToggleShuffle() || !q.Shuffle() {
		t.Fatal("expected ToggleShuffle to enable shuffle")
	}
	if q.ToggleShuffle() || q.Shuffle() {
		t.Fatal("expected second ToggleShuffle to disable shuffle")
	}

	if got := q.CycleRepeat(); got != config.RepeatOne {
		t.Fatalf("expected RepeatOne after RepeatAll, got %q", got)
	}
	if got := q.CycleRepeat(); got != config.RepeatOff {
		t.Fatalf("expected RepeatOff after RepeatOne, got %q", got)
	}
	if got := q.CycleRepeat(); got != config.RepeatAll {
		t.Fatalf("expected RepeatAll after RepeatOff, got %q", got)
	}
}
