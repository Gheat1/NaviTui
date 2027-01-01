package app

// Application state for the navitui TUI.
// Centralizes all mutable state so the rendering and action layers can
// operate on a single, consistent snapshot.

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"time"

	"github.com/Gheat1/NaviTui/internal/api"
	"github.com/Gheat1/NaviTui/internal/config"
	"github.com/Gheat1/NaviTui/internal/models"
	"github.com/Gheat1/NaviTui/internal/mutations"
	"github.com/Gheat1/NaviTui/internal/player"
	"github.com/Gheat1/NaviTui/internal/playqueue"
)

const stateFileName = "playback_state.json"

// ServerPlaybackState holds the playback state for a single server.
type ServerPlaybackState struct {
	ProfileName      string           `json:"profile_name"`
	View             string           `json:"view"`
	Queue            []models.Song    `json:"queue"`
	QueueIndex       int              `json:"queue_index"`
	QueueShuffle     bool             `json:"queue_shuffle"`
	QueueRepeat      playqueue.Repeat `json:"queue_repeat"`
	CurrentPosition  float64          `json:"current_position"`
	CurrentSongID    string           `json:"current_song_id"`
	Volume           int              `json:"volume"`
	ActivePanel      int              `json:"active_panel"`
	SidebarHighlight int              `json:"sidebar_highlight"`
	TracksHighlight  int              `json:"tracks_highlight"`
	QueueHighlight   int              `json:"queue_highlight"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

// PlaybackStateFile is the top-level structure for the state file.
type PlaybackStateFile struct {
	Servers map[string]ServerPlaybackState `json:"servers"`
	Version int                            `json:"version"`
}

// activePanel indicates which of the three main panels has focus.
type activePanel int

const (
	panelSidebar activePanel = iota
	panelTracks
	panelQueue
)

// State holds every mutable value the TUI needs to render itself.
type State struct {
	// Configuration loaded from player.toml.
	Cfg *config.Config

	// Subsonic API client; nil before onboarding.
	Client *api.Client

	// Playback engine (mpv wrapper or null stub).
	Player player.PlayerInterface

	// The play queue — ordering, shuffle, and repeat.
	Queue *playqueue.PlayQueue

	// Offline mutations queue (buffered stars, scrobbles).
	Mutations *mutations.Queue

	// View state.
	View       string // current sidebar view id ("all-songs", "pl:<id>", ...)
	Songs      []models.Song
	Playlists  []models.Playlist

	// Queue and playback bookkeeping.
	ResumePosition float64
	Scrobbled      bool

	// UI state.
	ActivePanel   activePanel
	Zen           bool
	Tick          int64
	SleepIdx      int
	SleepDeadline *time.Time

	// Persisted UI state (set by Model before save).
	SidebarHighlight int
	TracksHighlight  int
	QueueHighlight   int

	// Profiles for multi-server support.
	ActiveProfile string
}

// NewState creates and initialises the application state.
func NewState() *State {
	cfg := config.Load()
	config.WriteTemplate()

	s := &State{
		Cfg:         cfg,
		Queue:       playqueue.NewPlayQueue(),
		View:        "all-songs",
		ActivePanel: panelSidebar,
	}

	// Auto-connect to the configured active profile, or the first one.
	if len(cfg.Profiles) > 0 {
		idx := 0
		if cfg.ActiveProfile != "" {
			for i, p := range cfg.Profiles {
				if p.Name == cfg.ActiveProfile {
					idx = i
					break
				}
			}
		}
		logf("auto-connecting to profile %q (%s)", cfg.Profiles[idx].Name, cfg.Profiles[idx].Server)
		s.ConnectToProfile(&cfg.Profiles[idx])
	}

	return s
}

// PlayStreamSource determines where to play a song from: a cached local file
// if available, else the server stream URL. Returns "" if no source is available.
func (s *State) PlayStreamSource(song *models.Song) string {
	if s.Client == nil {
		return ""
	}
	if local := s.Client.CachedStream(song.ID); local != "" {
		return local
	}
	return s.Client.StreamURL(song.ID)
}

// RefreshSongs asks the server for fresh data for the current view.
func (s *State) RefreshSongs() ([]models.Song, string, error) {
	if s.Client == nil {
		return nil, "", nil
	}
	viewID := s.View
	title := s.TracksTitle()

	switch {
	case viewID == "all-songs" || viewID == "shuffle-all":
		songs, err := s.Client.GetAllSongs(5000)
		return songs, title, err

	case viewID == "newest", viewID == "recent", viewID == "frequent":
		songs, err := s.Client.GetSongsByAlbums(viewID, 15)
		return songs, title, err

	case viewID == "starred":
		songs, err := s.Client.GetStarred()
		return songs, title, err

	case len(viewID) > 3 && viewID[:3] == "pl:":
		pid := viewID[3:]
		songs, err := s.Client.GetPlaylistSongs(pid)
		return songs, title, err
	}
	return nil, title, nil
}

// TracksTitle returns the display title for the current view.
func (s *State) TracksTitle() string {
	if len(s.View) > 3 && s.View[:3] == "pl:" {
		pid := s.View[3:]
		for _, p := range s.Playlists {
			if p.ID == pid {
				return p.Name
			}
		}
		return "playlist"
	}
	if label, ok := viewLabels[s.View]; ok {
		return label
	}
	return ""
}

// ConnectToProfile creates a new API client for the given profile and assigns it.
// It does not test the connection; call Ping() separately.
func (s *State) ConnectToProfile(profile *config.ServerProfile) {
	if profile == nil {
		s.Client = nil
		return
	}
	dirs := config.NewAppDirs()
	s.Client = api.NewClient(
		profile.Server,
		profile.Username,
		profile.Token,
		profile.Salt,
		dirs.CacheDir+"/art",
		dirs.CacheDir+"/audio",
		s.Cfg.MaxBitrate,
		s.Cfg.StreamFormat,
		profile.TlsSkipVerify,
	)
	s.ActiveProfile = profile.Name
}

// SwitchToProfile connects to the profile at the given index.
func (s *State) SwitchToProfile(idx int) {
	if s.Cfg == nil || idx < 0 || idx >= len(s.Cfg.Profiles) {
		return
	}
	s.ConnectToProfile(&s.Cfg.Profiles[idx])
}

// ShuffleEverything plays the current songs list in random order.
func (s *State) ShuffleEverything() {
	if len(s.Songs) == 0 {
		return
	}
	if !s.Queue.Shuffle {
		s.Queue.ToggleShuffle()
	}
	start := rand.Intn(len(s.Songs))
	s.Queue.SetSongs(s.Songs, start)
}

// SavePlaybackState saves the current playback state for the active profile.
func (s *State) SavePlaybackState() error {
	if s.Client == nil || s.ActiveProfile == "" {
		return nil
	}

	dirs := config.NewAppDirs()
	path := filepath.Join(dirs.CacheDir, stateFileName)

	// Load existing state.
	var stateFile PlaybackStateFile
	data, err := os.ReadFile(path)
	if err == nil {
		json.Unmarshal(data, &stateFile)
	}
	if stateFile.Servers == nil {
		stateFile.Servers = make(map[string]ServerPlaybackState)
	}

	currentSong := s.Queue.Current()
	var currentSongID string
	if currentSong != nil {
		currentSongID = currentSong.ID
	}

	pos := 0.0
	if s.Player.Active() {
		pos = s.Player.Position()
	}

	serverState := ServerPlaybackState{
		ProfileName:      s.ActiveProfile,
		View:             s.View,
		Queue:            s.Queue.Songs,
		QueueIndex:       s.Queue.Index,
		QueueShuffle:     s.Queue.Shuffle,
		QueueRepeat:      s.Queue.Repeat,
		CurrentPosition:  pos,
		CurrentSongID:    currentSongID,
		Volume:           s.Player.Volume(),
		ActivePanel:      int(s.ActivePanel),
		SidebarHighlight: s.SidebarHighlight,
		TracksHighlight:  s.TracksHighlight,
		QueueHighlight:   s.QueueHighlight,
		UpdatedAt:        time.Now(),
	}

	stateFile.Servers[s.ActiveProfile] = serverState
	stateFile.Version = 1

	data, err = json.MarshalIndent(stateFile, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// RestorePlaybackState restores the playback state for the active profile.
// Returns true if state was restored.
func (s *State) RestorePlaybackState() bool {
	if s.Client == nil || s.ActiveProfile == "" {
		return false
	}

	dirs := config.NewAppDirs()
	path := filepath.Join(dirs.CacheDir, "playback_state.json")

	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	var stateFile PlaybackStateFile
	if err := json.Unmarshal(data, &stateFile); err != nil {
		return false
	}

	serverState, ok := stateFile.Servers[s.ActiveProfile]
	if !ok {
		return false
	}

	// Only restore if state is recent (within 7 days).
	if time.Since(serverState.UpdatedAt) > 7*24*time.Hour {
		return false
	}

	// Restore queue and playback state.
	if len(serverState.Queue) > 0 && serverState.QueueIndex >= 0 && serverState.QueueIndex < len(serverState.Queue) {
		s.Queue.Songs = serverState.Queue
		s.Queue.Index = serverState.QueueIndex
		s.Queue.Shuffle = serverState.QueueShuffle
		s.Queue.Repeat = serverState.QueueRepeat

		// If shuffle is on, we need to preserve the original order.
		if s.Queue.Shuffle {
			s.Queue.Original = append([]models.Song{}, serverState.Queue...)
		}

		// Set resume position for the current track.
		if serverState.CurrentSongID != "" {
			current := s.Queue.Current()
			if current != nil && current.ID == serverState.CurrentSongID {
				s.ResumePosition = serverState.CurrentPosition
			}
		}

		// Restore volume.
		s.Player.SetVolume(serverState.Volume)

		// Restore view.
		s.View = serverState.View

		// Restore UI state.
		s.ActivePanel = activePanel(serverState.ActivePanel)
		s.SidebarHighlight = serverState.SidebarHighlight
		s.TracksHighlight = serverState.TracksHighlight
		s.QueueHighlight = serverState.QueueHighlight

		return true
	}

	return false
}
