"""Lyrics lookup, local cache, and LRC helpers.

When the server has no lyrics for a track, the finder falls back to external
sources (LRCLIB, then NetEase) matched on artist/title/album/duration. Results
are cached as small JSON files under the app cache dir so a found lyric renders
instantly next time and works offline.

The synced form is stored as (start_seconds, text) pairs, the same shape the
UI already consumes; `parse_lrc`/`to_lrc` convert between that and LRC text.
"""

from __future__ import annotations

import json
import re
from pathlib import Path

import httpx

# LRCLIB asks clients to send an identifying User-Agent.
_UA = "NaviTui (https://github.com/Gheat1/NaviTui)"
_GET = "https://lrclib.net/api/get"
_SEARCH = "https://lrclib.net/api/search"

# [mm:ss.xx] or [mm:ss.xxx] or [mm:ss]
_LRC_LINE = re.compile(r"^\s*\[(\d+):(\d{2})(?:\.(\d{1,3}))?\]\s?(.*)$")


def parse_lrc(text: str) -> list[tuple[float, str]] | None:
    """Parse an LRC string into sorted (start_seconds, text) pairs.

    Returns None when no timed lines are found so callers can fall back to
    plain lyrics instead of showing an empty synced view.
    """
    lines: list[tuple[float, str]] = []
    for raw in (text or "").splitlines():
        match = _LRC_LINE.match(raw)
        if not match:
            continue
        minutes = int(match.group(1))
        seconds = int(match.group(2))
        frac = match.group(3) or "0"
        # .x = tenths, .xx = hundredths, .xxx = milliseconds
        start = minutes * 60 + seconds + int(frac) / (10 ** len(frac))
        lines.append((start, match.group(4)))
    if not lines:
        return None
    lines.sort(key=lambda line: line[0])
    return lines


def to_lrc(synced: list[tuple[float, str]]) -> str:
    """Format (start_seconds, text) pairs as an LRC string."""
    out: list[str] = []
    for start, text in synced:
        total = max(0.0, float(start))
        minutes = int(total // 60)
        seconds = total - minutes * 60
        out.append(f"[{minutes:02d}:{seconds:05.2f}] {text}")
    return "\n".join(out) + ("\n" if out else "")


def _safe_id(song_id: str) -> str:
    return "".join(ch if ch.isalnum() or ch in "-_" else "_" for ch in str(song_id))


def _cache_path(cache_dir: Path, song_id: str) -> Path:
    return cache_dir / "lyrics" / f"{_safe_id(song_id)}.json"


def _lrc_path(cache_dir: Path, song_id: str) -> Path:
    return cache_dir / "lyrics" / f"{_safe_id(song_id)}.lrc"


def load_cached(cache_dir: Path, song_id: str) -> tuple[str, list[tuple[float, str]] | None] | None:
    """Return (plain, synced) from the local cache, or None on a miss."""
    path = _cache_path(cache_dir, song_id)
    try:
        data = json.loads(path.read_text())
    except Exception:
        data = None
    if isinstance(data, dict):
        plain = data.get("plain") or ""
        synced = None
        synced_raw = data.get("synced") or []
        if isinstance(synced_raw, list) and synced_raw:
            try:
                synced = [(float(start), str(text)) for start, text in synced_raw]
            except Exception:
                synced = None
        if plain or synced:
            return plain, synced
    # fall back to a plain .lrc file (e.g. maker output)
    try:
        lrc = _lrc_path(cache_dir, song_id).read_text()
    except Exception:
        return None
    synced = parse_lrc(lrc)
    plain = "\n".join(text for _, text in synced) if synced else lrc.strip()
    if not plain and not synced:
        return None
    return plain, synced


def save_cached(
    cache_dir: Path,
    song_id: str,
    plain: str,
    synced: list[tuple[float, str]] | None,
) -> None:
    """Persist lyrics for a song; best-effort (a cache write never breaks play)."""
    path = _cache_path(cache_dir, song_id)
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        payload = {
            "plain": plain or "",
            "synced": [[start, text] for start, text in (synced or [])],
        }
        path.write_text(json.dumps(payload, ensure_ascii=False))
        if synced:
            _lrc_path(cache_dir, song_id).write_text(to_lrc(synced))
    except Exception:
        return


def _pick(payload: dict) -> tuple[str, list[tuple[float, str]] | None]:
    plain = (payload.get("plainLyrics") or "").strip()
    synced = parse_lrc(payload.get("syncedLyrics") or "")
    # keep plain text around even when we have synced lines (maker/fallback)
    if not plain and synced:
        plain = "\n".join(text for _, text in synced)
    return plain, synced


def _norm(text: str) -> str:
    return " ".join((text or "").casefold().split())


def _duration_delta(item_dur: int, duration: int) -> int | None:
    if not duration or not item_dur:
        return None
    return abs(item_dur - duration)


async def fetch_lrclib(
    artist: str,
    title: str,
    album: str = "",
    duration: int = 0,
) -> tuple[str, list[tuple[float, str]] | None]:
    """Fetch lyrics from LRCLIB. Returns ("", None) when nothing matches.

    Tries the exact /api/get first (best match), then falls back to /api/search
    (q + fielded) and picks the closest-duration result, preferring synced.
    """
    params = {
        "artist_name": artist,
        "track_name": title,
        "album_name": album,
        "duration": duration,
    }
    headers = {"User-Agent": _UA}
    try:
        async with httpx.AsyncClient(timeout=10, follow_redirects=True, headers=headers) as http:
            resp = await http.get(_GET, params=params)
            if resp.status_code == 200:
                plain, synced = _pick(resp.json())
                if plain or synced:
                    return plain, synced

            # fall back to search when the exact get misses (e.g. duration drift)
            results: list[dict] = []
            seen: set[int] = set()
            for search_params in (
                {"q": f"{artist} {title}".strip()},
                {"artist_name": artist, "track_name": title},
            ):
                resp = await http.get(_SEARCH, params=search_params)
                if resp.status_code != 200:
                    continue
                payload = resp.json() or []
                if isinstance(payload, list):
                    for item in payload:
                        if not isinstance(item, dict):
                            continue
                        item_id = item.get("id")
                        if isinstance(item_id, int):
                            if item_id in seen:
                                continue
                            seen.add(item_id)
                        results.append(item)
    except Exception:
        return "", None

    if not results:
        return "", None

    # prefer the closest duration match that actually has lyrics
    want_artist = _norm(artist)
    want_title = _norm(title)
    best = None
    best_score = None
    for item in results:
        plain, synced = _pick(item)
        if not plain and not synced:
            continue
        item_dur = int(item.get("duration") or 0)
        delta = _duration_delta(item_dur, duration)
        score = delta if delta is not None else 30
        # mild name sanity check so a wildly wrong hit doesn't win on duration
        name = _norm(item.get("trackName") or item.get("name") or "")
        item_artist = _norm(item.get("artistName") or "")
        if want_title and name and want_title not in name and name not in want_title:
            score += 40
        if want_artist and item_artist and want_artist not in item_artist and item_artist not in want_artist:
            score += 40
        # strong preference for synced lyrics
        if synced:
            score -= 100
        # reject only wildly off-duration matches when we know both durations
        if delta is not None and delta > 30 and score > 0:
            continue
        if best_score is None or score < best_score:
            best_score = score
            best = (plain, synced)

    # if strict duration gate dropped everything, take the best name/synced match
    if best is None:
        for item in results:
            plain, synced = _pick(item)
            if not plain and not synced:
                continue
            name = _norm(item.get("trackName") or item.get("name") or "")
            item_artist = _norm(item.get("artistName") or "")
            score = 0
            if want_title and name and want_title not in name and name not in want_title:
                score += 40
            if want_artist and item_artist and want_artist not in item_artist and item_artist not in want_artist:
                score += 40
            if synced:
                score -= 100
            if best_score is None or score < best_score:
                best_score = score
                best = (plain, synced)
    return best if best is not None else ("", None)


_NETEASE_SEARCH = "https://music.163.com/api/search/get"
_NETEASE_LYRIC = "https://music.163.com/api/song/lyric"


async def fetch_netease(
    artist: str,
    title: str,
    duration: int = 0,
) -> tuple[str, list[tuple[float, str]] | None]:
    """Fetch lyrics from NetEase Cloud Music. Returns ("", None) on miss."""
    query = " ".join(part for part in (artist, title) if part).strip()
    if not query:
        return "", None
    headers = {"User-Agent": _UA}
    try:
        async with httpx.AsyncClient(timeout=10, follow_redirects=True, headers=headers) as http:
            resp = await http.get(
                _NETEASE_SEARCH,
                params={"s": query, "type": "1", "limit": 5, "offset": 0},
            )
            if resp.status_code != 200:
                return "", None
            songs = ((resp.json() or {}).get("result") or {}).get("songs") or []
            if not isinstance(songs, list):
                return "", None

            want_artist = _norm(artist)
            want_title = _norm(title)
            best_song = None
            best_score = None
            for song in songs:
                if not isinstance(song, dict):
                    continue
                name = _norm(song.get("name") or "")
                artists = song.get("artists") or []
                item_artist = ""
                if isinstance(artists, list):
                    item_artist = _norm(", ".join(a.get("name", "") for a in artists if isinstance(a, dict)))
                score = 0
                if want_title and name and want_title not in name and name not in want_title:
                    score += 40
                if want_artist and item_artist and want_artist not in item_artist and item_artist not in want_artist:
                    score += 40
                dur = int(song.get("duration") or 0) // 1000
                delta = _duration_delta(dur, duration)
                if delta is not None:
                    score += delta
                    if delta > 30:
                        continue
                if best_score is None or score < best_score:
                    best_score = score
                    best_song = song
            if not isinstance(best_song, dict) or not best_song.get("id"):
                return "", None

            resp = await http.get(
                _NETEASE_LYRIC,
                params={"id": best_song["id"], "lv": "-1", "kv": "-1", "tv": "-1"},
            )
            if resp.status_code != 200:
                return "", None
            lrc = ((resp.json() or {}).get("lrc") or {}).get("lyric") or ""
    except Exception:
        return "", None

    synced = parse_lrc(lrc)
    plain = "\n".join(text for _, text in synced) if synced else ""
    if not plain and not synced:
        return "", None
    return plain, synced


async def fetch_lyrics(
    artist: str,
    title: str,
    album: str = "",
    duration: int = 0,
) -> tuple[str, list[tuple[float, str]] | None]:
    """Fetch lyrics from external sources (LRCLIB, then NetEase)."""
    plain, synced = await fetch_lrclib(artist, title, album, duration)
    if plain or synced:
        return plain, synced
    return await fetch_netease(artist, title, duration)
