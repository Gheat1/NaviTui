package config

import "testing"

func TestSaveWithProfilesPreservesPlaybackSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := DefaultConfig()
	cfg.Profiles = []ServerProfile{{Name: "one", Server: "https://one.example"}, {Name: "two", Server: "https://two.example"}}
	cfg.ActiveProfile = "two"
	cfg.MaxBitrate = 192
	cfg.StreamFormat = "opus"
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	got := Load()
	if got.ActiveProfile != "two" || len(got.Profiles) != 2 || got.MaxBitrate != 192 || got.StreamFormat != "opus" {
		t.Fatalf("restored %d profiles, active %q, bitrate %d, format %q", len(got.Profiles), got.ActiveProfile, got.MaxBitrate, got.StreamFormat)
	}
}
