package queue

import (
	"math/rand/v2"
	"slices"
	"sync"

	"kanade/internal/config"
	"kanade/internal/library"
)

type Queue struct {
	mu         sync.RWMutex
	items      []library.Song
	order      []int
	cursor     int
	current    *library.Song
	shuffle    bool
	repeatMode config.RepeatMode
}

func New(songs []library.Song, shuffle bool, repeat config.RepeatMode) *Queue {
	q := &Queue{
		cursor:     -1,
		shuffle:    shuffle,
		repeatMode: repeat,
	}
	q.SetSource(songs)
	return q
}

func (q *Queue) SetSource(songs []library.Song) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = slices.Clone(songs)
	q.rebuildOrder()
}

func (q *Queue) rebuildOrder() {
	n := len(q.items)
	q.order = make([]int, n)
	for i := range n {
		q.order[i] = i
	}
	if q.shuffle && n > 1 {
		rand.Shuffle(n, func(i, j int) {
			q.order[i], q.order[j] = q.order[j], q.order[i]
		})
	}
	q.cursor = -1
	if q.current != nil {
		for idx, srcIdx := range q.order {
			if q.items[srcIdx].Path == q.current.Path {
				q.cursor = idx
				break
			}
		}
	}
}

func (q *Queue) Current() *library.Song {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.current == nil {
		return nil
	}
	cp := *q.current
	return &cp
}

func (q *Queue) CurrentIndex() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.cursor
}

func (q *Queue) Shuffle() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.shuffle
}

func (q *Queue) Repeat() config.RepeatMode {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.repeatMode
}

func (q *Queue) Items() []library.Song {
	q.mu.RLock()
	defer q.mu.RUnlock()
	out := make([]library.Song, len(q.order))
	for i, srcIdx := range q.order {
		out[i] = q.items[srcIdx]
	}
	return out
}

func (q *Queue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return len(q.order)
}

func (q *Queue) SetShuffle(enabled bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shuffle == enabled {
		return
	}
	q.shuffle = enabled
	q.rebuildOrder()
}

func (q *Queue) ToggleShuffle() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shuffle = !q.shuffle
	q.rebuildOrder()
	return q.shuffle
}

func (q *Queue) SetRepeat(mode config.RepeatMode) {
	q.mu.Lock()
	defer q.mu.Unlock()
	switch mode {
	case config.RepeatOff, config.RepeatAll, config.RepeatOne:
		q.repeatMode = mode
	}
}

func (q *Queue) CycleRepeat() config.RepeatMode {
	q.mu.Lock()
	defer q.mu.Unlock()
	switch q.repeatMode {
	case config.RepeatOff:
		q.repeatMode = config.RepeatAll
	case config.RepeatAll:
		q.repeatMode = config.RepeatOne
	default:
		q.repeatMode = config.RepeatOff
	}
	return q.repeatMode
}

func (q *Queue) Select(song library.Song) {
	q.mu.Lock()
	defer q.mu.Unlock()
	cp := song
	q.current = &cp
	for idx, srcIdx := range q.order {
		if q.items[srcIdx].Path == song.Path {
			q.cursor = idx
			return
		}
	}
	srcIdx := len(q.items)
	q.items = append(q.items, song)
	q.order = append(q.order, srcIdx)
	q.cursor = len(q.order) - 1
}

func (q *Queue) Enqueue(song library.Song) {
	q.EnqueueAll([]library.Song{song})
}

func (q *Queue) EnqueueAll(songs []library.Song) {
	if len(songs) == 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	base := len(q.items)
	q.items = append(q.items, songs...)
	for i := range songs {
		q.order = append(q.order, base+i)
	}
}

func (q *Queue) PlayNext(song library.Song) {
	q.PlayNextAll([]library.Song{song})
}

func (q *Queue) PlayNextAll(songs []library.Song) {
	if len(songs) == 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	base := len(q.items)
	q.items = append(q.items, songs...)
	insertAt := min(max(q.cursor+1, 0), len(q.order))
	newIndices := make([]int, len(songs))
	for i := range songs {
		newIndices[i] = base + i
	}
	q.order = slices.Insert(q.order, insertAt, newIndices...)
}

func (q *Queue) RemoveAt(idx int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if idx < 0 || idx >= len(q.order) {
		return
	}
	q.order = append(q.order[:idx], q.order[idx+1:]...)
	if len(q.order) == 0 {
		q.cursor = -1
		return
	}
	if idx < q.cursor {
		q.cursor--
	} else if idx == q.cursor && q.cursor >= len(q.order) {
		q.cursor = len(q.order) - 1
	}
}

func (q *Queue) Move(from, to int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if from < 0 || from >= len(q.order) || to < 0 || to >= len(q.order) || from == to {
		return false
	}
	q.order[from], q.order[to] = q.order[to], q.order[from]
	switch q.cursor {
	case from:
		q.cursor = to
	case to:
		q.cursor = from
	}
	return true
}

func (q *Queue) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = nil
	q.order = nil
	q.cursor = -1
}

func (q *Queue) selectAtLocked(idx int) (library.Song, bool) {
	if idx < 0 || idx >= len(q.order) {
		return library.Song{}, false
	}
	q.cursor = idx
	song := q.items[q.order[idx]]
	cp := song
	q.current = &cp
	return song, true
}

func (q *Queue) PlayAt(idx int) (library.Song, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.selectAtLocked(idx)
}

func (q *Queue) PeekNext() *library.Song {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if len(q.order) == 0 {
		return nil
	}
	if q.repeatMode == config.RepeatOne && q.current != nil {
		cp := *q.current
		return &cp
	}
	nextIdx := q.cursor + 1
	if nextIdx >= len(q.order) {
		if q.repeatMode == config.RepeatAll {
			nextIdx = 0
		} else {
			return nil
		}
	}
	cp := q.items[q.order[nextIdx]]
	return &cp
}

func (q *Queue) Next(autoAdvance bool) (library.Song, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if autoAdvance && q.repeatMode == config.RepeatOne && q.current != nil {
		return *q.current, true
	}
	if len(q.order) == 0 {
		return library.Song{}, false
	}

	nextIdx := q.cursor + 1
	if nextIdx >= len(q.order) {
		if q.repeatMode == config.RepeatAll || !autoAdvance {
			if q.shuffle && len(q.order) > 1 {
				q.rebuildOrder()
			}
			nextIdx = 0
		} else {
			return library.Song{}, false
		}
	}

	return q.selectAtLocked(nextIdx)
}

func (q *Queue) Prev() (library.Song, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.order) == 0 {
		return library.Song{}, false
	}

	prevIdx := q.cursor - 1
	if prevIdx < 0 {
		if q.repeatMode == config.RepeatAll {
			prevIdx = len(q.order) - 1
		} else {
			return library.Song{}, false
		}
	}
	return q.selectAtLocked(prevIdx)
}
