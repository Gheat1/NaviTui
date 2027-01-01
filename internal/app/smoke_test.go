package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Gheat1/NaviTui/internal/config"
	"github.com/Gheat1/NaviTui/internal/models"
	"github.com/Gheat1/NaviTui/internal/player"
)

// newTestModel returns a model isolated from the real user's config/state
// (fresh XDG dirs, no client) so no real server or mpv is touched.
func newTestModel(t *testing.T) *Model {
	t.Helper()
	t.Setenv("PATH", t.TempDir()) // Do not launch a real mpv or replace a running player’s socket.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	return NewModel()
}

func TestPhoneLayoutSmoke(t *testing.T) {
	m := newTestModel(t)
	song := models.Song{ID: "1", Title: "A Long Song Title Here", Artist: "The Artist", Album: "Album", Duration: 245}
	song2 := models.Song{ID: "2", Title: "Second Track", Artist: "Other Artist", Album: "Album", Duration: 180}

	// Wipe anything restored from the real user's playback state so the
	// layout is deterministic.
	m.state.Songs = []models.Song{song, song2}
	m.state.View = "all-songs"
	m.viewCoverArt = ""
	m.playlistCoverArt = ""
	m.currentSongArt = ""
	m.state.Queue.SetSongs(m.state.Songs, 0)
	m.state.Playlists = []models.Playlist{{ID: "pl1", Name: "Chill Mix"}}
	m.tracksHighlight = 1
	m.queueHighlight = 1
	m.sidebarHighlight = 3

	sizes := []tea.WindowSizeMsg{
		{Width: 30, Height: 20},  // very narrow phone
		{Width: 50, Height: 30},  // portrait phone
		{Width: 90, Height: 25},  // small landscape
		{Width: 100, Height: 20}, // landscape phone, short
		{Width: 119, Height: 30}, // just under breakpoint
		{Width: 200, Height: 40}, // desktop (phone mode off)
	}
	for _, size := range sizes {
		var model tea.Model = m
		model, _ = m.Update(size)
		out := model.View()
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) > size.Height {
			t.Errorf("width=%d: view has %d lines, terminal height is %d", size.Width, len(lines), size.Height)
		}
		for i, ln := range lines {
			if lipgloss.Width(ln) > size.Width {
				t.Errorf("width=%d line %d overflows: %q", size.Width, i, ln)
			}
		}
		// Exercise every phone tab.
		if m.phoneMode {
			for tab := 0; tab < phoneTabCount; tab++ {
				m.setPhoneTab(tab)
				model.View()
			}
		}
	}

	// Same checks with a status line showing (shifts the layout down a row).
	m.statusMsg = "connecting to server..."
	m.Update(sizes[0])
	out := m.View()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) > sizes[0].Height {
		t.Errorf("with status: view has %d lines, terminal height is %d", len(lines), sizes[0].Height)
	}
	for i, ln := range lines {
		if lipgloss.Width(ln) > sizes[0].Width {
			t.Errorf("with status: line %d overflows: %q", i, ln)
		}
	}
}

// TestPhoneTap verifies tap routing on the phone layout: tab bar, controls,
// and list rows.
func TestPhoneTap(t *testing.T) {
	m := newTestModel(t)
	song := models.Song{ID: "1", Title: "A Long Song Title Here", Artist: "The Artist", Album: "Album", Duration: 245}
	song2 := models.Song{ID: "2", Title: "Second Track", Artist: "Other Artist", Album: "Album", Duration: 180}
	m.state.Songs = []models.Song{song, song2}
	m.state.View = "all-songs"
	m.currentSongArt = ""
	m.viewCoverArt = ""
	m.playlistCoverArt = ""
	m.state.Queue.SetSongs(m.state.Songs, 0)
	m.state.Playlists = nil
	m.Update(tea.WindowSizeMsg{Width: 50, Height: 30})

	// Tab bar: tap the "Tracks" tab (long labels, x in [9,17)).
	tab := m.phoneTabAt(10)
	if tab != phoneTabTracks {
		t.Fatalf("phoneTabAt(10) = %d, want Tracks", tab)
	}
	m.phoneTap(10, 1)
	if m.phoneTab != phoneTabTracks {
		t.Fatalf("tab tap did not switch to Tracks")
	}

	// Tracks list: tap the second row (row 2 = header + 1) → plays song 2.
	// With no client nothing can actually play, so assert the deterministic
	// side effects: highlight moves and the view jumps to the Now tab.
	m.phoneTap(10, 5)
	if m.tracksHighlight != 1 {
		t.Fatalf("tracks tap highlight = %d, want 1", m.tracksHighlight)
	}
	if m.phoneTab != phoneTabNow {
		t.Fatalf("tracks tap did not jump to Now tab (tab=%d)", m.phoneTab)
	}

	// With a status line showing, the tab bar moves down one row: taps that
	// used to hit tabs must be no-ops, and the same coordinates shifted by
	// one row must switch tabs again.
	m.statusMsg = "connecting to server..."
	if _, cmd := m.phoneTap(10, 1); cmd != nil {
		t.Fatalf("tap on status row returned a command: %v", cmd)
	}
	m.phoneTab = phoneTabQueue
	m.phoneTap(10, 2)
	if m.phoneTab != phoneTabTracks {
		t.Fatalf("status-shifted tab tap did not switch to Tracks (tab=%d)", m.phoneTab)
	}
}

// TestPhoneControlsTap verifies the media-bar zone mapping against the
// rendered segment layout: << ▶ >> -5s +5s | vol gauge %.
func TestPhoneControlsTap(t *testing.T) {
	// width 50, vol 80 → rightW = 13 → vol cluster at x 37..39.
	cases := []struct {
		x    int
		want string
	}{
		{0, "prev"}, {1, "prev"},
		{2, "play"}, {4, "play"},
		{5, "next"}, {6, "next"},
		{7, "none"}, {8, "none"},
		{9, "seek-5"}, {11, "seek-5"},
		{12, "none"},
		{13, "seek+5"}, {36, "seek+5"},
		{37, "mute"}, {39, "mute"},
		{40, "none"}, {49, "none"},
	}
	for _, tc := range cases {
		if got := phoneControlsZone(tc.x, 50, 80); got != tc.want {
			t.Errorf("width=50 vol=80 x=%d: got %q, want %q", tc.x, got, tc.want)
		}
	}
	// Too narrow for the vol cluster: it is dropped, +5s runs to the edge.
	for x := 13; x < 30; x++ {
		if got := phoneControlsZone(x, 30, 80); got != "seek+5" {
			t.Errorf("width=30 x=%d: got %q, want seek+5", x, got)
		}
	}
	// The mute zone tracks the % string length: vol=5 → " 5%" is 3 chars.
	if got := phoneControlsZone(38, 50, 5); got != "mute" {
		t.Errorf("width=50 vol=5 x=38: got %q, want mute", got)
	}
	if got := phoneControlsZone(37, 50, 5); got != "seek+5" {
		t.Errorf("width=50 vol=5 x=37: got %q, want seek+5", got)
	}
}

// TestNowPlayingVolumeAboveHundred guards renderNowPlaying against boosted
// volume: mpv accepts up to 130%, and the gauge used to compute a negative
// empty-cell count from that, panicking inside strings.Repeat.
func TestNowPlayingVolumeAboveHundred(t *testing.T) {
	m := newTestModel(t)
	np := &player.NullPlayer{}
	m.state.Player = np
	song := models.Song{ID: "1", Title: "Loud Track", Artist: "Artist", Album: "Album", Duration: 200}
	m.state.Songs = []models.Song{song}
	m.state.View = "all-songs"
	m.currentSongArt = ""
	m.viewCoverArt = ""
	m.playlistCoverArt = ""
	m.state.Queue.SetSongs(m.state.Songs, 0)
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 40})

	for _, vol := range []int{0, 1, 50, 99, 100, 101, 120, 130} {
		np.SetVolume(vol)
		if got := m.state.Player.Volume(); got != vol {
			t.Fatalf("SetVolume(%d): Volume() = %d", vol, got)
		}
		// Must not panic, and must render the full gauge width.
		out := m.renderNowPlaying(200)
		if lit, unlit := strings.Count(out, "▮"), strings.Count(out, "▯"); lit+unlit != 5 {
			t.Errorf("vol=%d: gauge has %d lit + %d unlit cells, want 5 total", vol, lit, unlit)
		}
		m.View()
	}

	// Repeated volume-up keypresses must not crash either.
	np.SetVolume(0)
	for i := 0; i < 40; i++ {
		m.adjustVolume(5)
		m.View()
	}
	if got := m.state.Player.Volume(); got != 130 {
		t.Errorf("volume after 40 boosts = %d, want clamp at 130", got)
	}
}

// TestServerSwitchReset verifies the server-switch Enter path clears every
// piece of stale state (songs, playlists, queue, covers, colors, highlights,
// view) so the focused panel refreshes against the new server instead of
// showing leftovers from the previous one.
func TestServerSwitchReset(t *testing.T) {
	m := newTestModel(t)
	m.state.Cfg.Profiles = []config.ServerProfile{
		{Name: "srv1", Server: "http://127.0.0.1:1"},
		{Name: "srv2", Server: "http://127.0.0.1:1"}, // connection refused instantly
	}
	m.state.Cfg.ActiveProfile = "srv1"
	m.state.Client = nil // no network in tests (skips ping and state save)

	// Populate stale state as if browsing the old server.
	m.state.View = "pl:pl1"
	m.state.Songs = []models.Song{{ID: "1", Title: "Old Song"}}
	m.state.Playlists = []models.Playlist{{ID: "pl1", Name: "Old Playlist"}}
	m.state.Queue.SetSongs(m.state.Songs, 0)
	m.playlistColors = map[string]string{"pl1": "#ffffff"}
	m.playlistCoverArt = "/cache/art/old.jpg"
	m.viewCoverArt = "/cache/art/old.jpg"
	m.currentSongArt = "/cache/art/old.jpg"
	m.sidebarHighlight = 2
	m.tracksHighlight = 3
	m.queueHighlight = 4

	m.openModal("server-switch")
	m.modalCursor = 1 // pick srv2

	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	_ = model

	if m.state.ActiveProfile != "srv2" {
		t.Errorf("ActiveProfile = %q, want srv2", m.state.ActiveProfile)
	}
	if m.modalOpen {
		t.Error("modal still open after switch")
	}
	if m.state.View != "all-songs" {
		t.Errorf("View = %q, want all-songs", m.state.View)
	}
	if m.state.Songs != nil || m.state.Playlists != nil {
		t.Error("songs/playlists not cleared")
	}
	if m.state.Queue.Current() != nil {
		t.Error("queue not cleared")
	}
	if m.sidebarHighlight != 0 || m.tracksHighlight != 0 || m.queueHighlight != 0 {
		t.Error("highlights not reset to 0")
	}
	if m.playlistCoverArt != "" || m.viewCoverArt != "" || m.currentSongArt != "" {
		t.Error("cached cover art not cleared")
	}
	if len(m.playlistColors) != 0 {
		t.Error("playlist colors not cleared")
	}
	if !strings.Contains(m.statusMsg, "srv2") {
		t.Errorf("expected ping-failure status naming srv2, got %q", m.statusMsg)
	}
}
