#!/usr/bin/env bash
# 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
# ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
# ZeroRoute single-line installer: detects OS/arch, downloads the latest
# release binary from GitHub, installs it, and prints next steps.
#
#   curl -fsSL https://raw.githubusercontent.com/opixxme/zeroroute/main/install.sh | bash
#
# Env overrides: VERSION (e.g. v1.9.2, default: latest), BINDIR (default:
# /usr/local/bin, falls back to ~/.local/bin).
set -euo pipefail

REPO="${REPO:-opixxme/zeroroute}"
VERSION="${VERSION:-latest}"
BINDIR="${BINDIR:-/usr/local/bin}"

info()  { printf '\033[1;32m[ZeroRoute]\033[0m %s\n' "$*"; }
warn()  { printf '\033[1;33m[ZeroRoute]\033[0m %s\n' "$*" >&2; }
fatal() { printf '\033[1;31m[ZeroRoute]\033[0m %s\n' "$*" >&2; exit 1; }

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$OS" in
  linux|darwin) ;;
  *) fatal "unsupported OS: $OS (Linux and macOS only; Windows: download the .exe from https://github.com/$REPO/releases/latest)" ;;
esac
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) fatal "unsupported architecture: $ARCH (amd64/arm64 only)" ;;
esac

ASSET="zrouterx-${OS}-${ARCH}"
# The release asset keeps its zrouterx-* name (CI, the updater, and
# scoreArchiveEntry all match it), but it is installed as `zrouterx` — the
# name binaryName() reports and the service backends write into their units.
if [ "$VERSION" = "latest" ]; then
  URL="https://github.com/${REPO}/releases/latest/download/${ASSET}"
else
  URL="https://github.com/${REPO}/releases/download/${VERSION}/${ASSET}"
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
info "downloading $URL ..."
curl -fsSL --retry 3 -o "$TMP/zrouterx" "$URL" \
  || fatal "download failed — check https://github.com/$REPO/releases"
chmod +x "$TMP/zrouterx"

if [ -w "$BINDIR" ]; then
  mv "$TMP/zrouterx" "$BINDIR/zrouterx"
else
  warn "$BINDIR not writable, trying sudo (or set BINDIR=\$HOME/.local/bin)"
  sudo mv "$TMP/zrouterx" "$BINDIR/zrouterx"
fi
trap - EXIT

info "installed to $BINDIR/zrouterx"
"$BINDIR/zrouterx" version || true
echo
info "start it with:"
echo "       zrouterx"
echo "Dashboard: http://localhost:20128 (defaults: port 20128, data ~/.9router)"
