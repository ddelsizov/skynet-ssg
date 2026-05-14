#!/usr/bin/env bash
set -euo pipefail

INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
BINARY="skynet-ssg"
VERSION_FILE="VERSION"
CHANGELOG_FILE="CHANGELOG.md"

# Read and increment patch version
current="$(cat "$VERSION_FILE" | tr -d '[:space:]')"
IFS='.' read -r major minor patch <<< "$current"
patch=$(( patch + 1 ))
new_version="$major.$minor.$patch"

echo "==> version: $current → $new_version"
echo "$new_version" > "$VERSION_FILE"

# Prepend new changelog entry
today="$(date '+%Y-%m-%d')"
entry="## [$new_version] — $today\n\n### Changed\n- \n\n"
tmp="$(mktemp)"
# Insert after the 3-line header (title + blank + description line + blank)
awk -v entry="$entry" 'NR==5{printf "%s", entry} {print}' "$CHANGELOG_FILE" > "$tmp"
mv "$tmp" "$CHANGELOG_FILE"

echo "==> changelog entry added for $new_version — fill in $CHANGELOG_FILE"

# Build with version embedded
echo "==> building $BINARY $new_version"
go build -ldflags "-X main.version=$new_version" -o "$BINARY" ./cmd/skynet-ssg/

# Install
mkdir -p "$INSTALL_DIR"
mv "$BINARY" "$INSTALL_DIR/$BINARY"

echo "==> installed $new_version to $INSTALL_DIR/$BINARY"
echo "    run: skynet-ssg --version"
