package models

// Domain models for the navitui player.
// Every model can round-trip through JSON (via standard Marshal/Unmarshal)
// so the whole library can be cached and render instantly on the next launch.

import "encoding/json"

// Artist represents a music artist from the Subsonic API.
type Artist struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AlbumCount int   `json:"albumCount,omitempty"`
	CoverArt  string `json:"coverArt,omitempty"`
	Starred   bool   `json:"starred,omitempty"`
}

// FromAPI populates an Artist from a Subsonic API response dict.
func (a *Artist) FromAPI(d map[string]any) {
	a.ID = strVal(d["id"])
	a.Name = strVal(d["name"])
	if a.Name == "" {
		a.Name = "?"
	}
	a.AlbumCount = intVal(d["albumCount"])
	a.CoverArt = strVal(d["coverArt"])
	a.Starred = boolVal(d["starred"])
}

// Album represents a music album from the Subsonic API.
type Album struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Artist   string `json:"artist,omitempty"`
	ArtistID string `json:"artistId,omitempty"`
	Year     int    `json:"year,omitempty"`
	SongCount int   `json:"songCount,omitempty"`
	Duration int    `json:"duration,omitempty"`
	CoverArt string `json:"coverArt,omitempty"`
	Starred  bool   `json:"starred,omitempty"`
}

// FromAPI populates an Album from a Subsonic API response dict.
func (a *Album) FromAPI(d map[string]any) {
	a.ID = strVal(d["id"])
	a.Name = strVal(d["name"])
	if a.Name == "" {
		a.Name = strVal(d["title"])
	}
	if a.Name == "" {
		a.Name = "?"
	}
	a.Artist = strVal(d["artist"])
	a.ArtistID = strVal(d["artistId"])
	a.Year = intVal(d["year"])
	a.SongCount = intVal(d["songCount"])
	a.Duration = intVal(d["duration"])
	a.CoverArt = strVal(d["coverArt"])
	a.Starred = boolVal(d["starred"])
}

// Song represents an individual track from the Subsonic API.
type Song struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Artist    string `json:"artist,omitempty"`
	Album     string `json:"album,omitempty"`
	AlbumID   string `json:"albumId,omitempty"`
	ArtistID  string `json:"artistId,omitempty"`
	Track     int    `json:"track,omitempty"`
	Disc      int    `json:"discNumber,omitempty"`
	Year      int    `json:"year,omitempty"`
	Duration  int    `json:"duration"`
	CoverArt  string `json:"coverArt,omitempty"`
	Suffix    string `json:"suffix,omitempty"`
	BitRate   int    `json:"bitRate,omitempty"`
	Starred   bool   `json:"starred,omitempty"`
	UserRating int   `json:"userRating,omitempty"`
	// StreamURL is a direct playable URL for internet radio stations;
	// kept out of FromAPI since it never comes from song JSON.
	StreamURL string `json:"streamUrl,omitempty"`
}

// FromAPI populates a Song from a Subsonic API response dict.
func (s *Song) FromAPI(d map[string]any) {
	s.ID = strVal(d["id"])
	s.Title = strVal(d["title"])
	if s.Title == "" {
		s.Title = "?"
	}
	s.Artist = strVal(d["artist"])
	s.Album = strVal(d["album"])
	s.AlbumID = strVal(d["albumId"])
	s.ArtistID = strVal(d["artistId"])
	s.Track = intVal(d["track"])
	s.Disc = intVal(d["discNumber"])
	s.Year = intVal(d["year"])
	s.Duration = intVal(d["duration"])
	s.CoverArt = strVal(d["coverArt"])
	s.Suffix = strVal(d["suffix"])
	s.BitRate = intVal(d["bitRate"])
	s.Starred = boolVal(d["starred"])
	s.UserRating = intVal(d["userRating"])
}

// Playlist represents a user playlist from the Subsonic API.
type Playlist struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SongCount int    `json:"songCount,omitempty"`
	Duration  int    `json:"duration,omitempty"`
	Owner     string `json:"owner,omitempty"`
	CoverArt  string `json:"coverArt,omitempty"`
}

// FromAPI populates a Playlist from a Subsonic API response dict.
func (p *Playlist) FromAPI(d map[string]any) {
	p.ID = strVal(d["id"])
	p.Name = strVal(d["name"])
	if p.Name == "" {
		p.Name = "?"
	}
	p.SongCount = intVal(d["songCount"])
	p.Duration = intVal(d["duration"])
	p.Owner = strVal(d["owner"])
	p.CoverArt = strVal(d["coverArt"])
}

// Helper: extract a string from any value returned by encoding/json when
// unmarshalling into map[string]any.
func strVal(v any) string {
	if v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return s
	default:
		if b, ok := v.(json.Number); ok {
			return string(b)
		}
		return ""
	}
}

// Helper: extract an int from any value.
func intVal(v any) int {
	if v == nil {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case string:
		i, _ := json.Number(n).Int64()
		return int(i)
	default:
		return 0
	}
}

// Helper: extract a bool from any value.
func boolVal(v any) bool {
	if v == nil {
		return false
	}
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return b != ""
	case float64:
		return b != 0
	default:
		return false
	}
}
