package playqueue

// The play queue — ordering, shuffle, and repeat live here, not in the UI.
// The queue's Songs list IS the play order (what the queue panel shows is
// exactly what will play). Toggling shuffle on keeps the current track first
// and shuffles the rest; toggling it off restores the original order with the
// current track still current.

import (
	"math/rand"

	"github.com/Gheat1/NaviTui/internal/models"
)

// Repeat mode for the play queue.
type Repeat int

const (
	RepeatOff Repeat = iota
	RepeatAll
	RepeatOne
)

func (r Repeat) String() string {
	switch r {
	case RepeatOff:
		return "off"
	case RepeatAll:
		return "all"
	case RepeatOne:
		return "one"
	}
	return "off"
}

func ParseRepeat(s string) Repeat {
	switch s {
	case "all":
		return RepeatAll
	case "one":
		return RepeatOne
	default:
		return RepeatOff
	}
}

// Next cycles to the next repeat mode: off → all → one → off.
func (r Repeat) Next() Repeat {
	return []Repeat{RepeatOff, RepeatAll, RepeatOne}[(int(r)+1)%3]
}

// PlayQueue manages the ordered list of songs to play.
type PlayQueue struct {
	Songs    []models.Song
	Index    int
	Repeat   Repeat
	Shuffle  bool
	Original []models.Song
}

// NewPlayQueue creates an empty PlayQueue.
func NewPlayQueue() *PlayQueue {
	return &PlayQueue{
		Songs:    []models.Song{},
		Index:    -1,
		Repeat:   RepeatOff,
		Shuffle:  false,
		Original: []models.Song{},
	}
}

// Current returns the currently-playing song, or nil.
func (q *PlayQueue) Current() *models.Song {
	if q.Index >= 0 && q.Index < len(q.Songs) {
		return &q.Songs[q.Index]
	}
	return nil
}

// SetSongs replaces the queue with a new list of songs and selects the one at start.
func (q *PlayQueue) SetSongs(songs []models.Song, start int) *models.Song {
	q.Original = append([]models.Song{}, songs...)
	q.Songs = append([]models.Song{}, songs...)
	if start >= 0 && start < len(songs) {
		q.Index = start
	} else if len(songs) > 0 {
		q.Index = 0
	} else {
		q.Index = -1
	}
	if q.Shuffle && len(q.Songs) > 0 {
		q.shuffleRest()
	}
	return q.Current()
}

// Add appends songs to the end of the queue. If the queue was empty, sets the
// index to 0 (the first added song becomes current).
func (q *PlayQueue) Add(songs []models.Song) {
	q.Songs = append(q.Songs, songs...)
	q.Original = append(q.Original, songs...)
	if q.Index < 0 && len(q.Songs) > 0 {
		q.Index = 0
	}
}

// AddNext inserts songs immediately after the current track.
func (q *PlayQueue) AddNext(songs []models.Song) {
	at := q.Index + 1
	if q.Index < 0 {
		at = 0
	}
	// Grow Songs to make room.
	q.Songs = append(q.Songs[:at], append(songs, q.Songs[at:]...)...)
	q.Original = append(q.Original, songs...)
}

// Remove removes the song at index i from the queue.
func (q *PlayQueue) Remove(i int) *models.Song {
	if i < 0 || i >= len(q.Songs) {
		return nil
	}
	song := q.Songs[i]
	q.Songs = append(q.Songs[:i], q.Songs[i+1:]...)
	// Also remove from original (first occurrence).
	for j, s := range q.Original {
		if s.ID == song.ID {
			q.Original = append(q.Original[:j], q.Original[j+1:]...)
			break
		}
	}
	if i < q.Index {
		q.Index--
	} else if i == q.Index {
		if q.Index >= len(q.Songs) {
			q.Index = len(q.Songs) - 1
		}
	}
	return &song
}

// Move swaps the song at index i with its neighbour delta positions away.
// Returns the new position, or nil if out of bounds.
func (q *PlayQueue) Move(i, delta int) *int {
	j := i + delta
	if i < 0 || i >= len(q.Songs) || j < 0 || j >= len(q.Songs) {
		return nil
	}
	q.Songs[i], q.Songs[j] = q.Songs[j], q.Songs[i]
	if q.Index == i {
		q.Index = j
	} else if q.Index == j {
		q.Index = i
	}
	return &j
}

// Clear empties the queue entirely.
func (q *PlayQueue) Clear() {
	q.Songs = []models.Song{}
	q.Original = []models.Song{}
	q.Index = -1
}

// Advance moves to the next track. natural=true means the previous track
// finished on its own (the only case where repeat-one repeats).
func (q *PlayQueue) Advance(natural bool) *models.Song {
	if len(q.Songs) == 0 {
		return nil
	}
	if natural && q.Repeat == RepeatOne {
		return q.Current()
	}
	if q.Index+1 < len(q.Songs) {
		q.Index++
		return q.Current()
	}
	if q.Repeat != RepeatOff || !natural {
		q.Index = 0
		return q.Current()
	}
	return nil // queue exhausted
}

// PeekNext returns the track a natural Advance would land on, without mutating.
func (q *PlayQueue) PeekNext() *models.Song {
	if len(q.Songs) == 0 {
		return nil
	}
	if q.Repeat == RepeatOne {
		return q.Current()
	}
	if q.Index+1 < len(q.Songs) {
		return &q.Songs[q.Index+1]
	}
	if q.Repeat != RepeatOff {
		return &q.Songs[0]
	}
	return nil
}

// Prev moves to the previous track (or the beginning if position > 4s).
func (q *PlayQueue) Prev() *models.Song {
	if len(q.Songs) == 0 {
		return nil
	}
	q.Index = max(0, q.Index-1)
	return q.Current()
}

// Jump jumps to a specific index in the queue.
func (q *PlayQueue) Jump(i int) *models.Song {
	if i >= 0 && i < len(q.Songs) {
		q.Index = i
	}
	return q.Current()
}

// ToggleShuffle toggles shuffle mode. When enabled, the current track stays
// first and the rest is shuffled. When disabled, the original order is restored.
func (q *PlayQueue) ToggleShuffle() bool {
	q.Shuffle = !q.Shuffle
	current := q.Current()
	if q.Shuffle {
		q.shuffleRest()
	} else {
		q.Songs = append([]models.Song{}, q.Original...)
		if current != nil {
			for i, s := range q.Songs {
				if s.ID == current.ID {
					q.Index = i
					break
				}
			}
		} else {
			q.Index = -1
		}
	}
	return q.Shuffle
}

// shuffleRest shuffles everything after the current track randomly.
func (q *PlayQueue) shuffleRest() {
	current := q.Current()
	if len(q.Songs) == 0 {
		q.Index = -1
		return
	}
	if current == nil {
		shuffled := append([]models.Song{}, q.Songs...)
		rand.Shuffle(len(shuffled), func(i, j int) {
			shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
		})
		q.Songs = shuffled
		q.Index = 0
		return
	}
	rest := make([]models.Song, 0, len(q.Songs)-1)
	for i, s := range q.Songs {
		if i != q.Index {
			rest = append(rest, s)
		}
	}
	rand.Shuffle(len(rest), func(i, j int) {
		rest[i], rest[j] = rest[j], rest[i]
	})
	q.Songs = append([]models.Song{*current}, rest...)
	q.Index = 0
}

// CycleRepeat advances to the next repeat mode.
func (q *PlayQueue) CycleRepeat() Repeat {
	q.Repeat = q.Repeat.Next()
	return q.Repeat
}
