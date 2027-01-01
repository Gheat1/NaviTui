package config

// Player settings — ~/.config/navitui/player.toml, read once at startup.
// Everything has a sane default; the file is optional. A commented template
// is written on first run so discovering the knobs never requires the README.
// Restart to apply changes (keybinds are baked into the app's bindings table).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Default keybinds matching the original Python keybinds exactly.
var DefaultKeybinds = map[string]string{
	"play_pause":       "space",
	"next_track":       "n",
	"prev_track":       "b",
	"shuffle":          "s",
	"repeat":           "r",
	"filter":           "backslash",
	"seek_back":        "left",
	"seek_forward":     "right",
	"seek_back_big":    "shift+left",
	"seek_forward_big": "shift+right",
	"volume_down":      "minus",
	"volume_up":        "plus,equals_sign",
	"mute":             "m",
	"speed":            "greater_than_sign",
	"sleep_timer":      "less_than_sign",
	"enqueue":          "a",
	"play_next":        "A",
	"queue_remove":     "x",
	"queue_clear":      "X",
	"queue_move_up":    "ctrl+up",
	"queue_move_down":  "ctrl+down",
	"star":             "f",
	"download":         "d",
	"download_view":    "D",
	"download_all":     "ctrl+d",
	"offline_toggle":   "O",
	"quality_cycle":    "Q",
	"queue_save":       "ctrl+s",
	"notifications":    "N",
	"panel_prev":       "h",
	"panel_next":       "l",
	"zen":              "z",
	"equalizer":        "ctrl+e",
	"audio_device":     "ctrl+o",
	"server_switch":    "ctrl+g",
	"command_palette":  "ctrl+p",
	"help":             "question_mark",
	"quit":             "q",
}

// ServerProfile holds connection info for a single Navidrome/Subsonic server.
type ServerProfile struct {
	Name          string `toml:"name"`
	Server        string `toml:"server"`
	Username      string `toml:"username"`
	Token         string `toml:"token"`
	Salt          string `toml:"salt"`
	TlsSkipVerify bool   `toml:"tls_skip_verify"`
}

// serverProfileTOML is a helper for parsing that also accepts "server_url" as an alias for "server".
type serverProfileTOML struct {
	Name          string `toml:"name"`
	Server        string `toml:"server"`
	ServerURL     string `toml:"server_url"`
	Username      string `toml:"username"`
	Token         string `toml:"token"`
	Salt          string `toml:"salt"`
	TlsSkipVerify bool   `toml:"tls_skip_verify"`
}

func (s *serverProfileTOML) merge() ServerProfile {
	p := ServerProfile{Name: s.Name, Username: s.Username, Token: s.Token, Salt: s.Salt, TlsSkipVerify: s.TlsSkipVerify}
	if s.Server != "" {
		p.Server = s.Server
	} else {
		p.Server = s.ServerURL
	}
	return p
}

// Legacy server fields — when set without [[profiles]], they're promoted to a default profile on load.
const legacyProfileName = "default"

// Config holds all player settings, loaded from TOML with defaults applied.
type Config struct {
	// Active profile name
	ActiveProfile string `toml:"active_profile"`
	// Server connection profiles
	Profiles []ServerProfile `toml:"profiles"`
	// Legacy single-server fields (promoted to a default profile if profiles is empty)
	LegacyServer   string `toml:"server_url"`
	LegacyUsername string `toml:"username"`
	LegacyToken    string `toml:"token"`
	LegacySalt     string `toml:"salt"`
	// ReplayGain mode: "album", "track", or "no"
	ReplayGain string `toml:"replaygain"`
	// Gapless playback: "yes", "weak", or "no"
	Gapless string `toml:"gapless"`
	// Streaming cap in kbps (0 = original/unlimited)
	MaxBitrate int `toml:"max_bitrate"`
	// Transcode target: "mp3", "opus", "raw", "" = original
	StreamFormat string `toml:"stream_format"`
	// Crossfade seconds (0 = off)
	Crossfade float64 `toml:"crossfade"`
	// Desktop notifications on track change
	Notifications bool `toml:"notifications"`
	// Tint the chrome with the cover's dominant color
	ArtTheming bool `toml:"art_theming"`
	// Discord rich presence
	DiscordRichPresence bool `toml:"discord_rich_presence"`
	// Discord application ID
	DiscordAppID string `toml:"discord_app_id"`
	// ListenBrainz user token
	ListenBrainzToken string `toml:"listenbrainz_token"`
	// ReplayGain preamp in dB
	ReplayGainPreamp float64 `toml:"replaygain_preamp"`
	// ReplayGain fallback gain in dB
	ReplayGainFallback float64 `toml:"replaygain_fallback"`
	// Audio exclusive mode (bit-perfect)
	AudioExclusive bool `toml:"audio_exclusive"`
	// PipeWire target buffer in ms (0 = mpv default)
	PipeWireBuffer int `toml:"pipewire_buffer"`
	// Keybinds: action → key(s)
	Keybinds map[string]string `toml:"keybinds"`
}

// DefaultConfig returns a Config populated with sensible defaults.
func DefaultConfig() *Config {
	kb := make(map[string]string, len(DefaultKeybinds))
	for k, v := range DefaultKeybinds {
		kb[k] = v
	}
	return &Config{
		ActiveProfile:       "",
		Profiles:            nil,
		ReplayGain:          "album",
		Gapless:             "weak",
		MaxBitrate:          0,
		StreamFormat:        "",
		Crossfade:           0.0,
		Notifications:       true,
		ArtTheming:          true,
		DiscordRichPresence: false,
		DiscordAppID:        "",
		ListenBrainzToken:   "",
		ReplayGainPreamp:    0.0,
		ReplayGainFallback:  0.0,
		AudioExclusive:      false,
		PipeWireBuffer:      0,
		Keybinds:            kb,
	}
}

// ConfigDir returns the config directory (~/.config/navitui or XDG_CONFIG_HOME).
func ConfigDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "navitui")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "navitui")
}

// Load reads player.toml or config.toml from the config directory and merges
// over defaults. Missing or malformed files fall back to defaults without
// crashing.
func Load() *Config {
	cfg := DefaultConfig()
	paths := []string{
		filepath.Join(ConfigDir(), "player.toml"),
		filepath.Join(ConfigDir(), "config.toml"),
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if parseNewFormat(cfg, data) && len(cfg.Profiles) > 0 {
			break
		}
	}

	if len(cfg.Profiles) == 0 && cfg.LegacyServer != "" {
		cfg.Profiles = []ServerProfile{{
			Name:     legacyProfileName,
			Server:   cfg.LegacyServer,
			Username: cfg.LegacyUsername,
			Token:    cfg.LegacyToken,
			Salt:     cfg.LegacySalt,
		}}
	}

	return cfg
}

// parseNewFormat attempts to unmarshal data using the current [[profiles]] array
// and legacy flat fields. Returns true on success (produces usable config).
func parseNewFormat(cfg *Config, data []byte) bool {
	var overrides struct {
		ActiveProfile       *string              `toml:"active_profile"`
		Profiles            []serverProfileTOML  `toml:"profiles"`
		LegacyServer        *string              `toml:"server_url"`
		LegacyUsername      *string            `toml:"username"`
		LegacyToken         *string            `toml:"token"`
		LegacySalt          *string            `toml:"salt"`
		ReplayGain          *string            `toml:"replaygain"`
		Gapless             *string            `toml:"gapless"`
		MaxBitrate          *int               `toml:"max_bitrate"`
		StreamFormat        *string            `toml:"stream_format"`
		Crossfade           *float64           `toml:"crossfade"`
		Notifications       *bool              `toml:"notifications"`
		ArtTheming          *bool              `toml:"art_theming"`
		DiscordRichPresence *bool              `toml:"discord_rich_presence"`
		DiscordAppID        *string            `toml:"discord_app_id"`
		ListenBrainzToken   *string            `toml:"listenbrainz_token"`
		ReplayGainPreamp    *float64           `toml:"replaygain_preamp"`
		ReplayGainFallback  *float64           `toml:"replaygain_fallback"`
		AudioExclusive      *bool              `toml:"audio_exclusive"`
		PipeWireBuffer      *int               `toml:"pipewire_buffer"`
		Keybinds            map[string]string  `toml:"keybinds"`
	}
	if err := toml.Unmarshal(data, &overrides); err != nil {
		return false
	}
	// Convert serverProfileTOML profiles to ServerProfile, merging server_url aliases.
	cfg.Profiles = make([]ServerProfile, len(overrides.Profiles))
	for i, raw := range overrides.Profiles {
		cfg.Profiles[i] = raw.merge()
	}

	if overrides.ActiveProfile != nil {
		cfg.ActiveProfile = *overrides.ActiveProfile
	}
	if overrides.LegacyServer != nil {
		cfg.LegacyServer = *overrides.LegacyServer
	}
	if overrides.LegacyUsername != nil {
		cfg.LegacyUsername = *overrides.LegacyUsername
	}
	if overrides.LegacyToken != nil {
		cfg.LegacyToken = *overrides.LegacyToken
	}
	if overrides.LegacySalt != nil {
		cfg.LegacySalt = *overrides.LegacySalt
	}
	if overrides.ReplayGain != nil {
		cfg.ReplayGain = *overrides.ReplayGain
	}
	if overrides.Gapless != nil {
		cfg.Gapless = *overrides.Gapless
	}
	if overrides.MaxBitrate != nil {
		cfg.MaxBitrate = *overrides.MaxBitrate
	}
	if overrides.StreamFormat != nil {
		cfg.StreamFormat = *overrides.StreamFormat
	}
	if overrides.Crossfade != nil {
		cfg.Crossfade = *overrides.Crossfade
	}
	if overrides.Notifications != nil {
		cfg.Notifications = *overrides.Notifications
	}
	if overrides.ArtTheming != nil {
		cfg.ArtTheming = *overrides.ArtTheming
	}
	if overrides.DiscordRichPresence != nil {
		cfg.DiscordRichPresence = *overrides.DiscordRichPresence
	}
	if overrides.DiscordAppID != nil {
		cfg.DiscordAppID = *overrides.DiscordAppID
	}
	if overrides.ListenBrainzToken != nil {
		cfg.ListenBrainzToken = *overrides.ListenBrainzToken
	}
	if overrides.ReplayGainPreamp != nil {
		cfg.ReplayGainPreamp = *overrides.ReplayGainPreamp
	}
	if overrides.ReplayGainFallback != nil {
		cfg.ReplayGainFallback = *overrides.ReplayGainFallback
	}
	if overrides.AudioExclusive != nil {
		cfg.AudioExclusive = *overrides.AudioExclusive
	}
	if overrides.PipeWireBuffer != nil {
		cfg.PipeWireBuffer = *overrides.PipeWireBuffer
	}
	// Merge keybinds, only overriding valid action ids.
	if overrides.Keybinds != nil {
		for action, keys := range overrides.Keybinds {
			if _, exists := DefaultKeybinds[action]; exists && keys != "" {
				cfg.Keybinds[action] = keys
			}
		}
	}
	return true
}

// Save writes the config back to ~/.config/navitui/player.toml in the
// [[profiles]] array format.
func (c *Config) Save() error {
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	path := filepath.Join(dir, "player.toml")

	var b strings.Builder
	b.WriteString("# NaviTui player settings\n\n")

	if c.ActiveProfile != "" {
		fmt.Fprintf(&b, "active_profile = %q\n\n", c.ActiveProfile)
	}

	// Global settings must precede the first TOML profile table.
	fmt.Fprintf(&b, "replaygain = %q\n", c.ReplayGain)
	fmt.Fprintf(&b, "gapless = %q\n", c.Gapless)
	fmt.Fprintf(&b, "max_bitrate = %d\n", c.MaxBitrate)
	if c.StreamFormat != "" {
		fmt.Fprintf(&b, "stream_format = %q\n", c.StreamFormat)
	}
	fmt.Fprintf(&b, "crossfade = %v\n", c.Crossfade)
	fmt.Fprintf(&b, "notifications = %v\n", c.Notifications)
	fmt.Fprintf(&b, "art_theming = %v\n", c.ArtTheming)
	fmt.Fprintf(&b, "discord_rich_presence = %v\n", c.DiscordRichPresence)
	if c.DiscordAppID != "" {
		fmt.Fprintf(&b, "discord_app_id = %q\n", c.DiscordAppID)
	}
	if c.ListenBrainzToken != "" {
		fmt.Fprintf(&b, "listenbrainz_token = %q\n", c.ListenBrainzToken)
	}
	fmt.Fprintf(&b, "replaygain_preamp = %v\n", c.ReplayGainPreamp)
	fmt.Fprintf(&b, "replaygain_fallback = %v\n", c.ReplayGainFallback)
	fmt.Fprintf(&b, "audio_exclusive = %v\n", c.AudioExclusive)
	fmt.Fprintf(&b, "pipewire_buffer = %d\n", c.PipeWireBuffer)

	b.WriteString("\n")
	for _, p := range c.Profiles {
		fmt.Fprintf(&b, "[[profiles]]\n")
		fmt.Fprintf(&b, "name = %q\n", p.Name)
		fmt.Fprintf(&b, "server = %q\n", p.Server)
		fmt.Fprintf(&b, "username = %q\n", p.Username)
		fmt.Fprintf(&b, "token = %q\n", p.Token)
		fmt.Fprintf(&b, "salt = %q\n", p.Salt)
		if p.TlsSkipVerify {
			fmt.Fprintf(&b, "tls_skip_verify = true\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("\n[keybinds]\n")
	for action, keys := range DefaultKeybinds {
		if stored, ok := c.Keybinds[action]; ok && stored != keys {
			fmt.Fprintf(&b, "%s = %q\n", action, stored)
		}
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Chmod(0600); err != nil {
		return err
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err = f.WriteString(b.String())
	return err
}

// WriteTemplate writes a commented player.toml template to the config dir if
// it does not already exist.
func WriteTemplate() error {
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	path := filepath.Join(dir, "player.toml")
	if _, err := os.Stat(path); err == nil {
		return nil // already exists
	}
	var sb strings.Builder
	sb.WriteString("# NaviTui player settings — restart the app after editing.\n\n")
	sb.WriteString("#active_profile = \"\"\n")
	sb.WriteString("\n# Add server profiles like this:\n")
	sb.WriteString("#[[profiles]]\n")
	sb.WriteString("#name = \"home\"\n")
	sb.WriteString("#server = \"https://music.example.com\"\n")
	sb.WriteString("#username = \"user\"\n")
	sb.WriteString("#token = \"...\"\n")
	sb.WriteString("#salt = \"...\"\n")
	sb.WriteString("#tls_skip_verify = false\n\n")
	sb.WriteString("#replaygain = \"album\"\n")
	sb.WriteString("#gapless = \"weak\"\n")
	sb.WriteString("#max_bitrate = 0\n")
	sb.WriteString("#stream_format = \"\"\n")
	sb.WriteString("#crossfade = 0.0\n")
	sb.WriteString("#notifications = true\n")
	sb.WriteString("#art_theming = true\n")
	sb.WriteString("#discord_rich_presence = false\n")
	sb.WriteString("#discord_app_id = \"\"\n")
	sb.WriteString("#listenbrainz_token = \"\"\n")
	sb.WriteString("#replaygain_preamp = 0.0\n")
	sb.WriteString("#replaygain_fallback = 0.0\n")
	sb.WriteString("#audio_exclusive = false\n")
	sb.WriteString("#pipewire_buffer = 0\n")
	sb.WriteString("\n[keybinds]\n")
	for action, keys := range DefaultKeybinds {
		sb.WriteString(fmt.Sprintf("#%s = \"%s\"\n", action, keys))
	}
	return os.WriteFile(path, []byte(sb.String()), 0600)
}

// AppDirs returns standard application directories for cache and state.
type AppDirs struct {
	CacheDir string
	ConfigDir string
}

func NewAppDirs() AppDirs {
	home, _ := os.UserHomeDir()
	cacheDir := os.Getenv("XDG_CACHE_HOME")
	if cacheDir == "" {
		cacheDir = filepath.Join(home, ".cache")
	}
	return AppDirs{
		CacheDir:  filepath.Join(cacheDir, "navitui"),
		ConfigDir: ConfigDir(),
	}
}
