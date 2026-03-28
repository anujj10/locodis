#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-${VERSION:-v1.0.0}}"
OUT_DIR="${2:-dist/release/${VERSION}}"

mkdir -p "$OUT_DIR"

build() {
  local goos="$1"
  local goarch="$2"
  local name="$3"
  local output="$OUT_DIR/$name"

  if [ "$goos" = "windows" ]; then
    output="${output}.exe"
  fi

  GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o "$output" \
    ./cmd/locodis
}

build darwin amd64 locodis-darwin-amd64
build darwin arm64 locodis-darwin-arm64
build linux amd64 locodis-linux-amd64
build windows amd64 locodis-windows-amd64

if command -v sha256sum >/dev/null 2>&1; then
  sha256sum "$OUT_DIR"/locodis-* > "$OUT_DIR/checksums.txt"
else
  shasum -a 256 "$OUT_DIR"/locodis-* > "$OUT_DIR/checksums.txt"
fi
