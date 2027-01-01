package app

import (
	"testing"
	"time"

	"github.com/Gheat1/NaviTui/internal/models"
	"github.com/Gheat1/NaviTui/internal/playqueue"
)

func TestNaturalTrackEnd(t *testing.T) {
	for _, tc := range []struct {
		name        string
		mode        playqueue.Repeat
		start, want int
		sleep       bool
	}{
		{"advance", playqueue.RepeatOff, 0, 1, false},
		{"stop at end", playqueue.RepeatOff, 1, 1, false},
		{"repeat one", playqueue.RepeatOne, 0, 0, false},
		{"repeat all", playqueue.RepeatAll, 1, 0, false},
		{"sleep after track", playqueue.RepeatAll, 0, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestModel(t)
			q := m.state.Queue
			q.SetSongs([]models.Song{{ID: "a"}, {ID: "b"}}, tc.start)
			q.Repeat = tc.mode
			if tc.sleep {
				m.state.SleepIdx = len(sleepPresets) - 1
			}
			m.Update(trackEndMsg{})
			if q.Index != tc.want || m.state.SleepIdx != 0 {
				t.Fatalf("queue index %d, want %d, sleep preset %d", q.Index, tc.want, m.state.SleepIdx)
			}
		})
	}
}

func TestTimerContinuesAfterFirstTick(t *testing.T) {
	m := newTestModel(t)
	_, cmd := m.Update(tickMsg(time.Now()))
	if cmd == nil {
		t.Fatal("no next tick scheduled")
	}
	past := time.Now().Add(-time.Second)
	m.state.SleepDeadline = &past
	m.Update(cmd())
	if m.state.SleepDeadline != nil {
		t.Fatal("sleep timer did not fire")
	}
}
