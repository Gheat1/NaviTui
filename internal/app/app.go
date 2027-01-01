package app

// NaviTui — the main TUI application.
// Songs-first: one sidebar of ways-to-list-tracks (views + playlists), one big
// tracks pane, cover + queue on the right. No tabs, no album browsing.
//
// Cache-first everywhere: every pane renders from the last-known JSON cache
// instantly, then a refresh fetches fresh rows and swaps them in silently.
// One 8fps heartbeat drives every animation (logo shimmer, visualizer,
// progress pulse, marquee, spinners); each tick repaints only a few cells.

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Gheat1/NaviTui/internal/anim"
	"github.com/Gheat1/NaviTui/internal/art"
	"github.com/Gheat1/NaviTui/internal/config"
	"github.com/Gheat1/NaviTui/internal/models"
	"github.com/Gheat1/NaviTui/internal/player"
)

// ── runtime log ──────────────────────────────────────────────────────

var logFile *os.File

// initLog opens a timestamped log file under ~/.cache/navitui/logs/.
func initLog() {
	home, _ := os.UserHomeDir()
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		cache = filepath.Join(home, ".cache")
	}
	dir := filepath.Join(cache, "navitui", "logs")
	os.MkdirAll(dir, 0755)
	path := filepath.Join(dir, fmt.Sprintf("navitui-%s.log", time.Now().Format("20060102-150405")))
	f, err := os.Create(path)
	if err != nil {
		return
	}
	logFile = f
	log.SetOutput(f)
	log.SetFlags(log.Ltime | log.Lshortfile)
	log.Printf("navitui starting — config %s", config.ConfigDir())
}

// logf writes a formatted log line to the runtime log file.
func logf(format string, args ...any) {
	if logFile != nil {
		log.Printf(format, args...)
	}
}

func init() {
	initLog()
}

// ── style palette — Catppuccin Mocha ──────────────────────────────────

var (
	colorText   = lipgloss.Color("#cdd6f4")
	colorDim    = lipgloss.Color("#a6adc8")
	colorFaint  = lipgloss.Color("#585b70")
	colorBlue   = lipgloss.Color("#89b4fa")
	colorLav    = lipgloss.Color("#b4befe")
	colorMauve  = lipgloss.Color("#cba6f7")
	colorGreen  = lipgloss.Color("#a6e3a1")
	colorPeach  = lipgloss.Color("#fab387")
	colorRed    = lipgloss.Color("#f38ba8")
	colorYellow = lipgloss.Color("#f9e2af")
	colorSub    = lipgloss.Color("#bac2de")
	colorWhite = lipgloss.Color("#e0e4f0")

	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorFaint).
			Padding(0, 1)

	panelFocusStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBlue).
			Padding(0, 1)

	dimStyle   = lipgloss.NewStyle().Foreground(colorDim)
	faintStyle = lipgloss.NewStyle().Foreground(colorFaint)
	boldStyle  = lipgloss.NewStyle().Bold(true)
	subStyle   = lipgloss.NewStyle().Foreground(colorSub)
	blueStyle  = lipgloss.NewStyle().Foreground(colorBlue)
	greenStyle = lipgloss.NewStyle().Foreground(colorGreen)
	redStyle   = lipgloss.NewStyle().Foreground(colorRed)
	peachStyle = lipgloss.NewStyle().Foreground(colorPeach)
	mauveStyle  = lipgloss.NewStyle().Foreground(colorMauve)
	lavStyle    = lipgloss.NewStyle().Foreground(colorLav)
	yellowStyle = lipgloss.NewStyle().Foreground(colorYellow)
	whiteStyle  = lipgloss.NewStyle().Foreground(colorWhite)
	whiteBold   = lipgloss.NewStyle().Bold(true).Foreground(colorWhite)
)

// ── view definitions ──────────────────────────────────────────────────

// Views that appear in the sidebar, matching the original Python project.
type viewDef struct {
	id    string
	label string
}

var views = []viewDef{
	{"all-songs", "♫ all tracks"},
	{"newest", "＋ recently added"},
	{"recent", "↻ recently played"},
	{"frequent", "★ most played"},
	{"starred", "♥ starred"},
	{"shuffle-all", "⌀ shuffle everything"},
}

var viewLabels map[string]string

func init() {
	viewLabels = make(map[string]string, len(views))
	for _, v := range views {
		viewLabels[v.id] = v.label
	}
}

// Playback speed steps cycled by the speed action:
// 1.0 first so a fresh press reads as "no change yet" only after wrapping.
var speedSteps = []float64{1.0, 1.25, 1.5, 1.75, 2.0, 0.75}

// Sleep timer presets in minutes. 0 = off, -1 = stop at end of current track.
// Cycled by the sleep action; index 0 is always off.
var sleepPresets = []int{0, 15, 30, 45, 60, -1}

// ── messages ──────────────────────────────────────────────────────────

type tickMsg time.Time
type songsLoadedMsg struct {
	songs       []models.Song
	title       string
	err         error
	autoRefresh bool // true if triggered by periodic refresh, not user action
}
type playlistsLoadedMsg struct {
	playlists []models.Playlist
	err       error
}
type artLoadedMsg struct {
	path string
	key  string
}
type positionMsg struct {
	pos float64
	dur float64
}
type trackEndMsg struct {
	failed bool
}

// ── Model ─────────────────────────────────────────────────────────────

// Model is the main bubbletea model for navitui.
type Model struct {
	state   *State
	help    help.Model
	keys    keyMap

	// Dimensions.
	width  int
	height int

	// Phone / small-screen mode. When the terminal is too narrow for the
	// 3-panel layout, navitui renders a tabbed single-panel phone UI instead.
	phoneMode bool
	phoneTab  int

	// Fake EQ visualizer for the phone "Now" tab.
	viz *anim.VizModel

	// Loading states.
	loadingView   bool
	loadingPlaylists bool

	// Input mode for filter/search.
	filtering bool
	filter    string

	// The number of items selected in each list for /j/k repeat counting.
	sidebarHighlight int
	tracksHighlight  int
	queueHighlight   int

	// Modal / popup state.
	modalOpen        bool
	modalMode        string
	modalCursor      int
	modalInputs      []string
	modalInputIdx    int
	modalError       string
	modalSelect      int
	modalSkipVerify  bool

	// Status message displayed below topbar, auto-clears.
	statusMsg   string
	statusTicks int

	// Vim gg pending state.
	pendingG bool

	// Cover art path for the currently selected playlist.
	playlistCoverArt string

	// Cover art path for the currently playing song.
	currentSongArt string

	// Cover art path for the current view header (tracks panel).
	viewCoverArt string

	// Accent color extracted from each playlist's cover art (playlist ID → hex color).
	playlistColors map[string]string

	// Whether the current track is still loading/buffering.
	// Cleared on first position or duration update from the player.
	trackLoading bool

	// Dynamic theme colors extracted from cover art.
	themeAccent    string
	themeSecondary string
	themeBg        string

	// Channel for player callbacks to send messages.
	playerMsgs chan tea.Msg
}

// NewModel creates and initialises the main application model.
func NewModel() *Model {
	state := NewState()
	msgs := make(chan tea.Msg, 64)

	// Set up the player with callbacks that send messages.
	state.Player = player.CreatePlayer(
		func(pos, dur float64) {
			select {
			case msgs <- positionMsg{pos: pos, dur: dur}:
			default:
			}
		},
		func(failed bool) {
			select {
			case msgs <- trackEndMsg{failed: failed}:
			default:
			}
		},
	)

	// Restore playback state for this profile (now that player exists).
	state.RestorePlaybackState()

	h := help.New()
	h.Styles = help.Styles{
		ShortKey:       lipgloss.NewStyle().Foreground(colorWhite),
		ShortDesc:      lipgloss.NewStyle().Foreground(colorDim),
		ShortSeparator: lipgloss.NewStyle().Foreground(colorFaint),
		FullKey:        lipgloss.NewStyle().Foreground(colorWhite),
		FullDesc:       lipgloss.NewStyle().Foreground(colorDim),
		FullSeparator:  lipgloss.NewStyle().Foreground(colorFaint),
		Ellipsis:       lipgloss.NewStyle().Foreground(colorFaint),
	}

	return &Model{
		state:           state,
		help:            h,
		keys:            defaultKeys(),
		playerMsgs:      msgs,
		playlistColors:  make(map[string]string),
		viz:             anim.NewVizModel(14),
		sidebarHighlight: state.SidebarHighlight,
		tracksHighlight:  state.TracksHighlight,
		queueHighlight:   state.QueueHighlight,
	}
}

// ── tea.Model implementation ──────────────────────────────────────────

// Init initializes the model.
func (m *Model) Init() tea.Cmd {
	if hint := player.MpvHint(); hint != "" {
		m.setStatus(hint)
	}
	cmds := []tea.Cmd{
		tickEvery(tickInterval),
		m.loadPlaylistsCmd(),
		m.loadViewCmd(false),
		m.listenPlayerMsgs(),
	}

	// If state was restored, load cover art for the current song and view.
	if song := m.state.Queue.Current(); song != nil {
		coverID := resolveSongCoverID(song)
		if coverID != "" {
			cmds = append(cmds, m.loadCoverArtCmd(coverID, "song"))
		}
	}
	if m.state.View != "" {
		cmds = append(cmds, m.loadViewCoverCmd())
	}

	return tea.Batch(cmds...)
}

// listenPlayerMsgs returns a command that listens for player callback messages.
func (m *Model) listenPlayerMsgs() tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-m.playerMsgs
		if !ok {
			return nil
		}
		return msg
	}
}

const tickInterval = time.Second / 8

// tickEvery returns a command that sends a tick at the given interval.
func tickEvery(d time.Duration) tea.Cmd {
	return tea.Every(d, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// Update handles messages and key events.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		prevMode := m.phoneMode
		m.width = msg.Width
		m.height = msg.Height
		m.help.Width = msg.Width
		m.phoneMode = msg.Width < phoneBreakpoint
		// When first switching to phone mode, sync the tab to whatever panel
		// was focused in the desktop layout.
		if m.phoneMode && !prevMode {
			switch m.state.ActivePanel {
			case panelSidebar:
				m.setPhoneTab(phoneTabLibrary)
			case panelTracks:
				m.setPhoneTab(phoneTabTracks)
			default:
				m.setPhoneTab(phoneTabQueue)
			}
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKeyMsg(msg)

	case tea.MouseMsg:
		return m.handleMouseMsg(msg)

	case tickMsg:
		m.state.Tick++
		return m, m.handleTick()

	case songsLoadedMsg:
		m.loadingView = false
		if msg.err == nil {
			m.state.Songs = msg.songs
			logf("loaded %d songs (%s)", len(msg.songs), msg.title)
			if len(msg.songs) == 0 {
				m.setStatus("no songs found on this server")
			} else {
				m.setStatus(fmt.Sprintf("loaded %d songs", len(msg.songs)))
			}
			// Clamp tracks highlight to valid range.
			if len(msg.songs) > 0 && m.tracksHighlight >= len(msg.songs) {
				m.tracksHighlight = len(msg.songs) - 1
			}
			// Only update queue when nothing is playing. Switching playlists
			// or auto-refresh must not interrupt active playback.
			if !m.state.Player.Active() {
				if len(msg.songs) > 0 {
					start := 0
					if m.tracksHighlight >= 0 && m.tracksHighlight < len(msg.songs) {
						start = m.tracksHighlight
					}
					m.state.Queue.SetSongs(msg.songs, start)
					m.queueHighlight = m.state.Queue.Index
				} else {
					m.state.Queue.Clear()
					m.state.Player.Stop()
					m.queueHighlight = 0
				}
			}
			m.syncAndSave()
			// Load view cover for tracks panel header.
			cmds := []tea.Cmd{m.loadViewCoverCmd()}
			// If nothing is playing, show the highlighted track's cover in the side panel.
			if !m.state.Player.Active() && len(msg.songs) > 0 {
				idx := m.tracksHighlight
				if idx < 0 || idx >= len(msg.songs) {
					idx = 0
				}
				coverID := resolveSongCoverID(&msg.songs[idx])
				if coverID != "" {
					m.tryCachedCover(coverID, "song")
					cmds = append(cmds, m.loadCoverArtCmd(coverID, "song"))
				}
			}
			// If playlist has no cover yet, try first track's album art.
			if strings.HasPrefix(m.state.View, "pl:") && m.playlistCoverArt == "" && len(msg.songs) > 0 {
				coverID := resolveSongCoverID(&msg.songs[0])
				if coverID != "" {
					logf("[cover] songsLoaded: fallback to first track coverID=%s", coverID)
					m.tryCachedCover(coverID, "playlist")
					cmds = append(cmds, m.loadCoverArtCmd(coverID, "playlist"))
				}
			}
			return m, tea.Batch(cmds...)
		} else {
			logf("load songs error: %v", msg.err)
			m.setStatus(fmt.Sprintf("error: %v", msg.err))
		}
		return m, nil

	case playlistsLoadedMsg:
		m.loadingPlaylists = false
		if msg.err == nil {
			m.state.Playlists = msg.playlists
			logf("loaded %d playlists", len(msg.playlists))
			// Extract accent colors from cached playlist covers.
			if m.state.Client != nil {
				for _, pl := range msg.playlists {
					if _, ok := m.playlistColors[pl.ID]; ok {
						continue // already have a color
					}
					coverID := resolvePlaylistCoverID(&pl)
					if coverID == "" {
						continue
					}
					if cached := m.state.Client.CachedArt(coverID, 1200); cached != "" {
						accent, _, _ := art.DominantColors(cached)
						if accent != "" {
							// Soften the playlist color so it's subtle.
							m.playlistColors[pl.ID] = softenColor(accent, "#cdd6f4", 0.5)
						}
					}
				}
			}
		} else {
			logf("load playlists error: %v", msg.err)
			m.setStatus(fmt.Sprintf("playlist error: %v", msg.err))
		}
		return m, nil

	case viewCoverLoadedMsg:
		if msg.path != "" {
			m.viewCoverArt = msg.path
			logf("viewCoverLoaded: path=%s", msg.path)
		} else {
			m.viewCoverArt = ""
		}
		return m, nil

	case artLoadedMsg:
		if msg.key == "playlist" && msg.path != "" {
			m.playlistCoverArt = msg.path
			logf("artLoadedMsg: playlist art updated path=%s", msg.path)
		} else if msg.key == "song" && msg.path != "" {
			m.currentSongArt = msg.path
			m.applyTheme(msg.path)
			logf("artLoadedMsg: song art updated path=%s", msg.path)
		} else {
			logf("artLoadedMsg: FAILED or empty key=%s path=%q", msg.key, msg.path)
		}
		return m, nil

	case positionMsg:
		// Position updates arrive very frequently from mpv. Don't change any
		// model state here — the progress bar reads position directly from
		// Player.Position() during render. Just re-listen for the next one.
		return m, m.listenPlayerMsgs()

	case trackEndMsg:
		m.trackLoading = false
		if msg.failed {
			// Track failed to play (network error, bad format, etc.).
			// Stop playback so the user sees what happened rather than silently skipping.
			m.state.Player.Stop()
			m.setStatus("track failed to load")
			m.syncAndSave()
		} else if sleepPresets[m.state.SleepIdx] == -1 {
			m.fireSleep()
			m.syncAndSave()
		} else {
			return m, tea.Batch(m.advanceTrack(true), m.listenPlayerMsgs())
		}
		return m, m.listenPlayerMsgs()
	}

	return m, nil
}

// View renders the entire TUI.
func (m *Model) View() string {
	if m.state.Zen {
		return m.zenView()
	}
	if m.phoneMode {
		view := m.phoneView()
		if m.modalOpen {
			view = m.renderModalOverlay(view)
		}
		if m.loadingView || m.loadingPlaylists {
			view = m.loadingOverlay(view)
		}
		return view
	}
	view := m.mainView()
	if m.modalOpen {
		view = m.renderModalOverlay(view)
	}
	if m.loadingView || m.loadingPlaylists {
		view = m.loadingOverlay(view)
	}
	return view
}

// loadingOverlay renders a centered loading message over the main view.
func (m *Model) loadingOverlay(bg string) string {
	label := "loading..."
	if m.loadingView && m.loadingPlaylists {
		label = "connecting..."
	}
	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Center, lipgloss.Center,
		dimStyle.Render(label),
	)
}

// applyTheme extracts dominant colors from a cover image and updates the
// UI styles to match. Called when a new track's cover art loads.
func (m *Model) applyTheme(path string) {
	if path == "" {
		return
	}
	accent, secondary, bg := art.DominantColors(path)
	if accent == "" {
		return
	}
	m.themeAccent = accent
	m.themeSecondary = secondary
	m.themeBg = bg

	// Soften the colors: blend 65% toward the base palette so they tint
	// the UI without being too intense.
	accentColor := lipgloss.Color(softenColor(accent, "#89b4fa", 0.65))
	secondaryColor := lipgloss.Color(softenColor(secondary, "#a6e3a1", 0.65))

	// Unfocused panel border: lighter/more transparent than the focused one.
	panelDimColor := lipgloss.Color(softenColor(accent, "#585b70", 0.75))

	// Update dynamic styles.
	panelStyle = panelStyle.BorderForeground(panelDimColor)
	panelFocusStyle = panelFocusStyle.BorderForeground(accentColor)
	blueStyle = blueStyle.Foreground(accentColor)
	greenStyle = greenStyle.Foreground(secondaryColor)
	mauveStyle = mauveStyle.Foreground(accentColor)
}

// softenColor blends `src` toward `base` by the given ratio (0 = all src,
// 1 = all base). Returns a "#rrggbb" hex string.
func softenColor(src, base string, ratio float64) string {
	sr, sg, sb := parseHex(src)
	br, bg2, bb := parseHex(base)
	r := clamp255(float64(sr)*(1-ratio) + float64(br)*ratio)
	g := clamp255(float64(sg)*(1-ratio) + float64(bg2)*ratio)
	b := clamp255(float64(sb)*(1-ratio) + float64(bb)*ratio)
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

func parseHex(hex string) (uint8, uint8, uint8) {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) < 6 {
		return 0, 0, 0
	}
	r := fromHex(hex[0])<<4 | fromHex(hex[1])
	g := fromHex(hex[2])<<4 | fromHex(hex[3])
	b := fromHex(hex[4])<<4 | fromHex(hex[5])
	return r, g, b
}

func fromHex(c byte) uint8 {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	}
	return 0
}

func clamp255(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// ── tick handler ──────────────────────────────────────────────────────

func (m *Model) handleTick() tea.Cmd {
	cmds := []tea.Cmd{tickEvery(tickInterval)}

	// Clear track loading flag once the player reports an active position.
	if m.trackLoading && m.state.Player.Active() {
		m.trackLoading = false
	}

	// Auto-clear status message after ~3 seconds (24 ticks at 8fps).
	if m.statusMsg != "" {
		m.statusTicks++
		if m.statusTicks > 24 {
			m.statusMsg = ""
			m.statusTicks = 0
		}
	}

	// Check sleep timer.
	if m.state.SleepDeadline != nil {
		if time.Now().After(*m.state.SleepDeadline) {
			m.fireSleep()
		}
	}

	// Auto-refresh every 3 minutes.
	if m.state.Tick%int64(3*time.Minute/tickInterval) == 0 && m.state.Client != nil {
		cmds = append(cmds, m.loadPlaylistsCmd())
		cmds = append(cmds, m.loadViewCmd(true))
	}

	return tea.Batch(cmds...)
}

// setStatus displays a transient message below the topbar.
func (m *Model) setStatus(msg string) {
	m.statusMsg = msg
	m.statusTicks = 0
	logf("status: %s", msg)
}

// ── command constructors ──────────────────────────────────────────────

func (m *Model) loadViewCmd(autoRefresh bool) tea.Cmd {
	m.loadingView = true
	return func() tea.Msg {
		songs, title, err := m.state.RefreshSongs()
		return songsLoadedMsg{songs: songs, title: title, err: err, autoRefresh: autoRefresh}
	}
}

func (m *Model) loadPlaylistsCmd() tea.Cmd {
	m.loadingPlaylists = true
	return func() tea.Msg {
		if m.state.Client == nil {
			return playlistsLoadedMsg{err: fmt.Errorf("no client")}
		}
		playlists, err := m.state.Client.GetPlaylists()
		return playlistsLoadedMsg{playlists: playlists, err: err}
	}
}

func (m *Model) loadCoverArtCmd(coverID, key string) tea.Cmd {
	return func() tea.Msg {
		if m.state.Client == nil {
			logf("[cover] loadCoverArtCmd: no client key=%s coverID=%s", key, coverID)
			return artLoadedMsg{}
		}
		if coverID == "" {
			logf("[cover] loadCoverArtCmd: empty coverID key=%s", key)
			return artLoadedMsg{}
		}
		logf("[cover] loadCoverArtCmd: fetching key=%s coverID=%s", key, coverID)
		path, err := m.state.Client.CoverArt(coverID, 1200)
		if err != nil {
			logf("[cover] loadCoverArtCmd: error key=%s coverID=%s err=%v", key, coverID, err)
			return artLoadedMsg{key: key}
		}
		logf("[cover] loadCoverArtCmd: success key=%s coverID=%s path=%s", key, coverID, path)
		return artLoadedMsg{path: path, key: key}
	}
}

// viewCoverLoadedMsg is sent when the view header cover has been loaded.
type viewCoverLoadedMsg struct {
	path string
}

// loadViewCoverCmd fetches cover art for the current view header.
func (m *Model) loadViewCoverCmd() tea.Cmd {
	return func() tea.Msg {
		if m.state.Client == nil {
			return viewCoverLoadedMsg{}
		}
		var coverID string
		if strings.HasPrefix(m.state.View, "pl:") {
			// Playlist view: use playlist cover.
			pid := m.state.View[3:]
			for _, pl := range m.state.Playlists {
				if pl.ID == pid {
					coverID = resolvePlaylistCoverID(&pl)
					break
				}
			}
		} else if len(m.state.Songs) > 0 {
			// Other views: use first song's cover.
			coverID = resolveSongCoverID(&m.state.Songs[0])
		}
		if coverID == "" {
			return viewCoverLoadedMsg{}
		}
		// Check cache first.
		if cached := m.state.Client.CachedArt(coverID, 1200); cached != "" {
			return viewCoverLoadedMsg{path: cached}
		}
		path, err := m.state.Client.CoverArt(coverID, 1200)
		if err != nil {
			return viewCoverLoadedMsg{}
		}
		return viewCoverLoadedMsg{path: path}
	}
}
