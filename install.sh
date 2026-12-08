#!/bin/sh
# Install or update gitree from its GitHub releases.
#
#   curl -fsSL https://raw.githubusercontent.com/nogo/gitree/main/install.sh | sh
#
# Run it again to update. It does nothing when the installed version is current.
#
# Environment:
#   GITREE_VERSION      tag to install, e.g. v0.5.0 (default: latest release)
#   GITREE_INSTALL_DIR  target directory (default: where gitree already is, else ~/.local/bin)
#
# Supports macOS and Linux on amd64 and arm64. Needs curl and tar.

set -eu

REPO="nogo/gitree"

say() { printf '%s\n' "$*"; }
die() { printf 'gitree install: %s\n' "$*" >&2; exit 1; }

command -v curl >/dev/null 2>&1 || die "curl is required"
command -v tar >/dev/null 2>&1 || die "tar is required"

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) die "unsupported OS $(uname -s); download from https://github.com/$REPO/releases" ;;
esac

case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) die "unsupported architecture $(uname -m)" ;;
esac

# Resolve "latest" through the release redirect, not the API: no rate limit.
tag="${GITREE_VERSION:-}"
if [ -z "$tag" ]; then
  url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest") ||
    die "cannot reach GitHub"
  tag="${url##*/}"
  case "$tag" in v*) ;; *) die "cannot determine the latest release" ;; esac
fi
version="${tag#v}"

# Update in place when gitree is already installed, so the PATH entry stays valid.
dir="${GITREE_INSTALL_DIR:-}"
if [ -z "$dir" ]; then
  existing=$(command -v gitree 2>/dev/null || true)
  if [ -n "$existing" ]; then dir=$(dirname "$existing"); else dir="$HOME/.local/bin"; fi
fi

# `gitree --version` prints "gitree v0.5.0 (abc1234)".
current=""
if [ -x "$dir/gitree" ]; then
  current=$("$dir/gitree" --version 2>/dev/null | awk '{print $2}') || current=""
fi

if [ "$current" = "$tag" ]; then
  say "gitree $tag is already installed in $dir"
  exit 0
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

archive="gitree_${version}_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/download/$tag"
say "Downloading gitree $tag for $os/$arch"
curl -fsSL -o "$tmp/$archive" "$base/$archive" || die "download failed: $base/$archive"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" || die "download failed: $base/checksums.txt"

# Refuse to install anything whose checksum does not match the release.
expected=$(awk -v f="$archive" '$2 == f {print $1}' "$tmp/checksums.txt")
[ -n "$expected" ] || die "$archive is not listed in checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$archive" | awk '{print $1}')
else
  actual=$(shasum -a 256 "$tmp/$archive" | awk '{print $1}')
fi
[ "$actual" = "$expected" ] || die "checksum mismatch for $archive"

tar -xzf "$tmp/$archive" -C "$tmp" gitree

# Use sudo only when the target directory is not writable, e.g. /usr/local/bin.
sudo=""
mkdir -p "$dir" 2>/dev/null || true
if [ ! -w "$dir" ]; then
  command -v sudo >/dev/null 2>&1 || die "$dir is not writable; set GITREE_INSTALL_DIR"
  say "$dir is not writable, using sudo"
  sudo="sudo"
  $sudo mkdir -p "$dir"
fi

# Copy next to the target, then rename: a running gitree is never half-overwritten.
$sudo cp "$tmp/gitree" "$dir/.gitree.new"
$sudo chmod 755 "$dir/.gitree.new"
$sudo mv -f "$dir/.gitree.new" "$dir/gitree"

if [ -n "$current" ]; then
  say "Updated gitree $current -> $tag in $dir"
else
  say "Installed gitree $tag in $dir"
fi

case ":$PATH:" in
  *":$dir:"*) ;;
  *) say "Add $dir to your PATH, e.g.: export PATH=\"$dir:\$PATH\"" ;;
esac
