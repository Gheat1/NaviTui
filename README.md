<div align="center">

# ♪ NaviTui

**A keyboard-driven terminal player for [Navidrome](https://www.navidrome.org/) and Subsonic-compatible servers.**

Cover art in the terminal · playback through mpv · playlists and queues ·
multiple servers · a touch-friendly layout for Termux

<img src="assets/screenshot-main-0.png" alt="NaviTui with the library on the left, playlist in the middle and queue on the right" width="100%">

[![license](https://img.shields.io/badge/license-GPL--3.0--or--later-blue)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8)](https://go.dev/)
[![built with Bubble Tea](https://img.shields.io/badge/built%20with-Bubble%20Tea-5a3fd6)](https://github.com/charmbracelet/bubbletea)
[![playback](https://img.shields.io/badge/playback-mpv-e8a33d)](https://mpv.io/)

</div>

---

## contents

- [Why NaviTui](#why-navitui)
- [Screenshots](#screenshots)
- [Features](#features)
- [Install](#install)
- [First run](#first-run)
- [Keybindings](#keybindings)
- [Configuration](#configuration)
- [How it works](#how-it-works)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [License](#license)
- [Acknowledgements](#acknowledgements)

---

## Why NaviTui

Open **recently added**, pick the first song you want to hear, and press
**Enter**. NaviTui puts the whole list in your queue and starts at that song.
While it plays, you can browse another playlist and press **A** to slip a
track in next.

The Go rewrite keeps that songs-first workflow on smaller screens. Narrow
the terminal and the three panes turn into four tabs. Your queue stays with
you as you switch between the library and what's playing.

---

## Screenshots

<div align="center">

**Playlist view — browse tracks while keeping the queue in sight**

<img src="assets/screenshot-main-1.png" alt="NaviTui showing playlist artwork above the track list and the current queue alongside it" width="80%">

</div>

---

## Features

### Songs-first library

- Jump between **all tracks**, **recently added**, **recently played**,
  **most played**, **starred** and your playlists.
- Choose **shuffle everything** when you want the player to pick.
- Save several server profiles and switch with `Ctrl+G`.

### Playback and queue

- Append a track, play it next, or move it up and down the queue.
- Seek in five- or thirty-second steps, change speed, or set a sleep timer.
- Press `z` for **Zen mode**. Press `Esc` to return to the library.

### On a phone

Below **120 columns**, use `1`–`4` or tap **Library**, **Tracks**, **Queue**
and **Now**. Tap a song to start playback, then use the bottom bar to
pause, skip, seek or adjust the volume.

---

## Install

You'll need **Go 1.25 or newer**, **Git**, the **mpv** executable on your
`PATH`, and access to a Navidrome or Subsonic-compatible server.

Install mpv with `brew install mpv` on macOS or `sudo apt install mpv` on
Debian and Ubuntu. On Android, open [Termux](https://termux.dev/) and run
`pkg install golang git mpv`.

### Build from source

```sh
git clone https://github.com/Gheat1/NaviTui.git
cd NaviTui
go build -o build/navitui ./cmd/navitui
./build/navitui
```

Already in the checkout? Start at the `go build` line. To put the command
in your Go binary directory, run `go install ./cmd/navitui`.

---

## First run

**Upgrading from the Python version?** Back up your NaviTui configuration
directory first. Both versions use `player.toml`, and saving a server profile
in the Go version rewrites that file. Settings specific to the Python player
may be lost.

1. Press `Ctrl+G` to open the server list, then `a` to add a server.
2. Enter a profile name, server URL, username and password. Use `Tab` to
   move through the fields. Leave TLS verification enabled.
3. Press `Enter` on the last option to save, then `Enter` again to connect
   to the highlighted profile.
4. Choose a view or playlist, press `Enter`, then pick a song and press
   `Enter` to play it.

---

## Keybindings

Press `?` for help in the desktop layout.

| Key | Action | Key | Action |
| --- | --- | --- | --- |
| `j` / `k` | Down / up | `h` / `l` | Previous / next panel |
| `gg` / `G` | First / last row | `Enter` | Open or play |
| `Space` | Play / pause | `n` / `b` | Next / previous track |
| `←` / `→` | Seek 5 seconds | `Shift+←` / `Shift+→` | Seek 30 seconds |
| `-` / `+` | Volume down / up | `m` | Mute |
| `s` | Shuffle | `r` | Cycle repeat modes |
| `>` | Cycle speed | `<` | Cycle sleep timer |
| `a` / `A` | Append / play next | `x` / `X` | Remove / clear queue |
| `Ctrl+↑` / `Ctrl+↓` | Move queue entry | `z` | Toggle Zen mode |
| `Ctrl+G` | Manage servers | `q` | Quit |

---

## Configuration

NaviTui creates `~/.config/navitui/player.toml` on first launch. If you set
`XDG_CONFIG_HOME`, look in `$XDG_CONFIG_HOME/navitui/` instead.

Use the server list to manage profiles. Each saved profile includes a
username, salt and authentication token. Keep the file private and leave
it out of bug reports. Restart NaviTui after editing settings by hand.

---

## How it works

[Bubble Tea](https://github.com/charmbracelet/bubbletea) handles keyboard,
mouse and resize events. NaviTui draws the cover art with terminal blocks,
so it works without a terminal graphics protocol. The player runs **mpv**
as a separate process and sends playback commands over a local socket.

---

## Troubleshooting

- **No sound?** Run `mpv --version` in the same shell you use for NaviTui.
  If the command is missing, install mpv and restart the player.
- **Empty library?** Press `Ctrl+G`, select your profile and press `Enter`.
  Check the connection message and the server URL.
- **Seeing tabs instead of panels?** Widen the terminal to at least
  120 columns to bring back the desktop layout.

---

## Development

```sh
go test ./...
go vet ./...
./build.sh local     # current platform
./build.sh all       # macOS and Linux
./build.sh termux    # Linux arm64 for Termux
```

Builds land in `build/`. Start in [cmd/navitui](cmd/navitui) for the entry
point, [internal/app](internal/app) for the interface and layout tests,
[internal/api](internal/api) for server requests, and
[internal/player](internal/player) for mpv control.

---

## License

[**GPL-3.0-or-later**](LICENSE) — made by [@Gheat1](https://github.com/Gheat1).

Releases up to **0.3.0** were MIT; from **0.4.0** NaviTui is GPL, so derivatives
stay open source and keep their notices. (Copies of the earlier MIT releases
remain MIT — that can't be retracted — but everything current is copyleft.)

---

## Acknowledgements

Thanks to [Navidrome](https://www.navidrome.org/) and the
[Subsonic API](https://www.subsonic.org/pages/api.jsp) for the music library,
[mpv](https://mpv.io/) for playback, and the teams behind
[Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Bubbles](https://github.com/charmbracelet/bubbles) and
[Lip Gloss](https://github.com/charmbracelet/lipgloss) for the terminal UI.

<div align="center">

*If NaviTui makes your library feel like yours again, drop it a ⭐.*

</div>
