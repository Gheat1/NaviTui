package player

// Playback engine — communicates with mpv via JSON IPC.
// All commands are fire-and-forget (no blocking the UI thread).
// Property changes and end-file events arrive via the event loop.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

type ipcRequest struct {
	Command   []any `json:"command"`
	RequestID int   `json:"request_id,omitempty"`
}

type ipcEvent struct {
	Event  string          `json:"event"`
	Name   string          `json:"name,omitempty"`
	Reason string          `json:"reason,omitempty"` // end-file reason
	Data   json.RawMessage `json:"data"`
}

type Player struct {
	mu         sync.RWMutex
	socketPath string
	conn       net.Conn
	writer     *bufio.Writer
	cmd        *exec.Cmd
	volume     int
	position   float64
	duration   float64
	level      float64
	url        string
	retried    bool
	wantPlay   bool
	paused     bool
	muted      bool
	speed      float64
	playGen    int // incremented on each Play(); stale end-file events are discarded
	onPosition func(pos, dur float64)
	onTrackEnd func(failed bool)
	closing    bool
}

func NewPlayer(onPosition func(float64, float64), onTrackEnd func(bool)) *Player {
	return &Player{
		volume:     80,
		speed:      1.0,
		onPosition: onPosition,
		onTrackEnd: onTrackEnd,
	}
}

func (p *Player) Start() error {
	home, _ := os.UserHomeDir()
	sockDir := filepath.Join(home, ".cache", "navitui")
	if err := os.MkdirAll(sockDir, 0700); err != nil {
		return err
	}
	p.socketPath = filepath.Join(sockDir, fmt.Sprintf("mpv-%d.sock", os.Getpid()))
	os.Remove(p.socketPath)

	args := []string{
		"--no-terminal", "--no-video", "--idle",
		"--input-ipc-server=" + p.socketPath,
		"--volume=" + strconv.Itoa(p.volume),
	}
	if ao := audioOutput(); ao != "" {
		args = append(args, "--ao="+ao)
	}
	p.cmd = exec.Command("mpv", args...)
	if err := p.cmd.Start(); err != nil {
		return fmt.Errorf("mpv start: %w", err)
	}

	// Wait for socket.
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
		conn, err := net.Dial("unix", p.socketPath)
		if err == nil {
			p.conn = conn
			p.writer = bufio.NewWriter(conn)
			go p.readLoop()
			// Observe properties.
			p.send("observe_property", 1, "time-pos")
			p.send("observe_property", 2, "duration")
			p.send("observe_property", 3, "pause")
			p.send("observe_property", 4, "volume")
			p.send("observe_property", 5, "mute")
			return nil
		}
	}
	p.Close()
	return fmt.Errorf("mpv IPC socket did not appear")
}

// readLoop reads lines from mpv and dispatches events + responses.
func (p *Player) readLoop() {
	scanner := bufio.NewScanner(p.conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 64*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		// Events have "event" field; responses don't.
		var event ipcEvent
		if err := json.Unmarshal(line, &event); err != nil {
			continue
		}
		switch event.Event {
		case "property-change":
			p.handleProp(event)
		case "end-file":
			p.handleEndFile(event.Reason)
		}
	}
}

func (p *Player) handleProp(event ipcEvent) {
	switch event.Name {
	case "time-pos":
		var pos float64
		json.Unmarshal(event.Data, &pos)
		p.mu.Lock()
		p.position = pos
		if p.wantPlay && !p.paused {
			p.level = 0.5 + 0.3*math.Sin(pos*2.1)
		}
		cb := p.onPosition
		dur := p.duration
		p.mu.Unlock()
		if cb != nil {
			cb(pos, dur)
		}
	case "duration":
		var dur float64
		json.Unmarshal(event.Data, &dur)
		p.mu.Lock()
		p.duration = dur
		p.mu.Unlock()
	case "pause":
		var paused bool
		json.Unmarshal(event.Data, &paused)
		p.mu.Lock()
		p.paused = paused
		if paused {
			p.level = 0
		}
		p.mu.Unlock()
	case "volume":
		var vol float64
		json.Unmarshal(event.Data, &vol)
		p.mu.Lock()
		p.volume = int(vol)
		p.mu.Unlock()
	case "mute":
		var muted bool
		json.Unmarshal(event.Data, &muted)
		p.mu.Lock()
		p.muted = muted
		p.mu.Unlock()
	}
}

func (p *Player) handleEndFile(reason string) {
	p.mu.Lock()
	if !p.wantPlay {
		p.mu.Unlock()
		return
	}
	p.level = 0

	gen := p.playGen
	log.Printf("[player] end-file reason=%q pos=%.1f dur=%.1f retried=%v gen=%d", reason, p.position, p.duration, p.retried, gen)

	// Retry once on error or premature end (position well before duration).
	if !p.retried && p.url != "" {
		shouldRetry := reason == "error" ||
			(reason != "stop" && reason != "quit" && reason != "" && p.duration > 0 && p.position < p.duration-eofShortTolerance)
		if shouldRetry {
			p.retried = true
			url := p.url
			pos := math.Max(0, p.position-1.0)
			log.Printf("[player] retrying at pos=%.1f", pos)
			p.mu.Unlock()
			p.reload(url, pos)
			return
		}
	}

	// If Play() was called again since this track started, discard the event.
	// This prevents stale end-file callbacks from cascading into
	// actionNextTrack() and playing the wrong track.
	if p.playGen != gen {
		p.mu.Unlock()
		return
	}

	// Skip onTrackEnd for "stop" and empty reason. Both happen when a new
	// Play() sends "stop" + "loadfile" in quick succession — the old track's
	// end-file fires with reason="" or "stop". Firing onTrackEnd here would
	// cascade into actionNextTrack() and override the user's selection.
	if reason == "stop" || reason == "" {
		p.mu.Unlock()
		return
	}

	p.wantPlay = false
	failed := reason == "error"
	cb := p.onTrackEnd
	p.mu.Unlock()
	if cb != nil {
		cb(failed)
	}
}

// send is fire-and-forget — never blocks the caller.
func (p *Player) send(args ...any) {
	p.mu.RLock()
	w := p.writer
	p.mu.RUnlock()
	if w == nil {
		return
	}
	req := ipcRequest{Command: args}
	data, _ := json.Marshal(req)
	data = append(data, '\n')
	p.mu.Lock()
	_, err := w.Write(data)
	if err == nil {
		err = w.Flush()
	}
	p.mu.Unlock()
}

func (p *Player) Play(url string, start float64) {
	p.mu.Lock()
	p.playGen++
	p.url = url
	p.retried = false
	p.mu.Unlock()
	p.reload(url, start)
}

func (p *Player) reload(url string, start float64) {
	p.mu.Lock()
	p.wantPlay = true
	p.position = start
	p.duration = 0
	p.mu.Unlock()
	p.send("stop")
	p.send("loadfile", url, "replace")
	p.SetPaused(false)
	if start > 0 {
		time.Sleep(100 * time.Millisecond)
		p.send("seek", start, "absolute")
	}
}

func (p *Player) Stop() {
	p.mu.Lock()
	p.wantPlay = false
	p.position = 0
	p.duration = 0
	p.level = 0
	p.mu.Unlock()
	p.send("stop")
}

func (p *Player) Paused() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.paused
}

func (p *Player) SetPaused(paused bool) {
	p.send("set_property", "pause", paused)
}

func (p *Player) TogglePause() {
	p.send("cycle", "pause")
}

func (p *Player) Active() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.wantPlay
}

func (p *Player) Level() float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.level
}

func (p *Player) Seek(seconds float64) {
	p.send("seek", seconds, "relative")
}

func (p *Player) SeekTo(fraction float64) {
	p.mu.RLock()
	dur := p.duration
	p.mu.RUnlock()
	if dur > 0 {
		p.send("seek", fraction*dur, "absolute")
	}
}

func (p *Player) Volume() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.volume
}

func (p *Player) SetVolume(value int) int {
	clamped := max(0, min(130, value))
	p.send("set_property", "volume", clamped)
	return clamped
}

func (p *Player) Muted() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.muted
}

func (p *Player) ToggleMute() bool {
	p.send("cycle", "mute")
	p.mu.RLock()
	defer p.mu.RUnlock()
	return !p.muted
}

func (p *Player) Speed() float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.speed
}

func (p *Player) SetSpeed(value float64) float64 {
	clamped := max(0.25, min(4.0, value))
	p.send("set_property", "speed", clamped)
	p.mu.Lock()
	p.speed = clamped
	p.mu.Unlock()
	return clamped
}

func (p *Player) Position() float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.position
}

func (p *Player) Duration() float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.duration
}

func (p *Player) Close() {
	p.mu.Lock()
	p.closing = true
	p.mu.Unlock()
	p.send("quit")
	if p.conn != nil {
		p.conn.Close()
	}
	if p.cmd != nil {
		p.cmd.Process.Kill()
		p.cmd.Wait()
		os.Remove(p.socketPath)
	}
}

// ── NullPlayer ─────────────────────────────────────────────────────────

type NullPlayer struct{ vol int }

func (n *NullPlayer) Play(string, float64)       {}
func (n *NullPlayer) Stop()                      {}
func (n *NullPlayer) Paused() bool               { return true }
func (n *NullPlayer) SetPaused(bool)             {}
func (n *NullPlayer) TogglePause()               {}
func (n *NullPlayer) Active() bool               { return false }
func (n *NullPlayer) Level() float64             { return 0 }
func (n *NullPlayer) Seek(float64)               {}
func (n *NullPlayer) SeekTo(float64)             {}
func (n *NullPlayer) Volume() int                { return n.vol }
func (n *NullPlayer) SetVolume(v int) int        { n.vol = max(0, min(130, v)); return n.vol }
func (n *NullPlayer) Muted() bool                { return false }
func (n *NullPlayer) ToggleMute() bool           { return false }
func (n *NullPlayer) Speed() float64             { return 1.0 }
func (n *NullPlayer) SetSpeed(v float64) float64 { return max(0.25, min(4.0, v)) }
func (n *NullPlayer) Close()                     {}
func (n *NullPlayer) Position() float64          { return 0 }
func (n *NullPlayer) Duration() float64          { return 0 }

// ── Interface ──────────────────────────────────────────────────────────

type PlayerInterface interface {
	Play(url string, start float64)
	Stop()
	Paused() bool
	SetPaused(bool)
	TogglePause()
	Active() bool
	Level() float64
	Seek(seconds float64)
	SeekTo(fraction float64)
	Volume() int
	SetVolume(value int) int
	Muted() bool
	ToggleMute() bool
	Speed() float64
	SetSpeed(value float64) float64
	Close()
	Position() float64
	Duration() float64
}

func CreatePlayer(onPosition func(float64, float64), onTrackEnd func(bool)) PlayerInterface {
	if _, err := exec.LookPath("mpv"); err != nil {
		return &NullPlayer{vol: 80}
	}
	p := NewPlayer(onPosition, onTrackEnd)
	if err := p.Start(); err != nil {
		log.Printf("[player] %v", err)
		return &NullPlayer{vol: 80}
	}
	return p
}

const eofShortTolerance = 5.0
