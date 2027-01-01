package mutations

// Offline mutation queue — buffer library writes, replay them on reconnect.
// Stars, ratings and scrobbles are optimistic: the local cache is updated the
// instant the user acts, so the UI never waits on the network. When the server
// is unreachable (or offline mode is on) the write itself is parked here instead
// of surfacing an error, then flushed in order the next time we know we're online.

import (
	"encoding/json"
	"os"
	"sync"
)

const cacheKey = "mutations.json"

// Op represents a single queued mutation operation.
type Op struct {
	Op         string `json:"op"`
	ItemID     string `json:"item_id,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Star       bool   `json:"star,omitempty"`
	SongID     string `json:"song_id,omitempty"`
	Submission bool   `json:"submission,omitempty"`
}

// Client interface abstracts the API client so we can test flushing.
type Client interface {
	SetStar(itemID, kind string, star bool) error
	Scrobble(songID string, submission bool) error
}

// Queue is a persisted FIFO of pending library mutations.
type Queue struct {
	mu   sync.Mutex
	ops  []Op
	path string
}

// NewQueue loads any persisted mutations from the given cache directory.
func NewQueue(cacheDir string) *Queue {
	q := &Queue{path: cacheDir + "/" + cacheKey}
	data, err := os.ReadFile(q.path)
	if err != nil {
		q.ops = []Op{}
		return q
	}
	var ops []Op
	if err := json.Unmarshal(data, &ops); err != nil {
		q.ops = []Op{}
		return q
	}
	// Filter out invalid ops.
	valid := make([]Op, 0, len(ops))
	for _, op := range ops {
		if validOp(op) {
			valid = append(valid, op)
		}
	}
	q.ops = valid
	return q
}

// Pending returns the number of queued mutations.
func (q *Queue) Pending() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.ops)
}

func (q *Queue) persist() {
	data, _ := json.Marshal(q.ops)
	os.WriteFile(q.path, data, 0644)
}

// Star enqueues a star/unstar mutation, collapsing any earlier star/unstar
// for the same item so only the last intent survives.
func (q *Queue) Star(itemID, kind string, star bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	filtered := make([]Op, 0, len(q.ops))
	for _, op := range q.ops {
		if !(op.Op == "star" && op.ItemID == itemID && op.Kind == kind) {
			filtered = append(filtered, op)
		}
	}
	filtered = append(filtered, Op{Op: "star", ItemID: itemID, Kind: kind, Star: star})
	q.ops = filtered
	q.persist()
}

// Scrobble enqueues a scrobble mutation. Exact duplicates (same song + same
// submission flag) are folded into one.
func (q *Queue) Scrobble(songID string, submission bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, op := range q.ops {
		if op.Op == "scrobble" && op.SongID == songID && op.Submission == submission {
			return // already queued
		}
	}
	q.ops = append(q.ops, Op{Op: "scrobble", SongID: songID, Submission: submission})
	q.persist()
}

// Flush replays queued ops in order against the client, dropping each on success.
// onNetworkError classifies whether an error is a connectivity issue (stop and
// keep the rest) or a server rejection (drop the op and continue).
func (q *Queue) Flush(client Client, onNetworkError func(error) bool) int {
	q.mu.Lock()
	ops := q.ops
	q.mu.Unlock()

	flushed := 0
	for i := 0; i < len(ops); i++ {
		op := ops[i]
		var err error
		switch op.Op {
		case "star":
			err = client.SetStar(op.ItemID, op.Kind, op.Star)
		case "scrobble":
			err = client.Scrobble(op.SongID, op.Submission)
		}
		if err != nil {
			if onNetworkError(err) {
				// Preserve the rest for next time.
				q.mu.Lock()
				q.ops = ops[i:]
				q.persist()
				q.mu.Unlock()
				return flushed
			}
			// Server rejection: drop the bad op.
			flushed++
			continue
		}
		flushed++
	}

	q.mu.Lock()
	q.ops = []Op{}
	q.persist()
	q.mu.Unlock()
	return flushed
}

func validOp(op Op) bool {
	switch op.Op {
	case "star":
		return op.ItemID != "" && op.Kind != ""
	case "scrobble":
		return op.SongID != ""
	}
	return false
}
