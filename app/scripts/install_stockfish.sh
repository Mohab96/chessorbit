#!/usr/bin/env bash
# Install an official Stockfish build into ~/.local/bin (no root needed).
# Usage: scripts/install_stockfish.sh [release-tag]   (default: sf_17.1)
# Picks the ubuntu x86-64 AVX2 build; see github.com/official-stockfish/Stockfish/releases
# for other architectures.
set -euo pipefail

VER="${1:-sf_17.1}"
DEST="${HOME}/.local/bin"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

URL="https://github.com/official-stockfish/Stockfish/releases/download/${VER}/stockfish-ubuntu-x86-64-avx2.tar"
echo "downloading $URL"
curl -fL --retry 3 -o "$TMP/sf.tar" "$URL"
tar -xf "$TMP/sf.tar" -C "$TMP"

mkdir -p "$DEST"
bin="$(find "$TMP" -type f -name stockfish -perm -u+x | head -1)"
[ -n "$bin" ] || { echo "no stockfish binary found in archive"; exit 1; }
install -m 0755 "$bin" "$DEST/stockfish"

echo "installed $DEST/stockfish:"
printf 'uci\nquit\n' | "$DEST/stockfish" | head -1
