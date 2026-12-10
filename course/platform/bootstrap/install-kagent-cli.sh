#!/usr/bin/env bash
# Installs the pinned kagent CLI for this machine. An older CLI (0.7.x) cannot talk to the Platform.
# Version and SHA-256 come from platform-lock.json; the binary comes from the kagent GitHub release.
# Usage:  ./bootstrap/install-kagent-cli.sh              # into ~/.local/bin
#         INSTALL_DIR=/usr/local/bin ./bootstrap/install-kagent-cli.sh
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOCK="$ROOT/platform-lock.json"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "error: unsupported architecture $(uname -m)" >&2; exit 1 ;;
esac
version="$(jq -er .kagentCli.version "$LOCK")"
want="$(jq -er --arg p "$os-$arch" '.kagentCli.sha256[$p]' "$LOCK")" \
  || { echo "error: no kagent CLI checksum for $os-$arch in platform-lock.json" >&2; exit 1; }
sha() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }

target="$INSTALL_DIR/kagent"
if [[ -x "$target" && "$(sha "$target")" == "$want" ]]; then
  echo "kagent CLI $version is already in $INSTALL_DIR"
else
  tmp="$(mktemp)"; trap 'rm -f "$tmp"' EXIT
  curl -fsSL --retry 3 --connect-timeout 15 --max-time 300 -o "$tmp" "https://github.com/kagent-dev/kagent/releases/download/$version/kagent-$os-$arch"
  got="$(sha "$tmp")"
  [[ "$got" == "$want" ]] || { echo "error: checksum mismatch for kagent-$os-$arch: got $got, want $want" >&2; exit 1; }
  mkdir -p "$INSTALL_DIR"
  install -m 0755 "$tmp" "$target"
  echo "installed kagent CLI $version to $target"
fi
case ":$PATH:" in *":$INSTALL_DIR:"*) ;; *) echo "note: $INSTALL_DIR is not on your PATH; add it in front of any other kagent" ;; esac
first="$(command -v kagent || true)"
if [[ -n "$first" && "$first" != "$target" ]]; then
  echo "note: 'kagent' on your PATH is $first, not $target; put $INSTALL_DIR first or remove the other one"
fi
