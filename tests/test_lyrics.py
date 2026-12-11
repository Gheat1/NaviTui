from __future__ import annotations

from pathlib import Path

from navitui import lyrics


def test_parse_lrc_and_roundtrip() -> None:
    lrc = "[00:01.00] first\n[00:02.50] second\n[01:03.00] third\n"
    synced = lyrics.parse_lrc(lrc)
    assert synced == [(1.0, "first"), (2.5, "second"), (63.0, "third")]
    # round trip keeps timing/text
    again = lyrics.parse_lrc(lyrics.to_lrc(synced))
    assert again is not None
    assert [(round(t, 2), s) for t, s in again] == [(1.0, "first"), (2.5, "second"), (63.0, "third")]


def test_parse_lrc_rejects_plain() -> None:
    assert lyrics.parse_lrc("just some words\nno timestamps") is None


def test_cache_roundtrip(tmp_path: Path) -> None:
    cache = tmp_path / "cache"
    synced = [(0.0, "hello"), (5.2, "world")]
    lyrics.save_cached(cache, "song/1", "hello\nworld", synced)
    loaded = lyrics.load_cached(cache, "song/1")
    assert loaded is not None
    plain, got_synced = loaded
    assert plain == "hello\nworld"
    assert got_synced == synced
    # maker/finder also writes a portable .lrc file
    lrc_path = cache / "lyrics" / "song_1.lrc"
    assert lrc_path.exists()
    assert "[00:00.00] hello" in lrc_path.read_text()
    # miss
    assert lyrics.load_cached(cache, "nope") is None
