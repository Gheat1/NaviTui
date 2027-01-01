#!/usr/bin/env bash
set -euo pipefail

# ── helpers ────────────────────────────────────────────────────────────
red='\033[0;31m'; green='\033[0;32m'; yellow='\033[0;33m'; nc='\033[0m'

info()  { echo -e "${green}•${nc} $1"; }
warn()  { echo -e "${yellow}•${nc} $1"; }
err()   { echo -e "${red}•${nc} $1" >&2; }

# ── version ───────────────────────────────────────────────────────────
# Prefer the most recent annotated tag; fall back to the commit hash.
VERSION=$(git describe --tags --always --dirty 2>/dev/null || echo "v0.0.0-dev")
DATE=$(date +%Y%m%d)
LDFLAGS="-X main.Version=${VERSION}"

# ── output dir ────────────────────────────────────────────────────────
OUT="build"
mkdir -p "$OUT"

# ── platform matrix ────────────────────────────────────────────────────
PLATFORMS=(
  "darwin/amd64"
  "darwin/arm64"
  "linux/amd64"
  "linux/arm64"
  "linux/arm"
)

BINARIES=(
  "cmd/navitui/main.go:navitui"
)

build_all() {
  info "building ${VERSION} for ${#PLATFORMS[@]} platforms, ${#BINARIES[@]} binaries…"

  for entry in "${BINARIES[@]}"; do
    src="${entry%%:*}"
    name="${entry##*:}"

    for pair in "${PLATFORMS[@]}"; do
      GOOS="${pair%/*}"
      GOARCH="${pair#*/}"

      ext=""
      [ "$GOOS" = "windows" ] && ext=".exe"

      target="${OUT}/${name}_${VERSION}_${DATE}_${GOOS}_${GOARCH}${ext}"

      info "  ${name} ${GOOS}/${GOARCH} → ${target}"

      GOOS="$GOOS" GOARCH="$GOARCH" CGO_ENABLED=0 \
        go build -ldflags "$LDFLAGS" -trimpath -o "$target" "$src"
    done
  done

  info "done — ${OUT}/"
  ls -lh "$OUT"
}

# ── local build (no cross-compile) ────────────────────────────────────
build_local() {
  info "building ${VERSION} for local platform…"

  go build -ldflags "$LDFLAGS" -trimpath -o "${OUT}/navitui_${VERSION}_${DATE}" ./cmd/navitui/

  info "done — ${OUT}/"
  ls -lh "$OUT"
}

# ── termux build (Android phone) ──────────────────────────────────────
build_termux() {
  info "building ${VERSION} for Termux (linux/arm64)…"

  target="${OUT}/navitui_${VERSION}_${DATE}_termux_arm64"

  GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
    go build -ldflags "$LDFLAGS" -trimpath -o "$target" ./cmd/navitui/

  info "done — ${target}"
  info "copy it to your phone with: scp ${target} termux:/sdcard/"
  info "or build on-device instead:  pkg install golang mpv && go build ./cmd/navitui"
  ls -lh "$target"
}

# ── dispatch ───────────────────────────────────────────────────────────
case "${1:-}" in
  local)  shift; build_local "$@";;
  all)    shift; build_all "$@";;
  termux) shift; build_termux "$@";;
  *)
    echo "usage: $0 {local|all|termux}"
    echo ""
    echo "  local   build for the current platform only (fast)"
    echo "  all     cross-compile for darwin/linux amd64/arm64 + linux/arm"
    echo "  termux  build a linux/arm64 binary for Android/Termux"
    exit 1
    ;;
esac
