package app

// Mouse / touch handling.
// In phone mode every part of the layout is tappable (Termux maps touch to
// mouse clicks): the tab bar, the media controls, and the lists. On the
// desktop layout the wheel scrolls the focused panel.

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// handleMouseMsg processes mouse/touch events.
func (m *Model) handleMouseMsg(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.Action == tea.MouseActionPress && (msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown):
		if m.modalOpen || m.filtering {
			return m, nil
		}
		delta := -1
		if msg.Button == tea.MouseButtonWheelDown {
			delta = 1
		}
		m.moveHighlight(delta)
		return m, nil

	case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft:
		if m.modalOpen || m.filtering {
			return m, nil
		}
		if m.phoneMode {
			return m.phoneTap(msg.X, msg.Y)
		}
	}
	return m, nil
}

// phoneTap routes a tap (left click) on the phone layout.
//
// Layout (0-based rows):
//
//	0             topbar
//	1             tabs label    (+1 if a status line is showing)
//	2             tabs border
//	3..h-3        content
//	h-2           progress bar
//	h-1           media controls
func (m *Model) phoneTap(x, y int) (tea.Model, tea.Cmd) {
	statusLines := 0
	if m.statusMsg != "" {
		statusLines = 1
	}
	tabRow := 1 + statusLines
	if y == tabRow {
		if tab := m.phoneTabAt(x); tab >= 0 {
			m.setPhoneTab(tab)
		}
		return m, nil
	}

	contentH := max(1, m.height-5-statusLines)
	contentStart := tabRow + 2
	if y >= contentStart && y < contentStart+contentH {
		row := y - contentStart
		switch m.phoneTab {
		case phoneTabLibrary:
			return m.phoneLibraryTap(row, contentH)
		case phoneTabTracks:
			return m.phoneTracksTap(row, contentH)
		case phoneTabQueue:
			return m.phoneQueueTap(row, contentH)
		}
		return m, nil
	}

	// Bottom bar — last row is the media controls.
	if y == m.height-1 {
		cmd := m.phoneControlsTap(x)
		return m, cmd
	}
	return m, nil
}

// phoneTabAt returns the tab index under x, or -1.
func (m *Model) phoneTabAt(x int) int {
	labels := phoneTabLabels
	if m.width < 34 {
		labels = phoneTabLabelsShort
	}
	off := 0
	for i, lab := range labels {
		w := 2 + len(lab)
		if x >= off && x < off+w {
			return i
		}
		off += w
	}
	return -1
}

// phoneLibraryTap selects and activates a library row.
func (m *Model) phoneLibraryTap(row, contentH int) (tea.Model, tea.Cmd) {
	total := sidebarOptionCount(m.state)
	if total == 0 {
		return m, nil
	}
	start, _ := phoneVisibleWindow(m.sidebarHighlight, total, contentH)
	idx := start + row
	if idx < 0 || idx >= total {
		return m, nil
	}
	m.sidebarHighlight = idx
	cmd := m.selectSidebarItem()
	return m, cmd
}

// phoneTracksTap plays the tapped track (tap = play).
func (m *Model) phoneTracksTap(row, contentH int) (tea.Model, tea.Cmd) {
	songs := m.state.Songs
	if len(songs) == 0 {
		return m, nil
	}
	start, _ := phoneVisibleWindow(m.tracksHighlight, len(songs), max(1, contentH-1))
	idx := start + row - 1 // row 0 is the header
	if idx < 0 || idx >= len(songs) {
		return m, nil
	}
	m.tracksHighlight = idx
	cmd := m.playSelectedTrack()
	return m, cmd
}

// phoneQueueTap jumps the queue to the tapped track.
func (m *Model) phoneQueueTap(row, contentH int) (tea.Model, tea.Cmd) {
	songs := m.state.Queue.Songs
	if len(songs) == 0 {
		return m, nil
	}
	start, _ := phoneVisibleWindow(m.queueHighlight, len(songs), max(1, contentH-1))
	idx := start + row - 1 // row 0 is the header
	if idx < 0 || idx >= len(songs) {
		return m, nil
	}
	m.queueHighlight = idx
	cmd := m.jumpToQueueTrack()
	return m, cmd
}

// phoneControlsTap handles taps on the bottom media bar.
func (m *Model) phoneControlsTap(x int) tea.Cmd {
	switch phoneControlsZone(x, m.width, m.state.Player.Volume()) {
	case "prev":
		return m.actionPrevTrack()
	case "play":
		return m.actionPlayPause()
	case "next":
		return m.actionNextTrack()
	case "seek-5":
		m.seek(-5)
	case "seek+5":
		m.seek(5)
	case "mute":
		m.actionMute()
	}
	return nil
}

// phoneControlsZone maps an x coordinate on the media bar to its zone.
// Matches renderPhoneBottomBar: << ▶ >> -5s +5s | vol gauge %.
// The vol cluster ("vol" + gauge + pct) occupies the right edge; on terminals
// too narrow to fit it (width < 34) it is dropped from the render, so the
// +5s zone extends to the edge and there is no mute zone.
func phoneControlsZone(x, width, vol int) string {
	rightW := 3 + 1 + 5 + len(fmt.Sprintf(" %d%%", vol)) // "vol" + gap + gauge(5) + pct
	volStart := width - rightW
	if width < 34 {
		volStart = width
	}
	switch {
	case x >= 0 && x < 2:
		return "prev"
	case x >= 2 && x < 5:
		return "play"
	case x >= 5 && x < 7:
		return "next"
	case x >= 9 && x < 12:
		return "seek-5"
	case x >= 13 && x < volStart:
		return "seek+5"
	case x >= volStart && x < volStart+3:
		return "mute"
	default:
		return "none"
	}
}
