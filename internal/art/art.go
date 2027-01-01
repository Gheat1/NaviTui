package art

// Cover art — real images where the terminal can, graceful glyphs where it can't.
// The TUI picks the best image protocol at runtime. Everything is wrapped
// defensively: art must never be the reason the player doesn't start.

import (
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"
	"strings"

	_ "golang.org/x/image/webp"
)

// SupportsTruecolor is detected once at init. Used to fall back to plain
// block art when the terminal can't render 24-bit ANSI color.
var SupportsTruecolor bool

func init() {
	term := os.Getenv("TERM")
	colorterm := os.Getenv("COLORTERM")
	SupportsTruecolor = colorterm == "truecolor" || colorterm == "24bit" ||
		strings.Contains(term, "truecolor") || strings.Contains(term, "24bit")
}

// Block characters for pixelated rendering (increasing density).
var blocks = []string{" ", "░", "▒", "▓", "█"}

type colorScore struct {
	r, g, b uint32
	score   float64
}

// RenderPixelated renders a cover art image as colored block characters.
// Returns empty string if the image can't be read or decoded.
// width/height specify the target character cell dimensions.
func RenderPixelated(path string, width, height int) string {
	if path == "" {
		return ""
	}
	img, format, err := DecodeCover(path)
	if err != nil {
		log.Printf("[cover] RenderPixelated: decode failed path=%s err=%v", path, err)
		return ""
	}
	log.Printf("[cover] RenderPixelated: decoded path=%s format=%s bounds=%v target=%dx%d",
		path, format, img.Bounds(), width, height)

	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()

	if srcW == 0 || srcH == 0 || width == 0 || height == 0 {
		return ""
	}

	// Downscale to target character dimensions using average color per cell.
	// We'll sample multiple pixels per character cell and average them.
	cellW := float64(srcW) / float64(width)
	cellH := float64(srcH) / float64(height)

	var out strings.Builder

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			// Calculate source region for this character cell.
			sx0 := int(float64(x) * cellW)
			sy0 := int(float64(y) * cellH)
			sx1 := int(float64(x+1) * cellW)
			sy1 := int(float64(y+1) * cellH)

			if sx1 > srcW {
				sx1 = srcW
			}
			if sy1 > srcH {
				sy1 = srcH
			}
			if sx0 >= sx1 {
				sx0 = sx1 - 1
			}
			if sy0 >= sy1 {
				sy0 = sy1 - 1
			}

			// Average the colors in this region.
			var rSum, gSum, bSum uint32
			count := 0
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					r, g, b, _ := img.At(sx, sy).RGBA()
					rSum += r >> 8
					gSum += g >> 8
					bSum += b >> 8
					count++
				}
			}

			if count == 0 {
				out.WriteString(" ")
				continue
			}

			rAvg := uint8(rSum / uint32(count))
			gAvg := uint8(gSum / uint32(count))
			bAvg := uint8(bSum / uint32(count))

			// Calculate luminance to pick block character.
			lum := 0.299*float64(rAvg) + 0.587*float64(gAvg) + 0.114*float64(bAvg)
			blockIdx := int(lum / 255.0 * float64(len(blocks)-1))
			if blockIdx >= len(blocks) {
				blockIdx = len(blocks) - 1
			}

			// Output as 24-bit color ANSI escape sequence, or plain blocks
		// if the terminal doesn't support truecolor.
			if SupportsTruecolor {
				out.WriteString("\x1b[38;2;")
				out.WriteString(itoa(int(rAvg)))
				out.WriteString(";")
				out.WriteString(itoa(int(gAvg)))
				out.WriteString(";")
				out.WriteString(itoa(int(bAvg)))
				out.WriteString("m")
			}
			out.WriteString(blocks[blockIdx])
		}
		if SupportsTruecolor {
			out.WriteString("\x1b[0m")
		}
		out.WriteString("\n")
	}

	return out.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [10]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// DominantColors returns the 3 most vibrant colors from a cover image as
// [accent, secondary, bg] hex strings like "#aabbcc". Falls back to empty
// strings if the image can't be decoded.
func DominantColors(path string) (accent, secondary, bg string) {
	img, _, err := DecodeCover(path)
	if err != nil {
		return "", "", ""
	}

	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW == 0 || srcH == 0 {
		return "", "", ""
	}

	// Downsample to ~32px for speed.
	scale := 32.0 / float64(max(srcW, srcH))
	if scale > 1 {
		scale = 1
	}
	w := int(float64(srcW) * scale)
	h := int(float64(srcH) * scale)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}

	var scores []colorScore

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx := bounds.Min.X + x*srcW/w
			sy := bounds.Min.Y + y*srcH/h
			r, g, b, _ := img.At(sx, sy).RGBA()
			r8 := r >> 8
			g8 := g >> 8
			b8 := b >> 8

			mx := max3(r8, g8, b8)
			mn := min3(r8, g8, b8)
			lum := float64(mx+mn) / 510.0
			var sat float64
			if mx > 0 {
				sat = float64(mx-mn) / float64(mx)
			}
			light := 1.0 - (lum-0.5)*(lum-0.5)*4.0
			score := sat * (0.3 + 0.7*light)
			scores = append(scores, colorScore{r8, g8, b8, score})
		}
	}

	if len(scores) == 0 {
		return "", "", ""
	}

	// Sort by score descending, pick top 3 distinct colors.
	sortByScore(scores)
	var picked []colorScore
	for _, c := range scores {
		if len(picked) >= 3 {
			break
		}
		dup := false
		for _, p := range picked {
			if colorDist(c.r, c.g, c.b, p.r, p.g, p.b) < 60 {
				dup = true
				break
			}
		}
		if !dup {
			picked = append(picked, c)
		}
	}

	// Fill missing with fallbacks.
	for len(picked) < 3 {
		picked = append(picked, scores[0])
	}

	accent = rgbToHex(picked[0].r, picked[0].g, picked[0].b)
	secondary = rgbToHex(picked[1].r, picked[1].g, picked[1].b)
	bg = rgbToHex(picked[2].r, picked[2].g, picked[2].b)
	return
}

func max3(a, b, c uint32) uint32 {
	if a >= b && a >= c {
		return a
	}
	if b >= c {
		return b
	}
	return c
}

func min3(a, b, c uint32) uint32 {
	if a <= b && a <= c {
		return a
	}
	if b <= c {
		return b
	}
	return c
}

func colorDist(r1, g1, b1, r2, g2, b2 uint32) float64 {
	dr := float64(int32(r1) - int32(r2))
	dg := float64(int32(g1) - int32(g2))
	db := float64(int32(b1) - int32(b2))
	return dr*dr + dg*dg + db*db
}

func sortByScore(s []colorScore) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j].score > s[j-1].score; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func rgbToHex(r, g, b uint32) string {
	hex := "0123456789abcdef"
	return "#" + string([]byte{
		hex[r>>4], hex[r&0xf],
		hex[g>>4], hex[g&0xf],
		hex[b>>4], hex[b&0xf],
	})
}