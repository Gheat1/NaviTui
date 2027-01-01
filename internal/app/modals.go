package app

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// modal field labels for the add-server form.
var serverFormFields = []string{"Name", "Server URL", "Username", "Password"}
var serverFormToggles = []string{"Skip TLS verify"}

// generateSaltToken generates a random hex salt and the corresponding
// Subsonic token = hex(md5(password + salt)).
func generateSaltToken(password string) (salt, token string) {
	raw := make([]byte, 8)
	rand.Read(raw)
	salt = hex.EncodeToString(raw)
	h := md5.Sum([]byte(password + salt))
	token = hex.EncodeToString(h[:])
	return
}

// openModal sets up the modal state and enters modal mode.
func (m *Model) openModal(mode string) {
	m.modalOpen = true
	m.modalMode = mode
	m.modalCursor = 0
	m.modalError = ""
	m.modalSelect = -1

	switch mode {
	case "add-server":
		m.modalInputs = []string{"", "", "", ""}
		m.modalInputIdx = 0
		m.modalSkipVerify = false
	case "server-switch":
		m.modalInputs = nil
		// Pre-select the active profile.
		for i, p := range m.state.Cfg.Profiles {
			if p.Name == m.state.ActiveProfile {
				m.modalCursor = i
				break
			}
		}
	default:
		m.modalInputs = nil
	}
}

// closeModal exits modal mode.
func (m *Model) closeModal() {
	m.modalOpen = false
	m.modalMode = ""
	m.modalCursor = 0
	m.modalInputs = nil
	m.modalInputIdx = 0
	m.modalError = ""
	m.modalSelect = -1
	m.modalSkipVerify = false
}

// renderModalOverlay places the modal popup on top of the main view.
func (m *Model) renderModalOverlay(bg string) string {
	var content string
	switch m.modalMode {
	case "server-switch":
		content = m.renderServerSwitchModal()
	case "add-server":
		content = m.renderServerFormModal()
	case "delete-server":
		content = m.renderDeleteConfirmModal()
	case "audio-device":
		content = m.renderAudioDeviceModal()
	default:
		return bg
	}

	// Calculate content dimensions.
	lines := strings.Split(content, "\n")
	boxW := 50
	for _, line := range lines {
		w := lipgloss.Width(line)
		if w > boxW {
			boxW = w
		}
	}
	// Clamp width to terminal width, with a minimum.
	boxW += 4 // padding
	maxW := m.width - 4
	if maxW < 40 {
		maxW = 40
	}
	if boxW > maxW {
		boxW = maxW
	}

	// Truncate each line to fit within the box.
	innerW := boxW - 4 // account for border + padding
	for i, line := range lines {
		if lipgloss.Width(line) > innerW {
			lines[i] = lipgloss.NewStyle().Width(innerW).Render(line)
		}
	}
	content = strings.Join(lines, "\n")

	box := lipgloss.NewStyle().
		Width(boxW).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBlue).
		Padding(0, 1).
		Render(content)

	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Center, lipgloss.Center,
		box,
		lipgloss.WithWhitespaceChars(" "),
	)
}

// ── server switch modal ─────────────────────────────────────────────

func (m *Model) renderServerSwitchModal() string {
	var b strings.Builder
	b.WriteString(boldStyle.Render("Server Profiles"))
	b.WriteString("\n\n")

	profiles := m.state.Cfg.Profiles
	if len(profiles) == 0 {
		b.WriteString(faintStyle.Render("  no servers configured"))
		b.WriteString("\n\n")
	} else {
		for i, p := range profiles {
			prefix := "  "
			indicator := ""
			if i == m.modalCursor {
				prefix = blueStyle.Render("▸ ")
			}
			if p.Name == m.state.ActiveProfile {
				indicator = greenStyle.Render(" ●")
			}
		server := p.Server
		if len(server) > 35 {
			server = server[:32] + "..."
		}
		tlsTag := ""
		if p.TlsSkipVerify {
			tlsTag = yellowStyle.Render(" ⚠")
		}
		b.WriteString(fmt.Sprintf("%s%-16s %s%s%s\n", prefix, p.Name, dimStyle.Render(server), indicator, tlsTag))
		}
		b.WriteString("\n")
	}

	b.WriteString(faintStyle.Render("↑↓ navigate  ↵ switch  a add  d delete  esc close"))

	if m.modalError != "" {
		b.WriteString("\n" + redStyle.Render(m.modalError))
	}

	return b.String()
}

// ── server form modal (add / edit) ──────────────────────────────────

func (m *Model) renderServerFormModal() string {
	var b strings.Builder
	b.WriteString(boldStyle.Render("Add Server"))
	b.WriteString("\n\n")

	for i, field := range serverFormFields {
		val := ""
		if i < len(m.modalInputs) {
			val = m.modalInputs[i]
		}
		label := field + ":"
		line := fmt.Sprintf("%-13s %s", label, val)
		if i == m.modalInputIdx {
			line += "█"
		}
		b.WriteString(line)
		b.WriteString("\n")
	}

	// Toggle row
	cb := "[ ]"
	if m.modalSkipVerify {
		cb = "[x]"
	}
	toggleLabel := serverFormToggles[0] + ":"
	toggleLine := fmt.Sprintf("%-13s %s", toggleLabel, cb)
	if m.modalInputIdx == len(serverFormFields) {
		toggleLine += " ◀"
	}
	b.WriteString(toggleLine)
	b.WriteString("\n")

	b.WriteString("\n")
	b.WriteString(faintStyle.Render("tab next  ↵ save  space toggle  esc cancel"))

	if m.modalError != "" {
		b.WriteString("\n" + redStyle.Render(m.modalError))
	}

	return b.String()
}

// ── delete confirmation modal ───────────────────────────────────────

func (m *Model) renderDeleteConfirmModal() string {
	var b strings.Builder
	b.WriteString(boldStyle.Render("Delete Server"))
	b.WriteString("\n\n")

	if m.modalSelect >= 0 && m.modalSelect < len(m.state.Cfg.Profiles) {
		name := m.state.Cfg.Profiles[m.modalSelect].Name
		b.WriteString(fmt.Sprintf("Remove %q?\n\n", name))
	} else {
		b.WriteString("Remove this server?\n\n")
	}

	b.WriteString(faintStyle.Render("y yes  n / esc cancel"))

	return b.String()
}

// ── audio device modal ──────────────────────────────────────────────

func (m *Model) renderAudioDeviceModal() string {
	var b strings.Builder
	b.WriteString(boldStyle.Render("Audio Device"))
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render("  auto (default)"))
	b.WriteString(greenStyle.Render(" ●"))
	b.WriteString("\n")
	b.WriteString(faintStyle.Render("  (audio device selection not yet\n   implemented)"))
	b.WriteString("\n\n")
	b.WriteString(faintStyle.Render("esc close"))

	return b.String()
}

// (end of file)
