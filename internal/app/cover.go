package app

// Cover art display helpers — resolve Navidrome cover IDs and render pixel
// art into TUI panels. All cover/caching/network logic lives in api.go;
// rendering lives in internal/art.

import (
	"os"
	"strings"

	"github.com/Gheat1/NaviTui/internal/art"
	"github.com/Gheat1/NaviTui/internal/models"
)

// resolveSongCoverID returns the best getCoverArt ID for a track.
// Navidrome accepts song ID, album ID, or explicit coverArt field.
func resolveSongCoverID(song *models.Song) string {
	if song == nil {
		return ""
	}
	if song.CoverArt != "" {
		return song.CoverArt
	}
	if song.AlbumID != "" {
		return song.AlbumID
	}
	return song.ID
}

// resolvePlaylistCoverID returns the best getCoverArt ID for a playlist.
func resolvePlaylistCoverID(pl *models.Playlist) string {
	if pl == nil {
		return ""
	}
	if pl.CoverArt != "" {
		return pl.CoverArt
	}
	return pl.ID
}

// renderCoverBox renders pixel art cover art for a width×height cell area.
func (m *Model) renderCoverBox(path string, width, height int) string {
	if path == "" {
		logf("[cover] renderCoverBox: empty path")
		return ""
	}
	if _, err := os.Stat(path); err != nil {
		logf("[cover] renderCoverBox: file missing path=%s err=%v", path, err)
		return ""
	}

	pix := art.RenderCover(path, width, height)
	if pix == "" {
		logf("[cover] renderCoverBox: render failed path=%s dims=%dx%d", path, width, height)
		return ""
	}

	logf("[cover] renderCoverBox: ok path=%s dims=%dx%d outputLen=%d", path, width, height, len(pix))
	return strings.TrimRight(pix, "\n")
}

// renderCoverFit renders cover art at maxWidth cells wide, preserving aspect ratio.
func (m *Model) renderCoverFit(path string, maxWidth int) string {
	if path == "" {
		return ""
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	pix := art.RenderCoverFit(path, maxWidth)
	if pix == "" {
		return ""
	}
	return strings.TrimRight(pix, "\n")
}

// tryCachedCover checks the on-disk cache and sets the art path immediately.
func (m *Model) tryCachedCover(coverID, key string) {
	if m.state.Client == nil || coverID == "" {
		return
	}
	if cached := m.state.Client.CachedArt(coverID, 1200); cached != "" {
		switch key {
		case "playlist":
			m.playlistCoverArt = cached
			logf("[cover] tryCachedCover: playlist cache hit coverID=%s path=%s", coverID, cached)
		case "song":
			m.currentSongArt = cached
			logf("[cover] tryCachedCover: song cache hit coverID=%s path=%s", coverID, cached)
		}
	} else {
		logf("[cover] tryCachedCover: cache miss coverID=%s key=%s", coverID, key)
	}
}
