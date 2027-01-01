package player

// Platform-specific helpers. Termux runs a Linux userland on Android, so
// runtime.GOOS reports "linux" there; we sniff Termux via its environment
// instead of relying on the Go OS value alone.

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Available reports whether mpv is on PATH.
func Available() bool {
	_, err := exec.LookPath("mpv")
	return err == nil
}

// MpvHint returns a status-line hint when mpv is missing (or "" when it's
// installed). The message is platform-aware — Termux/Android gets the
// Termux package command, other platforms their usual ones.
func MpvHint() string {
	if Available() {
		return ""
	}
	switch {
	case isTermux():
		return "mpv not found — run: pkg install mpv"
	case runtime.GOOS == "darwin":
		return "mpv not found — install with: brew install mpv"
	case runtime.GOOS == "linux":
		return "mpv not found — install with: apt install mpv"
	default:
		return "mpv not found — playback disabled"
	}
}

// isTermux reports whether we're running inside Termux on Android.
func isTermux() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if os.Getenv("TERMUX_VERSION") != "" {
		return true
	}
	prefix := os.Getenv("PREFIX")
	return strings.HasPrefix(prefix, "/data/data/com.termux")
}

// audioOutput returns the mpv audio output driver for the current platform,
// or "" to let mpv auto-detect (Linux, BSD, etc.).
func audioOutput() string {
	switch {
	case runtime.GOOS == "darwin":
		return "coreaudio"
	case runtime.GOOS == "android", isTermux():
		return "opensles"
	default:
		return ""
	}
}
