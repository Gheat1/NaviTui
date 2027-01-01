package app

// Phone / small-screen UI.
//
// When the terminal is too narrow for the 3-panel desktop layout
// (sidebar | tracks | side panel), navitui switches to a tabbed, single-panel
// "phone" UI that works in Termux on a phone: one view at a time, a compact
// tab bar, and a touch-friendly bottom media bar. Mouse clicks are supported
// so it can also be driven by Termux's touch-to-click.
//
// Everything here is additive: the desktop layout is untouched, and phone
// mode only activates when the terminal width is below phoneBreakpoint.

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/Gheat1/NaviTui/internal/anim"
	"github.com/Gheat1/NaviTui/internal/models"
)

// phoneBreakpoint: below this width we render the phone layout.
const phoneBreakpoint = 120

// Phone tabs.
const (
	phoneTabLibrary = 0
	phoneTabTracks  = 1
	phoneTabQueue   = 2
	phoneTabNow     = 3
	phoneTabCount   = 4
)

var phoneTabLabels = []string{"Library", "Tracks", "Queue", "Now"}
var phoneTabLabelsShort = []string{"Lib", "Trk", "Que", "Now"}

// setPhoneTab switches the active phone tab and maps it to a desktop panel so
// the existing navigation/selection handlers keep working unchanged.
func (m *Model) setPhoneTab(tab int) {
	m.phoneTab = tab
	switch tab {
	case phoneTabLibrary:
		m.state.ActivePanel = panelSidebar
	case phoneTabTracks:
		m.state.ActivePanel = panelTracks
	default: // queue and now
		m.state.ActivePanel = panelQueue
	}
}

// phoneView renders the whole phone layout.
func (m *Model) phoneView() string {
	if m.width == 0 || m.height == 0 {
		return "loading..."
	}

	// Advance the visualizer while the Now tab is visible.
	lvl := m.state.Player.Level()
	m.viz.Tick(&lvl)

	var b strings.Builder

	b.WriteString(m.renderPhoneTopbar())
	b.WriteString("\n")

	if m.statusMsg != "" {
		b.WriteString(peachStyle.Render("  "+m.statusMsg))
		b.WriteString("\n")
	}

	b.WriteString(m.renderPhoneTabs())
	b.WriteString("\n")

	// Topbar (1) + tabs (2: label row + bottom border) + bottom bar (2).
	contentH := m.height - 5
	if m.statusMsg != "" {
		contentH--
	}
	contentH = max(1, contentH)

	var content string
	switch m.phoneTab {
	case phoneTabLibrary:
		content = m.renderPhoneLibrary(contentH)
	case phoneTabTracks:
		content = m.renderPhoneTracks(contentH)
	case phoneTabQueue:
		content = m.renderPhoneQueue(contentH)
	default:
		content = m.renderPhoneNow(contentH)
	}
	b.WriteString(strings.TrimRight(content, "\n"))
	b.WriteString("\n")

	b.WriteString(m.renderPhoneBottomBar())

	return b.String()
}

// renderPhoneTopbar shows a compact title + active profile.
func (m *Model) renderPhoneTopbar() string {
	left := mauveStyle.Render("♫ ") + boldStyle.Render("NaviTui")
	right := dimStyle.Render(m.state.ActiveProfile)
	if m.state.ActiveProfile == "" {
		right = faintStyle.Render("no server")
	}
	rest := max(1, m.width-lipgloss.Width(left)-1)
	return lipgloss.JoinHorizontal(lipgloss.Top,
		left,
		lipgloss.NewStyle().Width(rest).Align(lipgloss.Right).Render(right),
	)
}

// renderPhoneTabs draws the tab bar. Short labels are used when it's tight.
func (m *Model) renderPhoneTabs() string {
	labels := phoneTabLabels
	if m.width < 34 {
		labels = phoneTabLabelsShort
	}
	var segs []string
	for i, lab := range labels {
		cell := " " + lab + " "
		if i == m.phoneTab {
			segs = append(segs, blueStyle.Render(cell))
		} else {
			segs = append(segs, dimStyle.Render(cell))
		}
	}
	bar := lipgloss.JoinHorizontal(lipgloss.Top, segs...)
	return lipgloss.NewStyle().Width(m.width).
		Border(lipgloss.NormalBorder(), false, false, true, false).
		BorderForeground(colorFaint).
		Render(bar)
}

// renderPhoneLibrary shows the library views + playlists as a scrollable list.
func (m *Model) renderPhoneLibrary(h int) string {
	total := sidebarOptionCount(m.state)
	if total == 0 {
		return faintStyle.Render("  empty library")
	}
	start, end := phoneVisibleWindow(m.sidebarHighlight, total, h)

	var b strings.Builder
	for i := start; i < end; i++ {
		row := m.phoneLibraryLabel(i)
		if i == m.sidebarHighlight {
			b.WriteString(greenStyle.Render("▸ "+row))
		} else {
			b.WriteString("  " + row)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// phoneLibraryLabel returns the display text for sidebar option i.
func (m *Model) phoneLibraryLabel(i int) string {
	nv := len(views)
	if i < nv {
		return truncate(views[i].label, m.width-4)
	}
	plIdx := i - nv
	if plIdx < len(m.state.Playlists) {
		pl := m.state.Playlists[plIdx]
		if c, ok := m.playlistColors[pl.ID]; ok {
			return lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render(truncate(pl.Name, m.width-4))
		}
		return truncate(pl.Name, m.width-4)
	}
	return ""
}

// renderPhoneTracks shows the current tracks list.
func (m *Model) renderPhoneTracks(h int) string {
	songs := m.state.Songs
	if len(songs) == 0 {
		return faintStyle.Render("  no tracks — connect a server (^g)")
	}
	title := m.state.TracksTitle()
	var b strings.Builder
	b.WriteString(boldStyle.Render(title) + faintStyle.Render(fmt.Sprintf("  ·  %d", len(songs))) + "\n")

	start, end := phoneVisibleWindow(m.tracksHighlight, len(songs), max(1, h-1))

	for i := start; i < end; i++ {
		song := &songs[i]
		dur := anim.FmtTime(float64(song.Duration))
		prefixText := fmt.Sprintf("%2d ", i+1)
		bodyMax := m.width - lipgloss.Width(prefixText) - 1 - lipgloss.Width(dur)
		body := phoneTrackBody(song.Title, song.Artist, bodyMax)
		line := fmt.Sprintf("%s%s %s", prefixText, body, dur)
		switch {
		case i == m.tracksHighlight:
			line = blueStyle.Render(line)
		case m.state.Queue.Current() != nil && m.state.Queue.Current().ID == song.ID:
			line = greenStyle.Render("♪ " + truncate(body, m.width-3) + " " + dur)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// renderPhoneQueue shows the play queue as a scrollable list.
func (m *Model) renderPhoneQueue(h int) string {
	songs := m.state.Queue.Songs
	if len(songs) == 0 {
		return faintStyle.Render("  queue is empty")
	}
	var b strings.Builder
	b.WriteString(faintStyle.Render(" queue") + "\n")

	start, end := phoneVisibleWindow(m.queueHighlight, len(songs), max(1, h-1))

	for i := start; i < end; i++ {
		song := &songs[i]
		prefix := "  "
		if i == m.state.Queue.Index {
			prefix = "♪ "
		}
		body := song.Title
		if song.Artist != "" && song.Artist != song.Title {
			body += " — " + song.Artist
		}
		line := prefix + truncate(body, m.width-lipgloss.Width(prefix))
		if i == m.queueHighlight {
			line = blueStyle.Render(line)
		}
		if i == m.state.Queue.Index {
			line = greenStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// phoneProgress returns the current position and duration for the given song.
func (m *Model) phoneProgress(song *models.Song) (pos, dur float64) {
	dur = float64(song.Duration)
	if m.state.Player.Active() {
		pos = m.state.Player.Position()
		if d := m.state.Player.Duration(); d > 0 {
			dur = d
		}
	}
	return
}

// renderPhoneNow is the "Now Playing" tab — the closest thing to a real
// phone lock-screen for the current track.
func (m *Model) renderPhoneNow(h int) string {
	song := m.state.Queue.Current()
	if song == nil {
		return lipgloss.Place(max(1, m.width), max(1, h),
			lipgloss.Center, lipgloss.Center,
			dimStyle.Render("♪ nothing playing"),
		)
	}

	// Cover art — keep it roughly square and centered.
	coverW := min(24, m.width-2)
	coverMaxH := max(4, h-8)
	img := ""
	if m.currentSongArt != "" {
		coverLines := strings.Split(m.renderCoverFit(m.currentSongArt, coverW), "\n")
		if len(coverLines) > coverMaxH {
			coverLines = coverLines[:coverMaxH]
		}
		img = strings.Join(coverLines, "\n")
	}
	if img == "" {
		img = greenStyle.Render("♪")
	}

	title := boldStyle.Render(truncate(song.Title, m.width-2))
	artist := subStyle.Render(truncate(song.Artist, m.width-2))
	album := dimStyle.Render(truncate(song.Album, m.width-2))

	// Progress bar.
	pos, dur := m.phoneProgress(song)
	frac := 0.0
	if dur > 0 {
		frac = pos / dur
	}
	fillC := "#89b4fa"
	headC := "#b4befe"
	faintC := "#585b70"
	if m.themeAccent != "" {
		fillC = m.themeAccent
		headC = m.themeSecondary
	}
	pulse := 0.5
	if m.state.Player.Active() {
		pulse = 0.5 + 0.5*math.Sin(float64(m.state.Tick)/3.0)
	}
	timeL := anim.FmtTime(pos)
	timeR := anim.FmtTime(dur)
	barW := max(4, m.width-lipgloss.Width(timeL)-lipgloss.Width(timeR)-2)
	bar := anim.SmoothBar(frac, barW, pulse, fillC, headC, faintC)
	progress := lipgloss.JoinHorizontal(lipgloss.Top,
		faintStyle.Render(timeL),
		" "+bar+" ",
		faintStyle.Render(timeR),
	)

	// Volume row.
	vol := m.state.Player.Volume()
	volGauge := anim.MiniGauge(float64(vol)/100.0, 6, fillC, faintC)
	volLine := lipgloss.JoinHorizontal(lipgloss.Top,
		dimStyle.Render("vol"),
		" "+volGauge,
		dimStyle.Render(fmt.Sprintf(" %d%%", vol)),
	)

	return lipgloss.Place(max(1, m.width), max(1, h),
		lipgloss.Center, lipgloss.Center,
		lipgloss.JoinVertical(lipgloss.Center,
			img,
			"\n",
			title,
			artist,
			album,
			"\n",
			progress,
			"\n",
			volLine,
		),
	)
}

// renderPhoneBottomBar draws the progress line and the media control bar.
func (m *Model) renderPhoneBottomBar() string {
	song := m.state.Queue.Current()

	// Line 1 — progress + time.
	pos, dur := 0.0, 0.0
	frac := 0.0
	if song != nil {
		pos, dur = m.phoneProgress(song)
		if dur > 0 {
			frac = pos / dur
		}
	}
	fillC := "#89b4fa"
	headC := "#b4befe"
	faintC := "#585b70"
	if m.themeAccent != "" {
		fillC = m.themeAccent
		headC = m.themeSecondary
	}
	pulse := 0.5
	if m.state.Player.Active() {
		pulse = 0.5 + 0.5*math.Sin(float64(m.state.Tick)/2.0)
	}
	timeStr := fmt.Sprintf("%s/%s", anim.FmtTime(pos), anim.FmtTime(dur))
	barW := max(4, m.width-lipgloss.Width(timeStr)-1)
	bar := anim.SmoothBar(frac, barW, pulse, fillC, headC, faintC)
	line1 := lipgloss.JoinHorizontal(lipgloss.Top, bar, " ", faintStyle.Render(timeStr))

	// Line 2 — media controls + volume.
	playGlyph := "▶"
	if m.state.Player.Active() {
		if m.state.Player.Paused() {
			playGlyph = "▶"
		} else {
			playGlyph = "||"
		}
	}
	left := lipgloss.JoinHorizontal(lipgloss.Top,
		whiteStyle.Render("<<"),
		whiteBold.Render(" "+playGlyph+" "),
		whiteStyle.Render(">>"),
		dimStyle.Render("  -5s +5s"),
	)
	vol := m.state.Player.Volume()
	volGauge := anim.MiniGauge(float64(vol)/100.0, 5, fillC, faintC)
	right := lipgloss.JoinHorizontal(lipgloss.Top,
		dimStyle.Render("vol"),
		" "+volGauge,
		dimStyle.Render(fmt.Sprintf(" %d%%", vol)),
	)
	if m.width < 34 {
		// Too narrow for the vol cluster: drop it so the controls fit.
		right = ""
	}
	fillerW := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if fillerW < 1 {
		fillerW = 1
	}
	line2 := lipgloss.JoinHorizontal(lipgloss.Top,
		left,
		lipgloss.NewStyle().Width(fillerW).Render(""),
		right,
	)

	return line1 + "\n" + line2
}

// phoneTrackBody renders "title — artist" truncated to fit width.
func phoneTrackBody(title, artist string, w int) string {
	if w < 1 {
		w = 1
	}
	body := title
	if artist != "" && artist != title {
		body += " — " + artist
	}
	return truncate(body, w)
}

// truncate cuts s to at most w runes (no ellipsis).
func truncate(s string, w int) string {
	if w < 0 {
		w = 0
	}
	runes := []rune(s)
	if len(runes) <= w {
		return s
	}
	if w == 0 {
		return ""
	}
	return string(runes[:w])
}

// phoneVisibleWindow computes the visible row window [start, end) for a list
// of `total` items with the cursor at `highlight`, fitting `h` rows. Rendering
// and tap hit-testing both use this so they always agree.
func phoneVisibleWindow(highlight, total, h int) (start, end int) {
	if total == 0 {
		return 0, 0
	}
	visible := max(1, h)
	half := visible / 2
	start = max(0, highlight-half)
	end = min(total, start+visible)
	if end-start < visible {
		start = max(0, end-visible)
	}
	return
}
