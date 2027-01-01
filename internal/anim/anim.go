package anim

// Animation primitives — pure functions the widgets call every tick.
// Everything here degrades gracefully: without truecolor support, gradients
// and shimmers collapse to flat styled text instead of crashing.

import (
	"fmt"
	"math"
	"strings"
)

// ── color math ─────────────────────────────────────────────────────────

// Blend mixes two hex colors by a factor t (0..1). Returns c1 when the
// palette is ANSI-only (no truecolor).
func Blend(c1, c2 string, t float64) string {
	if !CanBlend() {
		return c1
	}
	r1, g1, b1 := parseHex(c1)
	r2, g2, b2 := parseHex(c2)
	t = clamp(t, 0, 1)
	return fmt.Sprintf("#%02x%02x%02x",
		round(float64(r1)+(float64(r2)-float64(r1))*t),
		round(float64(g1)+(float64(g2)-float64(g1))*t),
		round(float64(b1)+(float64(b2)-float64(b1))*t),
	)
}

// CanBlend returns true if the runtime supports truecolor blending.
// This is a stub — real support detection happens at the TUI framework level.
var CanBlend = func() bool { return true }

func parseHex(s string) (r, g, b uint8) {
	if len(s) == 7 && s[0] == '#' {
		fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b)
	}
	return
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round(v float64) int {
	return int(v + 0.5)
}

// ── shimmer ────────────────────────────────────────────────────────────

const shimmerTail = 10

// Shimmer produces a soft highlight that sweeps across text. Under ANSI
// palettes it returns flat bold text.
func Shimmer(text, base, glow string, phase float64, window float64) string {
	if !CanBlend() {
		return text
	}
	center := math.Mod(phase, float64(len(text)+shimmerTail)) - shimmerTail/2
	var out strings.Builder
	for i, ch := range text {
		d := math.Abs(float64(i) - center)
		intensity := math.Max(0, 1.0-d/window)
		intensity = intensity * intensity
		style := Blend(base, glow, intensity)
		if intensity > 0.55 {
			out.WriteString(wrapBold(style, string(ch)))
		} else {
			out.WriteString(wrapColor(style, string(ch)))
		}
	}
	return out.String()
}

func wrapColor(color, text string) string {
	r, g, b := parseHex(color)
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[0m", r, g, b, text)
}

func wrapBold(color, text string) string {
	r, g, b := parseHex(color)
	return fmt.Sprintf("\x1b[1;38;2;%d;%d;%dm%s\x1b[0m", r, g, b, text)
}

// ── smooth progress bar ───────────────────────────────────────────────

var eighths = []string{"▏", "▎", "▍", "▌", "▋", "▊", "▉", "█"}

// SmoothBar renders a progress bar with 1/8-cell resolution and a pulsing head.
// headPulse in [0,1] brightens the leading edge.
func SmoothBar(fraction float64, width int, headPulse float64, fillColor, headColor, faintColor string) string {
	fraction = clamp(fraction, 0, 1)
	totalEighths := round(fraction * float64(width) * 8)
	full := totalEighths / 8
	rem := totalEighths % 8
	var out strings.Builder
	if full > 0 {
		if full > 1 {
			out.WriteString(strings.Repeat("█", full-1))
		}
		if rem == 0 {
			out.WriteString(wrapColor(headColor, "█"))
		} else {
			out.WriteString(wrapColor(fillColor, "█"))
		}
	}
	if rem > 0 && full < width {
		out.WriteString(wrapColor(headColor, eighths[rem-1]))
	}
	used := full
	if rem > 0 {
		used++
	}
	if used < width {
		out.WriteString(wrapColor(faintColor, strings.Repeat("╌", width-used)))
	}
	return out.String()
}

// MiniGauge renders a small blocky gauge (e.g. for volume).
func MiniGauge(fraction float64, width int, litColor, faintColor string) string {
	fraction = clamp(fraction, 0, 1)
	lit := round(fraction * float64(width))
	return wrapColor(litColor, strings.Repeat("▮", lit)) +
		wrapColor(faintColor, strings.Repeat("▯", width-lit))
}

// ── marquee ────────────────────────────────────────────────────────────

const marqueeGap = "   ·   "
const marqueeDwell = 10

// Marquee slides text that doesn't fit; text that fits is returned as-is.
func Marquee(text string, width int, tick int) string {
	if len(text) <= width {
		return text
	}
	loop := text + marqueeGap
	span := len(loop)
	pos := tick % (span + marqueeDwell)
	offset := 0
	if pos >= marqueeDwell {
		offset = pos - marqueeDwell
	}
	doubled := loop + loop
	end := offset + width
	if end > len(doubled) {
		end = len(doubled)
	}
	return doubled[offset:end]
}

// ── time formatting ────────────────────────────────────────────────────

// FmtTime formats seconds as mm:ss or h:mm:ss.
func FmtTime(seconds float64) string {
	if seconds <= 0 {
		return "0:00"
	}
	s := int(seconds)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, (s%3600)/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// ── visualizer model ───────────────────────────────────────────────────

var blocks = []string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

// VizModel simulates EQ bars with energy-based animation.
type VizModel struct {
	N        int
	Heights  []float64
	targets  []float64
	Energy   float64
	tick     int
}

// NewVizModel creates a VizModel with the given number of bars.
func NewVizModel(bars int) *VizModel {
	return &VizModel{
		N:       bars,
		Heights: make([]float64, bars),
		targets: make([]float64, bars),
		Energy:  0.0,
	}
}

// Tick advances the visualizer one frame. level (~0..1) is real audio
// loudness; nil means fall back to the faked wobble.
func (v *VizModel) Tick(level *float64) {
	v.tick++
	realSignal := level != nil && *level > 0.02 && v.Energy > 0.05
	for i := 0; i < v.N; i++ {
		if realSignal {
			wob := (math.Sin(float64(v.tick)*0.9+float64(i)*1.7) + 1) / 2
			shape := 0.55 + 0.45*math.Sin(float64(i)/math.Max(1, float64(v.N-1))*math.Pi)
			v.targets[i] = clamp(*level*shape*(0.6+0.5*wob), 0, 1)
		} else if v.Energy > 0.05 {
			if math.Abs(v.Heights[i]-v.targets[i]) < 0.08 {
				r := math.Sin(float64(v.tick)*12.9898+float64(i)*78.233) * 43758.5453
				v.targets[i] = (r - math.Floor(r)) * v.Energy
			}
		} else {
			v.targets[i] = 0.0
		}
		v.Heights[i] += (v.targets[i] - v.Heights[i]) * 0.45
	}
}

// Render produces the visualizer string.
func (v *VizModel) Render(blueColor, mauveColor, faintColor string) string {
	var out strings.Builder
	for i, h := range v.Heights {
		idx := min(len(blocks)-1, round(h*float64(len(blocks)-1)))
		var color string
		if CanBlend() {
			blended := Blend(blueColor, mauveColor, float64(i)/math.Max(1, float64(v.N-1)))
			color = Blend(faintColor, blended, 0.35+0.65*h)
		} else {
			color = blueColor
		}
		out.WriteString(wrapColor(color, blocks[idx]))
	}
	return out.String()
}

// ── glyph cycles ───────────────────────────────────────────────────────

var noteFrames = []string{"♪", "♫", "♪", "♬"}
var spinnerChars = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"

// Spinner returns a spinner character for the given tick.
func Spinner(tick int) string {
	return string(spinnerChars[tick%len(spinnerChars)])
}

// Note returns a cycling note glyph for the given tick.
func Note(tick int) string {
	return noteFrames[(tick/3)%len(noteFrames)]
}

// Simple ANSI wrappers for display (the actual TUI uses lipgloss styles
// in the widget layer; these are fallbacks for the animation primitives).
func ansiColor(color string) string {
	r, g, b := parseHex(color)
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
}

func ansiReset() string {
	return "\x1b[0m"
}

func ansiBold() string {
	return "\x1b[1m"
}
