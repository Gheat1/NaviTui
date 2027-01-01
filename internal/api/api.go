package api

// Async Subsonic/OpenSubsonic client for Navidrome.
// Auth is the salted-token scheme: we store md5(password + salt) and the salt,
// never the password itself. All calls go through doGet, which unwraps the
// subsonic-response envelope and returns an error on failure.
//
// Cover art is fetched once and kept as files under the app cache dir, so art
// for anything you've already looked at renders instantly and offline. The same
// cache-first pattern extends to audio: DownloadSong pins the original file
// next to the art, and CachedStream reports what is already on disk so playback
// can prefer a local copy over the network.

import (
	"bytes"
	"crypto/md5"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Gheat1/NaviTui/internal/models"
)

const (
	apiVersion = "1.16.1"
	clientName = "navitui"
)

// SubsonicError represents an error returned by the Subsonic server.
type SubsonicError struct {
	Code    int
	Message string
}

func (e *SubsonicError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("subsonic error %d", e.Code)
}

// MakeToken generates a (token, salt) pair for the salted MD5 auth scheme.
func MakeToken(password string) (token, salt string) {
	saltBytes := make([]byte, 8)
	rand.Read(saltBytes)
	salt = hex.EncodeToString(saltBytes)
	hash := md5.Sum([]byte(password + salt))
	token = hex.EncodeToString(hash[:])
	return
}

// NormalizeServer ensures the server URL has a scheme and no trailing slash.
func NormalizeServer(srv string) string {
	srv = strings.TrimSpace(srv)
	srv = strings.TrimRight(srv, "/")
	if srv != "" && !strings.Contains(srv, "://") {
		srv = "https://" + srv
	}
	return srv
}

// Client is an async Subsonic/OpenSubsonic API client.
type Client struct {
	Server        string
	Username      string
	token         string
	salt          string
	MaxBitrate    int    // mutable runtime knob for stream quality
	StreamFormat  string // transcode target: "mp3", "opus", "" = original
	SkipTLSVerify bool
	artDir        string
	audioDir      string
	http          *http.Client
}

// NewClient creates a new Subsonic API client.
func NewClient(server, username, token, salt, artDir, audioDir string, maxBitrate int, streamFormat string, skipTLSVerify bool) *Client {
	c := &Client{
		Server:        NormalizeServer(server),
		Username:      username,
		token:         token,
		salt:          salt,
		MaxBitrate:    maxBitrate,
		StreamFormat:  streamFormat,
		artDir:        artDir,
		audioDir:      audioDir,
		SkipTLSVerify: skipTLSVerify,
		http: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = false
	if skipTLSVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	c.http.Transport = transport
	return c
}

// Close cleans up the HTTP client.
func (c *Client) Close() {
	c.http.CloseIdleConnections()
}

// buildParams builds the standard query parameters for a Subsonic request.
func (c *Client) buildParams(extra map[string]any) url.Values {
	p := url.Values{}
	p.Set("u", c.Username)
	p.Set("t", c.token)
	p.Set("s", c.salt)
	p.Set("v", apiVersion)
	p.Set("c", clientName)
	p.Set("f", "json")
	for k, v := range extra {
		if v != nil {
			p.Set(k, fmt.Sprintf("%v", v))
		}
	}
	return p
}

// subsonicResponse is the inner payload of every Subsonic API response,
// wrapped in {"subsonic-response": {...}}.
type subsonicResponse struct {
	Status       string  `json:"status"`
	Version      string  `json:"version"`
	Type         string  `json:"type"`
	ServerVersion string `json:"serverVersion"`
	Error        *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	Artists      map[string]any `json:"artists,omitempty"`
	Artist       map[string]any `json:"artist,omitempty"`
	Album        map[string]any `json:"album,omitempty"`
	AlbumList2   map[string]any `json:"albumList2,omitempty"`
	Playlists    map[string]any `json:"playlists,omitempty"`
	Playlist     map[string]any `json:"playlist,omitempty"`
	Starred2     map[string]any `json:"starred2,omitempty"`
	RandomSongs  map[string]any `json:"randomSongs,omitempty"`
	SearchResult3 map[string]any `json:"searchResult3,omitempty"`
	Song         map[string]any `json:"song,omitempty"`
}

// subsonicEnvelope is the outer JSON wrapper returned by Subsonic servers.
type subsonicEnvelope struct {
	SubsonicResponse *subsonicResponse `json:"subsonic-response"`
}

// doGet performs an HTTP GET to a Subsonic endpoint and returns the parsed
// response envelope. Returns an error for HTTP failures and server errors.
func (c *Client) doGet(endpoint string, params url.Values) (*subsonicResponse, error) {
	u := fmt.Sprintf("%s/rest/%s", c.Server, endpoint)
	resp, err := c.http.Get(u + "?" + params.Encode())
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	var env subsonicEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return nil, fmt.Errorf("json decode: %w", err)
	}
	if env.SubsonicResponse == nil {
		return nil, &SubsonicError{Message: "empty response"}
	}
	if env.SubsonicResponse.Status != "ok" {
		if env.SubsonicResponse.Error != nil {
			return nil, &SubsonicError{Code: env.SubsonicResponse.Error.Code, Message: env.SubsonicResponse.Error.Message}
		}
		return nil, &SubsonicError{Message: "unknown error"}
	}
	return env.SubsonicResponse, nil
}

// Ping tests the server connection.
func (c *Client) Ping() (*subsonicResponse, error) {
	return c.doGet("ping", c.buildParams(nil))
}

// GetArtists returns all artists from the server.
func (c *Client) GetArtists() ([]models.Artist, error) {
	env, err := c.doGet("getArtists", c.buildParams(nil))
	if err != nil {
		return nil, err
	}
	var artists []models.Artist
	if idx, ok := env.Artists["index"].([]any); ok {
		for _, ix := range idx {
			if m, ok := ix.(map[string]any); ok {
				if arr, ok := m["artist"].([]any); ok {
					for _, a := range arr {
						if d, ok := a.(map[string]any); ok {
							var art models.Artist
							art.FromAPI(d)
							artists = append(artists, art)
						}
					}
				}
			}
		}
	}
	return artists, nil
}

// GetArtistAlbums returns all albums for a given artist.
func (c *Client) GetArtistAlbums(artistID string) ([]models.Album, error) {
	env, err := c.doGet("getArtist", c.buildParams(map[string]any{"id": artistID}))
	if err != nil {
		return nil, err
	}
	return parseAlbums(env.Artist, "album"), nil
}

// GetAlbumSongs returns all songs in an album.
func (c *Client) GetAlbumSongs(albumID string) ([]models.Song, error) {
	env, err := c.doGet("getAlbum", c.buildParams(map[string]any{"id": albumID}))
	if err != nil {
		return nil, err
	}
	return parseSongs(env.Album, "song"), nil
}

// GetSong resolves a single track by id.
func (c *Client) GetSong(songID string) (*models.Song, error) {
	env, err := c.doGet("getSong", c.buildParams(map[string]any{"id": songID}))
	if err != nil {
		return nil, err
	}
	if env.Song == nil {
		return nil, nil
	}
	var s models.Song
	s.FromAPI(env.Song)
	return &s, nil
}

// GetAlbumList returns albums by list type (newest, recent, frequent, etc.).
func (c *Client) GetAlbumList(listType string, size, offset int) ([]models.Album, error) {
	env, err := c.doGet("getAlbumList2", c.buildParams(map[string]any{
		"type":   listType,
		"size":   size,
		"offset": offset,
	}))
	if err != nil {
		return nil, err
	}
	return parseAlbums(env.AlbumList2, "album"), nil
}

// GetPlaylists returns all user playlists.
func (c *Client) GetPlaylists() ([]models.Playlist, error) {
	env, err := c.doGet("getPlaylists", c.buildParams(nil))
	if err != nil {
		return nil, err
	}
	var playlists []models.Playlist
	if pls, ok := env.Playlists["playlist"].([]any); ok {
		for _, p := range pls {
			if d, ok := p.(map[string]any); ok {
				var pl models.Playlist
				pl.FromAPI(d)
				playlists = append(playlists, pl)
			}
		}
	}
	return playlists, nil
}

// GetPlaylistSongs returns all songs in a playlist.
func (c *Client) GetPlaylistSongs(playlistID string) ([]models.Song, error) {
	env, err := c.doGet("getPlaylist", c.buildParams(map[string]any{"id": playlistID}))
	if err != nil {
		return nil, err
	}
	return parseSongs(env.Playlist, "entry"), nil
}

// GetStarred returns starred songs.
func (c *Client) GetStarred() ([]models.Song, error) {
	env, err := c.doGet("getStarred2", c.buildParams(nil))
	if err != nil {
		return nil, err
	}
	return parseSongs(env.Starred2, "song"), nil
}

// GetRandomSongs returns random songs.
func (c *Client) GetRandomSongs(size int) ([]models.Song, error) {
	env, err := c.doGet("getRandomSongs", c.buildParams(map[string]any{"size": size}))
	if err != nil {
		return nil, err
	}
	return parseSongs(env.RandomSongs, "song"), nil
}

// GetSongsByAlbums fetches albums by type and flattens their songs into a single list.
func (c *Client) GetSongsByAlbums(listType string, albums int) ([]models.Song, error) {
	albumList, err := c.GetAlbumList(listType, albums, 0)
	if err != nil {
		return nil, err
	}
	var allSongs []models.Song
	for _, a := range albumList {
		songs, err := c.GetAlbumSongs(a.ID)
		if err != nil {
			continue // skip albums that fail
		}
		allSongs = append(allSongs, songs...)
	}
	return allSongs, nil
}

// GetAllSongs fetches every song in the library using paginated search.
func (c *Client) GetAllSongs(maxSongs int) ([]models.Song, error) {
	var songs []models.Song
	page := 500
	for len(songs) < maxSongs {
		env, err := c.doGet("search3", c.buildParams(map[string]any{
			"query":       `""`,
			"artistCount": 0,
			"albumCount":  0,
			"songCount":   page,
			"songOffset":  len(songs),
		}))
		if err != nil {
			return songs, err
		}
		batch := parseSongsFrom(env.SearchResult3, "song")
		songs = append(songs, batch...)
		if len(batch) < page {
			break
		}
	}
	if len(songs) > maxSongs {
		songs = songs[:maxSongs]
	}
	return songs, nil
}

// StreamURL builds a playable stream URL for a song id.
func (c *Client) StreamURL(songID string) string {
	extra := map[string]any{"id": songID}
	if c.MaxBitrate > 0 {
		extra["maxBitRate"] = c.MaxBitrate
	}
	if c.StreamFormat != "" {
		extra["format"] = c.StreamFormat
	}
	return fmt.Sprintf("%s/rest/stream?%s", c.Server, c.buildParams(extra).Encode())
}

// Scrobble sends a play scrobble event to the server.
func (c *Client) Scrobble(songID string, submission bool) error {
	_, err := c.doGet("scrobble", c.buildParams(map[string]any{
		"id":         songID,
		"submission": fmt.Sprintf("%t", submission),
	}))
	return err
}

// SetStar stars or un-stars an item.
func (c *Client) SetStar(itemID, kind string, star bool) error {
	endpoint := "star"
	if !star {
		endpoint = "unstar"
	}
	key := "id"
	switch kind {
	case "album":
		key = "albumId"
	case "artist":
		key = "artistId"
	}
	_, err := c.doGet(endpoint, c.buildParams(map[string]any{key: itemID}))
	return err
}

// CreatePlaylist creates a new playlist with the given name and song ids.
func (c *Client) CreatePlaylist(name string, songIDs []string) error {
	params := map[string]any{"name": name}
	for i, id := range songIDs {
		params[fmt.Sprintf("songId[%d]", i)] = id
	}
	_, err := c.doGet("createPlaylist", c.buildParams(params))
	return err
}

// ── cover art ─────────────────────────────────────────────────────

// CachedArt returns the path to a cached cover art file if it exists.
func (c *Client) CachedArt(coverID string, size int) string {
	name := fmt.Sprintf("%s-%d", strings.ReplaceAll(coverID, "/", "_"), size)
	path := filepath.Join(c.artDir, name)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

// CoverArt fetches a cover art image and caches it locally.
// Navidrome serves WebP by default; JPEG and PNG also supported.
func (c *Client) CoverArt(coverID string, size int) (string, error) {
	name := fmt.Sprintf("%s-%d", strings.ReplaceAll(coverID, "/", "_"), size)
	path := filepath.Join(c.artDir, name)
	if _, err := os.Stat(path); err == nil {
		log.Printf("[cover] CoverArt: cache hit coverID=%s path=%s", coverID, path)
		return path, nil
	}
	params := c.buildParams(map[string]any{"id": coverID, "size": size})
	u := fmt.Sprintf("%s/rest/getCoverArt?%s", c.Server, params.Encode())
	log.Printf("[cover] CoverArt: fetching coverID=%s size=%d", coverID, size)
	resp, err := c.http.Get(u)
	if err != nil {
		log.Printf("[cover] CoverArt: http error coverID=%s err=%v", coverID, err)
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("[cover] CoverArt: http %d coverID=%s", resp.StatusCode, coverID)
		return "", fmt.Errorf("http %d fetching cover art", resp.StatusCode)
	}
	ct := resp.Header.Get("content-type")
	log.Printf("[cover] CoverArt: response coverID=%s content-type=%s", coverID, ct)
	if strings.HasPrefix(ct, "application/json") || strings.HasPrefix(ct, "text/xml") {
		var env subsonicResponse
		json.NewDecoder(resp.Body).Decode(&env)
		if env.Error != nil {
			log.Printf("[cover] CoverArt: API error coverID=%s code=%d msg=%s", coverID, env.Error.Code, env.Error.Message)
			return "", &SubsonicError{Code: env.Error.Code, Message: env.Error.Message}
		}
		log.Printf("[cover] CoverArt: no cover art for coverID=%s", coverID)
		return "", &SubsonicError{Message: "no cover art"}
	}
	os.MkdirAll(c.artDir, 0755)
	tmp := path + ".part"
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	log.Printf("[cover] CoverArt: downloaded coverID=%s bytes=%d", coverID, len(data))
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return "", err
	}
	os.Rename(tmp, path)
	log.Printf("[cover] CoverArt: cached coverID=%s path=%s", coverID, path)
	return path, nil
}

// ── audio cache ──────────────────────────────────────────────────

// audioPath returns the file path for a cached audio track.
func (c *Client) audioPath(songID string) string {
	return filepath.Join(c.audioDir, strings.ReplaceAll(songID, "/", "_"))
}

// CachedStream returns the path to a locally cached audio track, or "".
func (c *Client) CachedStream(songID string) string {
	path := c.audioPath(songID)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

// DownloadSong downloads the original-format audio file for a given song id
// and caches it locally. Idempotent: an already-cached song returns instantly.
func (c *Client) DownloadSong(songID string) (string, error) {
	path := c.audioPath(songID)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	// Try download endpoint first, then stream as fallback.
	data, err := c.fetchAudio("download", songID)
	if err != nil {
		var err2 error
		data, err2 = c.fetchAudio("stream", songID)
		if err2 != nil {
			return "", fmt.Errorf("download failed: %v / %v", err, err2)
		}
	}
	os.MkdirAll(c.audioDir, 0755)
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return "", err
	}
	os.Rename(tmp, path)
	return path, nil
}

// fetchAudio performs an HTTP GET to an audio endpoint, returning the raw bytes.
func (c *Client) fetchAudio(endpoint, songID string) ([]byte, error) {
	u := fmt.Sprintf("%s/rest/%s?%s", c.Server, endpoint, c.buildParams(map[string]any{"id": songID}).Encode())
	resp, err := c.http.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	ct := resp.Header.Get("content-type")
	if strings.HasPrefix(ct, "application/json") {
		return nil, fmt.Errorf("json error response")
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	// Reject truncated bodies: compare against Content-Length.
	cl := resp.Header.Get("content-length")
	enc := resp.Header.Get("content-encoding")
	if cl != "" && (enc == "" || enc == "identity") {
		var expected int
		if n, _ := fmt.Sscanf(cl, "%d", &expected); n == 1 && len(data) != expected {
			return nil, fmt.Errorf("truncated response: got %d, expected %d bytes", len(data), expected)
		}
	}
	return data, nil
}

// ── helpers ──────────────────────────────────────────────────────

func parseSongs(parent map[string]any, key string) []models.Song {
	if parent == nil {
		return nil
	}
	return parseSongsFrom(parent, key)
}

func parseSongsFrom(parent map[string]any, key string) []models.Song {
	if parent == nil {
		return nil
	}
	raw, _ := parent[key].([]any)
	var songs []models.Song
	for _, item := range raw {
		if d, ok := item.(map[string]any); ok {
			var s models.Song
			s.FromAPI(d)
			songs = append(songs, s)
		}
	}
	return songs
}

func parseAlbums(parent map[string]any, key string) []models.Album {
	if parent == nil {
		return nil
	}
	raw, _ := parent[key].([]any)
	var albums []models.Album
	for _, item := range raw {
		if d, ok := item.(map[string]any); ok {
			var a models.Album
			a.FromAPI(d)
			albums = append(albums, a)
		}
	}
	return albums
}

// JSON helpers used by models and API for consistent serialization.
func ToJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
