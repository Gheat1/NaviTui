package art

// Terminal cover art rendering — pixelated block art that works in every
// terminal. Navidrome serves WebP by default; JPEG and PNG also handled.

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"os"
	"strings"

	_ "golang.org/x/image/webp"
)

// RenderCover renders a cached cover image sized to fit width×height terminal
// cells using pixelated block art.
func RenderCover(path string, width, height int) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		return ""
	}

	log.Printf("[cover] RenderCover: path=%s size=%d dims=%dx%d", path, info.Size(), width, height)

	out := RenderPixelated(path, width, height)
	if out != "" {
		lines := strings.Count(out, "\n")
		log.Printf("[cover] RenderCover: pixelated success path=%s lines=%d", path, lines)
	}
	return out
}

// RenderCoverFit renders cover art at maxWidth cells wide, preserving aspect ratio.
func RenderCoverFit(path string, maxWidth int) string {
	if path == "" || maxWidth <= 0 {
		return ""
	}
	img, _, err := DecodeCover(path)
	if err != nil {
		return ""
	}
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW == 0 || srcH == 0 {
		return ""
	}

	cellAspect := 0.5
	w := maxWidth
	h := int(float64(w) * float64(srcH) / float64(srcW) * cellAspect)
	if h < 1 {
		h = 1
	}

	return RenderPixelated(path, w, h)
}

// DecodeCover opens and decodes a cover image file. Returns the format name.
func DecodeCover(path string) (image.Image, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()

	format, err := sniffFormatReader(f)
	if err != nil {
		return nil, "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, "", err
	}

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, format, fmt.Errorf("decode %s: %w", format, err)
	}
	return img, format, nil
}

func sniffFormatReader(r io.ReadSeeker) (string, error) {
	buf := make([]byte, 12)
	n, err := io.ReadFull(r, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "", err
	}
	return formatFromMagic(buf[:n]), nil
}

func formatFromMagic(data []byte) string {
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "jpeg"
	}
	if len(data) >= 8 && string(data[0:4]) == "\x89PNG" {
		return "png"
	}
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp"
	}
	if len(data) >= 2 && data[0] == 'G' && data[1] == 'I' {
		return "gif"
	}
	return "unknown"
}
