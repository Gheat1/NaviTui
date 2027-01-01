package app

// Key and action handlers for the navitui TUI.
// Processes keyboard input and translates it into state mutations.

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Gheat1/NaviTui/internal/anim"
	"github.com/Gheat1/NaviTui/internal/config"
	"github.com/Gheat1/NaviTui/internal/models"
)

// handleKeyMsg processes a key press and returns the new model state.
func (m *Model) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// If we're in filter mode, handle text input directly.
	if m.filtering {
		m.pendingG = false
		return m.handleFilterKey(msg)
	}

	// If a modal is open, handle modal-specific keys.
	if m.modalOpen {
		m.pendingG = false
		return m.handleModalKey(msg)
	}

	// Reset pending gg on any key except g itself.
	if msg.String() != "g" {
		m.pendingG = false
	}

	// Phone mode: digits jump straight to a tab.
	if m.phoneMode {
		switch msg.String() {
		case "1":
			m.setPhoneTab(phoneTabLibrary)
			return m, nil
		case "2":
			m.setPhoneTab(phoneTabTracks)
			return m, nil
		case "3":
			m.setPhoneTab(phoneTabQueue)
			return m, nil
		case "4":
			m.setPhoneTab(phoneTabNow)
			return m, nil
		}
	}

	var cmd tea.Cmd

	switch {
	case key.Matches(msg, m.keys.Quit):
		m.syncAndSave()
		m.state.Player.Close()
		return m, tea.Quit

	case key.Matches(msg, m.keys.Help):
		m.toggleHelp()

	case key.Matches(msg, m.keys.PlayPause):
		cmd = m.actionPlayPause()

	case key.Matches(msg, m.keys.NextTrack):
		cmd = m.actionNextTrack()

	case key.Matches(msg, m.keys.PrevTrack):
		cmd = m.actionPrevTrack()

	case key.Matches(msg, m.keys.Shuffle):
		m.actionToggleShuffle()

	case key.Matches(msg, m.keys.Repeat):
		m.actionCycleRepeat()

	case key.Matches(msg, m.keys.SeekBack):
		m.seek(-5)

	case key.Matches(msg, m.keys.SeekForward):
		m.seek(5)

	case key.Matches(msg, m.keys.SeekBackBig):
		m.seek(-30)

	case key.Matches(msg, m.keys.SeekForwardBig):
		m.seek(30)

	case key.Matches(msg, m.keys.VolumeDown):
		m.adjustVolume(-5)

	case key.Matches(msg, m.keys.VolumeUp):
		m.adjustVolume(5)

	case key.Matches(msg, m.keys.Mute):
		m.actionMute()

	case key.Matches(msg, m.keys.Speed):
		m.cycleSpeed()

	case key.Matches(msg, m.keys.SleepTimer):
		m.cycleSleep()

	case key.Matches(msg, m.keys.Enqueue):
		m.enqueue(false)

	case key.Matches(msg, m.keys.PlayNext):
		m.enqueue(true)

	case key.Matches(msg, m.keys.QueueRemove):
		m.queueRemove()

	case key.Matches(msg, m.keys.QueueClear):
		m.queueClear()

	case key.Matches(msg, m.keys.Zen):
		m.toggleZen()

	case key.Matches(msg, m.keys.PanelPrev):
		m.focusPrevPanel()

	case key.Matches(msg, m.keys.PanelNext):
		m.focusNextPanel()

	case key.Matches(msg, m.keys.Filter):
		m.filtering = true
		m.filter = ""

	case key.Matches(msg, m.keys.Enter):
		cmd = m.activateSelection()

	case key.Matches(msg, m.keys.Up):
		m.moveHighlight(-1)

	case key.Matches(msg, m.keys.Down):
		m.moveHighlight(1)

	case key.Matches(msg, m.keys.Escape):
		if m.state.Zen {
			m.toggleZen()
		} else if m.help.ShowAll {
			m.help.ShowAll = false
		}
		m.pendingG = false

	case key.Matches(msg, m.keys.GoBottom):
		m.goToBottom()
		m.pendingG = false

	case key.Matches(msg, m.keys.GoTop):
		if m.pendingG {
			m.goToTop()
			m.pendingG = false
		} else {
			m.pendingG = true
		}

	case key.Matches(msg, m.keys.Home):
		m.goToTop()
		m.pendingG = false

	case key.Matches(msg, m.keys.End):
		m.goToBottom()
		m.pendingG = false

	case key.Matches(msg, m.keys.ServerSwitch):
		m.openModal("server-switch")

	case key.Matches(msg, m.keys.AudioDevice):
		m.openModal("audio-device")

	case key.Matches(msg, m.keys.QueueMoveUp):
		m.queueMove(-1)

	case key.Matches(msg, m.keys.QueueMoveDown):
		m.queueMove(1)

	case key.Matches(msg, m.keys.QueueSave):
		m.queueSave()
	}

	return m, cmd
}

// handleModalKey processes key events while a modal is open.
func (m *Model) handleModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.modalMode {
	case "server-switch":
		return m.handleServerSwitchKey(msg)
	case "add-server":
		return m.handleServerFormKey(msg)
	case "delete-server":
		return m.handleDeleteConfirmKey(msg)
	default:
		// Equalizer, audio-device, and other info modals: any key closes.
		m.closeModal()
		return m, nil
	}
}

func (m *Model) handleServerSwitchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEscape:
		m.closeModal()
		return m, nil
	case tea.KeyUp:
		if m.modalCursor > 0 {
			m.modalCursor--
		}
		return m, nil
	case tea.KeyDown:
		if m.modalCursor < len(m.state.Cfg.Profiles)-1 {
			m.modalCursor++
		}
		return m, nil
	case tea.KeyEnter:
		if len(m.state.Cfg.Profiles) == 0 {
			m.modalError = "no servers configured"
			return m, nil
		}
		if m.modalCursor < len(m.state.Cfg.Profiles) {
			prof := &m.state.Cfg.Profiles[m.modalCursor]
			logf("switching profile: %s -> %s (%s)", m.state.ActiveProfile, prof.Name, prof.Server)
			// Save current playback state before switching.
			m.syncAndSave()
			m.state.SwitchToProfile(m.modalCursor)
			m.state.Cfg.ActiveProfile = prof.Name
			if err := m.state.Cfg.Save(); err != nil {
				logf("save config after switch: %v", err)
			}
			m.closeModal()
			m.state.Zen = false
			m.state.View = "all-songs"
			m.state.Songs = nil
			m.state.Playlists = nil
			m.state.Queue.Clear()
			m.state.Player.Stop()
			// Drop every cached visual so nothing from the old server lingers.
			m.playlistColors = make(map[string]string)
			m.playlistCoverArt = ""
			m.viewCoverArt = ""
			m.currentSongArt = ""
			m.sidebarHighlight = 0
			m.tracksHighlight = 0
			m.queueHighlight = 0
			if m.state.Client != nil {
				// Test the connection with a ping.
				if _, err := m.state.Client.Ping(); err != nil {
					logf("ping failed for %s: %v", prof.Name, err)
					m.setStatus(fmt.Sprintf("connection to %s failed: %v", prof.Name, err))
				} else {
					logf("ping ok for %s", prof.Name)
				}
				// Reload songs AND playlists so the focused panel shows the
				// new server's data immediately.
				return m, tea.Batch(m.loadViewCmd(false), m.loadPlaylistsCmd())
			}
		}
		return m, nil
	}

	// Non-navigation key handling for list actions.
	switch msg.String() {
	case "a":
		m.openModal("add-server")
		return m, nil
	case "d":
		if len(m.state.Cfg.Profiles) == 0 {
			m.modalError = "no servers to delete"
			return m, nil
		}
		m.modalSelect = m.modalCursor
		m.openModal("delete-server")
		return m, nil
	case "k":
		if m.modalCursor > 0 {
			m.modalCursor--
		}
		return m, nil
	case "j":
		if m.modalCursor < len(m.state.Cfg.Profiles)-1 {
			m.modalCursor++
		}
		return m, nil
	}

	return m, nil
}

func (m *Model) handleServerFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	toggleField := len(serverFormFields)

	switch msg.Type {
	case tea.KeyEscape:
		m.openModal("server-switch")
		return m, nil
	case tea.KeyTab, tea.KeyEnter:
		if m.modalInputIdx < toggleField {
			m.modalInputIdx++
		} else {
			return m.saveServerFromForm()
		}
		return m, nil
	case tea.KeyShiftTab:
		if m.modalInputIdx > 0 {
			m.modalInputIdx--
		}
		return m, nil
	case tea.KeyBackspace:
		if m.modalInputIdx < len(serverFormFields) && m.modalInputIdx < len(m.modalInputs) && len(m.modalInputs[m.modalInputIdx]) > 0 {
			s := m.modalInputs[m.modalInputIdx]
			m.modalInputs[m.modalInputIdx] = s[:len(s)-1]
		}
		return m, nil
	case tea.KeySpace:
		if m.modalInputIdx == toggleField {
			m.modalSkipVerify = !m.modalSkipVerify
		} else if m.modalInputIdx < len(m.modalInputs) {
			m.modalInputs[m.modalInputIdx] += " "
		}
		return m, nil
	default:
		if m.modalInputIdx >= toggleField {
			return m, nil
		}
		for _, r := range msg.Runes {
			if r >= 32 && r <= 126 {
				m.modalInputs[m.modalInputIdx] += string(r)
			}
		}
		return m, nil
	}
}

func (m *Model) saveServerFromForm() (tea.Model, tea.Cmd) {
	if len(m.modalInputs) < 4 {
		m.modalError = "fill in all fields"
		return m, nil
	}
	name := strings.TrimSpace(m.modalInputs[0])
	server := strings.TrimSpace(m.modalInputs[1])
	username := strings.TrimSpace(m.modalInputs[2])
	password := strings.TrimSpace(m.modalInputs[3])

	if name == "" || server == "" || username == "" {
		m.modalError = "Name, Server URL, and Username are required"
		return m, nil
	}

	// Check for duplicate name.
	for _, p := range m.state.Cfg.Profiles {
		if p.Name == name {
			m.modalError = "a profile with that name already exists"
			return m, nil
		}
	}

	// Generate token+salt from password, or use empty strings for token auth.
	var token, salt string
	if password != "" {
		salt, token = generateSaltToken(password)
	}

	prof := config.ServerProfile{
		Name:          name,
		Server:        server,
		Username:      username,
		Token:         token,
		Salt:          salt,
		TlsSkipVerify: m.modalSkipVerify,
	}
	m.state.Cfg.Profiles = append(m.state.Cfg.Profiles, prof)

	if err := m.state.Cfg.Save(); err != nil {
		m.modalError = fmt.Sprintf("save failed: %v", err)
		return m, nil
	}

	logf("added profile %q (server=%s user=%s)", name, server, username)

	m.openModal("server-switch")
	m.modalCursor = len(m.state.Cfg.Profiles) - 1
	return m, nil
}

func (m *Model) handleDeleteConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEscape, tea.KeyRunes:
		switch msg.String() {
		case "n":
			m.openModal("server-switch")
			return m, nil
		case "y":
			return m.confirmDeleteProfile()
		default:
			m.openModal("server-switch")
			return m, nil
		}
	case tea.KeyEnter:
		return m.confirmDeleteProfile()
	}
	return m, nil
}

func (m *Model) confirmDeleteProfile() (tea.Model, tea.Cmd) {
	if m.modalSelect < 0 || m.modalSelect >= len(m.state.Cfg.Profiles) {
		m.openModal("server-switch")
		return m, nil
	}

	deletedName := m.state.Cfg.Profiles[m.modalSelect].Name
	m.state.Cfg.Profiles = append(m.state.Cfg.Profiles[:m.modalSelect], m.state.Cfg.Profiles[m.modalSelect+1:]...)

	if err := m.state.Cfg.Save(); err != nil {
		m.modalError = fmt.Sprintf("save failed: %v", err)
		m.openModal("server-switch")
		return m, nil
	}

	// If the deleted profile was active, disconnect.
	if m.state.ActiveProfile == deletedName {
		m.state.Client = nil
		m.state.ActiveProfile = ""
		m.state.Songs = nil
		m.state.Queue.Clear()
		m.state.Player.Stop()
	}

	m.openModal("server-switch")
	if m.modalCursor >= len(m.state.Cfg.Profiles) && len(m.state.Cfg.Profiles) > 0 {
		m.modalCursor = len(m.state.Cfg.Profiles) - 1
	}
	return m, nil
}

// handleFilterKey processes input during filter mode.
func (m *Model) handleFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter:
		m.filtering = false
	case tea.KeyEscape:
		m.filtering = false
		m.filter = ""
	case tea.KeyBackspace:
		if len(m.filter) > 0 {
			m.filter = m.filter[:len(m.filter)-1]
		}
	case tea.KeyRunes:
		m.filter += string(msg.Runes)
	}
	return m, nil
}

// ── actions ───────────────────────────────────────────────────────────

func (m *Model) toggleHelp() {
	m.help.ShowAll = !m.help.ShowAll
}

func (m *Model) actionPlayPause() tea.Cmd {
	if m.state.Player.Active() {
		m.state.Player.TogglePause()
		m.syncAndSave()
		return nil
	} else if m.state.Queue.Current() != nil {
		m.state.ResumePosition = 0.0
		m.syncAndSave()
		return m.playCurrent(0)
	}
	return nil
}

func (m *Model) actionNextTrack() tea.Cmd {
	return m.advanceTrack(false)
}

func (m *Model) advanceTrack(natural bool) tea.Cmd {
	cmd := m.changeTrack(func() *models.Song {
		song := m.state.Queue.Advance(natural)
		if song != nil {
			m.queueHighlight = m.state.Queue.Index
		}
		return song
	})
	m.syncAndSave()
	return cmd
}

func (m *Model) actionPrevTrack() tea.Cmd {
	cmd := m.changeTrack(func() *models.Song {
		song := m.state.Queue.Prev()
		if song != nil {
			m.queueHighlight = m.state.Queue.Index
		}
		return song
	})
	m.syncAndSave()
	return cmd
}

func (m *Model) actionToggleShuffle() {
	m.state.Queue.ToggleShuffle()
	if m.state.ActivePanel == panelQueue {
		if current := m.state.Queue.Current(); current != nil {
			for i, s := range m.state.Queue.Songs {
				if s.ID == current.ID {
					m.queueHighlight = i
					break
				}
			}
		}
	}
	m.syncAndSave()
}

func (m *Model) actionCycleRepeat() {
	m.state.Queue.CycleRepeat()
	m.syncAndSave()
}

func (m *Model) seek(seconds int) {
	if m.state.Player.Active() {
		m.state.Player.Seek(float64(seconds))
	}
}

func (m *Model) adjustVolume(delta int) {
	current := m.state.Player.Volume()
	m.state.Player.SetVolume(current + delta)
}

func (m *Model) actionMute() {
	m.state.Player.ToggleMute()
}

func (m *Model) cycleSpeed() {
	current := m.state.Player.Speed()
	// Find closest step and advance.
	idx := 0
	closest := 100.0
	for i, step := range speedSteps {
		d := math.Abs(step - current)
		if d < closest {
			closest = d
			idx = i
		}
	}
	next := speedSteps[(idx+1)%len(speedSteps)]
	m.state.Player.SetSpeed(next)
}

func (m *Model) cycleSleep() {
	m.state.SleepIdx = (m.state.SleepIdx + 1) % len(sleepPresets)
	preset := sleepPresets[m.state.SleepIdx]
	if preset == 0 {
		m.state.SleepDeadline = nil
	} else if preset == -1 {
		m.state.SleepDeadline = nil // stop at end of track
	} else {
		t := time.Now().Add(time.Duration(preset) * time.Minute)
		m.state.SleepDeadline = &t
	}
}

func (m *Model) fireSleep() {
	m.state.SleepIdx = 0
	m.state.SleepDeadline = nil
	if m.state.Player.Active() && !m.state.Player.Paused() {
		m.state.Player.SetPaused(true)
	}
}

func (m *Model) enqueue(playNext bool) {
	if m.state.ActivePanel != panelTracks {
		return
	}
	idx := m.tracksHighlight
	if idx < 0 || idx >= len(m.state.Songs) {
		return
	}
	song := m.state.Songs[idx]
	if playNext {
		m.state.Queue.AddNext([]models.Song{song})
	} else {
		m.state.Queue.Add([]models.Song{song})
	}
	m.syncAndSave()
}

func (m *Model) queueRemove() {
	if m.state.ActivePanel != panelQueue {
		return
	}
	idx := m.queueHighlight
	if idx < 0 || idx >= len(m.state.Queue.Songs) {
		return
	}
	wasCurrent := idx == m.state.Queue.Index
	m.state.Queue.Remove(idx)
	if wasCurrent {
		m.playCurrent(0)
	}
	m.syncAndSave()
}

func (m *Model) queueClear() {
	m.state.Queue.Clear()
	m.state.Player.Stop()
	m.syncAndSave()
}

func (m *Model) toggleZen() {
	m.state.Zen = !m.state.Zen
}

func (m *Model) focusPrevPanel() {
	if m.phoneMode {
		m.setPhoneTab((m.phoneTab + phoneTabCount - 1) % phoneTabCount)
		return
	}
	m.state.ActivePanel = (m.state.ActivePanel + 2) % 3
}

func (m *Model) focusNextPanel() {
	if m.phoneMode {
		m.setPhoneTab((m.phoneTab + 1) % phoneTabCount)
		return
	}
	m.state.ActivePanel = (m.state.ActivePanel + 1) % 3
}

func (m *Model) moveHighlight(delta int) {
	switch m.state.ActivePanel {
	case panelSidebar:
		m.sidebarHighlight = clamp(m.sidebarHighlight+delta, 0, sidebarOptionCount(m.state)-1)
	case panelTracks:
		m.tracksHighlight = clamp(m.tracksHighlight+delta, 0, len(m.state.Songs)-1)
	case panelQueue:
		m.queueHighlight = clamp(m.queueHighlight+delta, 0, len(m.state.Queue.Songs)-1)
	}
}

func (m *Model) goToTop() {
	switch m.state.ActivePanel {
	case panelSidebar:
		m.sidebarHighlight = 0
	case panelTracks:
		m.tracksHighlight = 0
	case panelQueue:
		m.queueHighlight = 0
	}
}

func (m *Model) goToBottom() {
	switch m.state.ActivePanel {
	case panelSidebar:
		m.sidebarHighlight = sidebarOptionCount(m.state) - 1
	case panelTracks:
		m.tracksHighlight = len(m.state.Songs) - 1
	case panelQueue:
		m.queueHighlight = len(m.state.Queue.Songs) - 1
	}
}

func (m *Model) activateSelection() tea.Cmd {
	if m.phoneMode && m.phoneTab == phoneTabNow {
		return nil // no list to activate on the Now tab
	}
	switch m.state.ActivePanel {
	case panelSidebar:
		return m.selectSidebarItem()
	case panelTracks:
		return m.playSelectedTrack()
	case panelQueue:
		return m.jumpToQueueTrack()
	}
	return nil
}

func (m *Model) selectSidebarItem() tea.Cmd {
	idx := m.sidebarHighlight
	totalViews := len(views)
	if idx < totalViews {
		m.state.View = views[idx].id
		m.playlistCoverArt = ""
		m.viewCoverArt = ""
		if views[idx].id == "shuffle-all" {
			m.state.ShuffleEverything()
			return nil
		}
		m.state.ActivePanel = panelTracks
		if m.phoneMode {
			m.setPhoneTab(phoneTabTracks)
		}
		logf("selectSidebarItem view=%s playlistCoverArt cleared", views[idx].id)
		return m.loadViewCmd(false)
	}
	plIdx := idx - totalViews
	if plIdx < len(m.state.Playlists) {
		pl := m.state.Playlists[plIdx]
		m.state.View = "pl:" + pl.ID
		m.state.ActivePanel = panelTracks
		if m.phoneMode {
			m.setPhoneTab(phoneTabTracks)
		}
		m.playlistCoverArt = ""
		m.viewCoverArt = ""
		m.state.ActivePanel = panelTracks
		coverID := resolvePlaylistCoverID(&pl)
		logf("[cover] selectSidebarItem playlist=%s coverID=%s", pl.Name, coverID)
		m.tryCachedCover(coverID, "playlist")
		return tea.Batch(m.loadViewCmd(false), m.loadCoverArtCmd(coverID, "playlist"))
	}
	return nil
}

func (m *Model) playSelectedTrack() tea.Cmd {
	idx := m.tracksHighlight
	if idx >= 0 && idx < len(m.state.Songs) {
		m.state.Queue.SetSongs(m.state.Songs, idx)
		m.queueHighlight = m.state.Queue.Index
		m.state.ActivePanel = panelQueue
		if m.phoneMode {
			m.setPhoneTab(phoneTabNow)
		}
		m.syncAndSave()
		return m.playCurrent(0)
	}
	return nil
}

func (m *Model) jumpToQueueTrack() tea.Cmd {
	idx := m.queueHighlight
	if idx >= 0 && idx < len(m.state.Queue.Songs) {
		cmd := m.changeTrack(func() *models.Song {
			m.queueHighlight = idx
			return m.state.Queue.Jump(idx)
		})
		m.syncAndSave()
		return cmd
	}
	return nil
}

// ── playback ──────────────────────────────────────────────────────────

func (m *Model) changeTrack(pick func() *models.Song) tea.Cmd {
	song := pick()
	if song != nil {
		return m.playCurrent(0)
	}
	return nil
}

func (m *Model) playCurrent(resumeAt float64) tea.Cmd {
	song := m.state.Queue.Current()
	if song == nil {
		m.state.Player.Stop()
		return nil
	}
	source := m.state.PlayStreamSource(song)
	if source == "" {
		// Try up to len(songs) tracks forward, but save/restore index
		// so we don't permanently skip tracks if nothing is playable.
		savedIdx := m.state.Queue.Index
		for i := 0; i < len(m.state.Queue.Songs); i++ {
			next := m.state.Queue.Advance(false)
			if next == nil {
				break
			}
			source = m.state.PlayStreamSource(next)
			if source != "" {
				song = next
				break
			}
		}
		if source == "" {
			// Nothing playable found — restore original position and stop.
			m.state.Queue.Index = savedIdx
			m.state.Player.Stop()
			return nil
		}
	}
	m.state.Player.Play(source, resumeAt)
	m.state.Scrobbled = false
	m.trackLoading = true

	coverID := resolveSongCoverID(song)
	if coverID != "" {
		logf("[cover] playCurrent loading coverID=%s song=%s", coverID, song.Title)
		m.tryCachedCover(coverID, "song")
		return m.loadCoverArtCmd(coverID, "song")
	}
	logf("[cover] playCurrent no cover ID for song id=%s title=%s", song.ID, song.Title)
	return nil
}

func (m *Model) queueMove(delta int) {
	if m.state.ActivePanel != panelQueue {
		return
	}
	if m.state.Queue.Move(m.queueHighlight, delta) != nil {
		m.queueHighlight += delta
	}
}

func (m *Model) queueSave() {
	// Save current queue as a playlist (not yet implemented).
}

// ── rendering helpers ─────────────────────────────────────────────────

func clamp(val, lo, hi int) int {
	if val < lo {
		return lo
	}
	if val > hi {
		return hi
	}
	return val
}

func sidebarOptionCount(s *State) int {
	return len(views) + len(s.Playlists)
}

// ── main render ───────────────────────────────────────────────────────

func (m *Model) mainView() string {
	if m.width == 0 || m.height == 0 {
		return "loading..."
	}

	var b strings.Builder

	// Top bar: logo + status.
	b.WriteString(m.renderTopbar())
	b.WriteString("\n")

	// Transient status message.
	if m.statusMsg != "" {
		b.WriteString(peachStyle.Render("  " + m.statusMsg))
		b.WriteString("\n")
	}

	// Main area: sidebar | tracks | queue+cover.
	helpLines := 1
	if m.help.ShowAll {
		helpLines = 12
	}
	statusLines := 0
	if m.statusMsg != "" {
		statusLines = 1
	}
	// Panels render mainHeight+2 rows (lipgloss Height excludes borders), so
	// reserve 5 rows total: topbar + status + nowplaying + help.
	mainHeight := m.height - 5 - helpLines - statusLines
	sidebarW := 26
	sideW := 42
	tracksW := m.width - sidebarW - sideW - 6

	b.WriteString(lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.renderSidebar(sidebarW, mainHeight),
		m.renderTracksPanel(tracksW, mainHeight),
		m.renderSidePanel(sideW, mainHeight),
	))
	b.WriteString("\n")

	// Now playing bar.
	b.WriteString(m.renderNowPlaying(m.width))
	b.WriteString("\n")

	// Help bar (short or full).
	b.WriteString(m.help.View(m.keys))
	b.WriteString("\n")

	return b.String()
}

func (m *Model) renderTopbar() string {
	note := "♫"
	shimmer := "NaviTui"

	// Right side server info with whiter grey.
	style := lipgloss.NewStyle().Foreground(colorWhite)
	helperStyle := lipgloss.NewStyle().Foreground(colorFaint)
	var status string
	if m.state.Client != nil {
		host := strings.TrimPrefix(m.state.Client.Server, "https://")
		profile := m.state.ActiveProfile
		if profile == "" {
			profile = "default"
		}
		status = style.Render(fmt.Sprintf("⚡%s  %s@%s", profile, m.state.Client.Username, host))
	} else if len(m.state.Cfg.Profiles) > 0 {
		status = helperStyle.Render("press ^g to switch server")
	} else {
		status = helperStyle.Render("no server  —  press ^g to add one")
	}

	return lipgloss.JoinHorizontal(
		lipgloss.Center,
		mauveStyle.Render(note+" "),
		boldStyle.Render(shimmer),
		lipgloss.NewStyle().Width(m.width-20).Align(lipgloss.Right).Render(status),
	)
}

func (m *Model) renderSidebar(width, height int) string {
	style := panelStyle.Width(width).Height(height)
	if m.state.ActivePanel == panelSidebar {
		style = panelFocusStyle.Width(width).Height(height)
	}

	maxText := width - 4

	var content strings.Builder
	for i, v := range views {
		prefix := "  "
		if m.sidebarHighlight == i && m.state.ActivePanel == panelSidebar {
			prefix = blueStyle.Render("▸ ")
		}
		content.WriteString(prefix + truncateStr(v.label, maxText-2) + "\n")
	}
	if len(m.state.Playlists) > 0 {
		content.WriteString(faintStyle.Render("  ────────────") + "\n")
	}
	for i, pl := range m.state.Playlists {
		idx := len(views) + i
		prefix := "  "
		if m.sidebarHighlight == idx && m.state.ActivePanel == panelSidebar {
			prefix = blueStyle.Render("▸ ")
		}
		icon := faintStyle.Render("≡ ")
		nameStyle := boldStyle
		if color, ok := m.playlistColors[pl.ID]; ok {
			nameStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(color))
		}
		content.WriteString(prefix + icon + nameStyle.Render(truncateStr(pl.Name, maxText-4)) + "\n")
	}

	title := faintStyle.Render(" library ")

	return style.Render(title + "\n" + content.String())
}

func (m *Model) renderTracksPanel(width, height int) string {
	style := panelStyle.Width(width).Height(height)
	if m.state.ActivePanel == panelTracks {
		style = panelFocusStyle.Width(width).Height(height)
	}

	title := m.state.TracksTitle()
	if m.loadingView {
		title = "refreshing..."
	}

	subtitle := fmt.Sprintf("%d tracks", len(m.state.Songs))

	// Header lines: title+subtitle + optional cover + optional filter.
	headerLines := 1
	var coverBlock string
	if strings.HasPrefix(m.state.View, "pl:") && m.viewCoverArt != "" {
		// Increase cover width to get ~4 more lines of height (aspect ratio preserved).
		coverMaxW := min(50, width-4)
		if thumb := m.renderCoverFit(m.viewCoverArt, coverMaxW); thumb != "" {
			// Add 2 lines of padding on top and bottom.
			padded := "\n\n" + thumb + "\n\n"
			coverBlock = padded
			headerLines += strings.Count(padded, "\n")
		}
	}
	if m.filtering {
		headerLines++
	}

	var content strings.Builder
	content.WriteString(boldStyle.Render(title) + faintStyle.Render("  ·  "+subtitle) + "\n")
	if coverBlock != "" {
		// Indent the playlist cover 4 spaces to the right.
		lines := strings.Split(strings.TrimRight(coverBlock, "\n"), "\n")
		var padded strings.Builder
		for _, line := range lines {
			padded.WriteString("    " + line + "\n")
		}
		content.WriteString(padded.String())
	}
	if m.filtering {
		content.WriteString(faintStyle.Render("filter: "+m.filter) + "\n")
	}

	// Viewport scrolling: only render visible window around highlight.
	visible := max(1, height-headerLines-1)
	half := visible / 2
	start := max(0, m.tracksHighlight-half)
	end := min(len(m.state.Songs), start+visible)
	if end-start < visible {
		start = max(0, end-visible)
	}

	for i := start; i < end; i++ {
		song := m.state.Songs[i]
		num := fmt.Sprintf("%3d ", i+1)
		lineStyle := subStyle
		numStyle := faintStyle
		if m.tracksHighlight == i && m.state.ActivePanel == panelTracks {
			num = blueStyle.Render(fmt.Sprintf("%3d ", i+1))
			numStyle = blueStyle
		}
		if cur := m.state.Queue.Current(); cur != nil && cur.ID == song.ID {
			num = greenStyle.Render(" ♪ ")
			if m.themeAccent != "" {
				lineStyle = boldStyle.Foreground(lipgloss.Color(m.themeAccent))
			} else {
				lineStyle = boldStyle.Foreground(colorBlue)
			}
			numStyle = greenStyle
		}

		dur := anim.FmtTime(float64(song.Duration))
		avail := width - 5
		durLen := len(dur)
		textAvail := avail - durLen - 1

		title := song.Title
		artist := song.Artist
		totalLen := len([]rune(title)) + len([]rune(artist)) + 3
		if totalLen > textAvail {
			artistMax := max(3, textAvail/3)
			titleMax := max(4, textAvail-len([]rune(artist))-3)
			if len([]rune(artist)) > artistMax {
				artist = truncateStr(artist, artistMax)
			}
			if len([]rune(title)) > titleMax {
				title = truncateStr(title, titleMax)
			}
		}

		content.WriteString(fmt.Sprintf("%s%s%s  %s\n",
			numStyle.Render(num),
			lineStyle.Render(title),
			dimStyle.Render(" — "+artist),
			faintStyle.Render(dur)))
	}

	return style.Render(content.String())
}

func (m *Model) renderSidePanel(width, height int) string {
	coverH := max(8, height*35/100)
	queueH := height - coverH - 1

	coverW := width - 4 // border(2) + padding(2)
	coverContent := ""

	if cur := m.state.Queue.Current(); cur != nil && m.currentSongArt != "" {
		if img := m.renderCoverBox(m.currentSongArt, coverW, coverH); img != "" {
			coverContent = img
		} else {
			coverContent = boldStyle.Render(cur.Title) + "\n" + dimStyle.Render(cur.Artist)
		}
	} else if cur := m.state.Queue.Current(); cur != nil {
		coverContent = boldStyle.Render(cur.Title) + "\n" + dimStyle.Render(cur.Artist)
	} else {
		coverContent = "♪\n\n" + faintStyle.Render("no cover")
	}

	lines := strings.Count(coverContent, "\n")
	for i := lines; i < coverH; i++ {
		coverContent += "\n"
	}

	coverStyle := lipgloss.NewStyle().
		Width(width).
		Height(coverH).
		Align(lipgloss.Center).
		AlignVertical(lipgloss.Center)
	coverContent = coverStyle.Render(coverContent)

	return lipgloss.JoinVertical(lipgloss.Top,
		coverContent,
		m.renderQueuePanel(width, queueH),
	)
}

func (m *Model) renderQueuePanel(width, height int) string {
	style := panelStyle.Width(width).Height(height)
	if m.state.ActivePanel == panelQueue {
		style = panelFocusStyle.Width(width).Height(height)
	}

	var content strings.Builder

	// Viewport scrolling: only render visible window around highlight.
	visible := max(1, height-3)
	half := visible / 2
	start := max(0, m.queueHighlight-half)
	end := min(len(m.state.Queue.Songs), start+visible)
	if end-start < visible {
		start = max(0, end-visible)
	}

	for i := start; i < end; i++ {
		song := m.state.Queue.Songs[i]
		num := faintStyle.Render(fmt.Sprintf("%2d ", i+1))
		lineStyle := subStyle
		if m.queueHighlight == i && m.state.ActivePanel == panelQueue {
			num = blueStyle.Render(fmt.Sprintf("%2d ", i+1))
			lineStyle = blueStyle
		}
		if i == m.state.Queue.Index {
			num = greenStyle.Render(" ♪ ")
			if m.themeAccent != "" {
				lineStyle = boldStyle.Foreground(lipgloss.Color(m.themeAccent))
			} else {
				lineStyle = boldStyle.Foreground(colorBlue)
			}
		}

		title := song.Title
		artist := song.Artist
		avail := width - 6
		totalLen := len([]rune(title)) + len([]rune(artist)) + 2
		if totalLen > avail {
			artistMax := max(3, avail/3)
			titleMax := max(4, avail-len([]rune(artist))-2)
			if len([]rune(artist)) > artistMax {
				artist = truncateStr(artist, artistMax)
			}
			if len([]rune(title)) > titleMax {
				title = truncateStr(title, titleMax)
			}
		}

		content.WriteString(fmt.Sprintf("%s%s %s\n",
			num,
			lineStyle.Render(title),
			dimStyle.Render(artist)))
	}

	// Subtitle: upcoming count + total time.
	var upcoming []models.Song
	if m.state.Queue.Index >= 0 && m.state.Queue.Index+1 <= len(m.state.Queue.Songs) {
		upcoming = m.state.Queue.Songs[m.state.Queue.Index+1:]
	}
	totalSecs := 0
	for _, s := range upcoming {
		totalSecs += s.Duration
	}
	subtitle := faintStyle.Render(fmt.Sprintf("%d up next · %s",
		len(upcoming), anim.FmtTime(float64(totalSecs))))

	return style.Render(subtitle + "\n" + content.String())
}

func (m *Model) renderNowPlaying(width int) string {
	song := m.state.Queue.Current()
	if song == nil {
		return faintStyle.Render("nothing playing  ·  press enter on a track")
	}

	pos := 0.0
	dur := float64(song.Duration)
	if m.state.Player.Active() {
		pos = m.state.Player.Position()
		if d := m.state.Player.Duration(); d > 0 {
			dur = d
		}
	}

	body := fmt.Sprintf("%s — %s · %s", song.Title, song.Artist, song.Album)

	frac := 0.0
	if dur > 0 {
		frac = pos / dur
	}

	// Theme colors for bars, falling back to defaults.
	barFill := blueStyle
	barEmpty := faintStyle
	if m.themeAccent != "" {
		barFill = lipgloss.NewStyle().Foreground(lipgloss.Color(m.themeAccent))
	}

	timeStr := faintStyle.Render(fmt.Sprintf(" %s / %s", anim.FmtTime(pos), anim.FmtTime(dur)))
	barW := width - 23 // room for time + volume gauge + separators
	if barW < 4 {
		barW = 4
	}

	// Build a simple text progress bar with theme colors.
	filled := clamp(int(frac*float64(barW)), 0, barW)
	empty := barW - filled
	bar := barFill.Render(strings.Repeat("█", filled)) + barEmpty.Render(strings.Repeat("░", empty))

	// Volume bar — simple text gauge with theme colors. Volume can exceed
	// 100% (mpv allows up to 130), so clamp the gauge to its width.
	const volW = 5
	vol := m.state.Player.Volume()
	volFilled := clamp(vol*volW/100, 0, volW)
	volEmpty := volW - volFilled
	volBar := barFill.Render(strings.Repeat("▮", volFilled)) + barEmpty.Render(strings.Repeat("▯", volEmpty))

	return boldStyle.Render(truncateStr(body, width-20)) + "\n" + bar + " " + timeStr + " " + volBar + faintStyle.Render(fmt.Sprintf(" %d%%", vol))
}

func (m *Model) zenView() string {
	song := m.state.Queue.Current()
	if song == nil {
		return lipgloss.Place(m.width, m.height,
			lipgloss.Center, lipgloss.Center,
			faintStyle.Render("nothing playing"),
		)
	}

	frac := 0.0
	if m.state.Player.Active() && song.Duration > 0 {
		pos := m.state.Player.Position()
		dur := float64(song.Duration)
		if d := m.state.Player.Duration(); d > 0 {
			dur = d
		}
		if dur > 0 {
			frac = pos / dur
		}
	}
	// Use static pulse value to avoid flashing
	pulse := 0.5
	fillColor := "#89b4fa"
	headColor := "#b4befe"
	faintColor := "#585b70"
	if m.themeAccent != "" {
		fillColor = m.themeAccent
		headColor = m.themeSecondary
	}
	bar := anim.SmoothBar(frac, max(4, m.width-30), pulse, fillColor, headColor, faintColor)

	// Cover art for zen mode — almost double the old 32×16 size.
	// Reserve 8 lines for info + progress + padding so cover never overflows.
	coverW := min(56, m.width-6)
	coverH := min(30, m.height-8)
	coverBlock := ""
	if m.currentSongArt != "" {
		coverBlock = m.renderCoverBox(m.currentSongArt, coverW, coverH)
	}
	if coverBlock == "" {
		coverBlock = "♪"
	}

	info := fmt.Sprintf("%s\n%s\n%s",
		boldStyle.Render(song.Title),
		subStyle.Render(song.Artist),
		dimStyle.Render(song.Album),
	)
	progress := fmt.Sprintf("%s %s %s",
		faintStyle.Render(anim.FmtTime(0)),
		bar,
		faintStyle.Render(anim.FmtTime(float64(song.Duration))),
	)

	return lipgloss.Place(m.width, m.height,
		lipgloss.Center, lipgloss.Center,
		lipgloss.JoinVertical(lipgloss.Center,
			coverBlock,
			"\n",
			info,
			"\n",
			progress,
		),
	)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func truncateStr(s string, maxWidth int) string {
	runes := []rune(s)
	if len(runes) <= maxWidth {
		return s
	}
	if maxWidth <= 1 {
		return string(runes[:maxWidth])
	}
	return string(runes[:maxWidth-1]) + "…"
}

// syncAndSave pushes UI highlights into state and persists.
func (m *Model) syncAndSave() {
	m.state.SidebarHighlight = m.sidebarHighlight
	m.state.TracksHighlight = m.tracksHighlight
	m.state.QueueHighlight = m.queueHighlight
	m.state.SavePlaybackState()
}
