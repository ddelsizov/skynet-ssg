#!/usr/bin/env bash
set -euo pipefail

INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
BINARY="skynet-ssg"
VERSION_FILE="VERSION"

version="$(cat "$VERSION_FILE" | tr -d '[:space:]')"

echo "==> building $BINARY $version"
go build -ldflags "-X main.version=$version" -o "$BINARY" ./cmd/skynet-ssg/

mkdir -p "$INSTALL_DIR"
mv "$BINARY" "$INSTALL_DIR/$BINARY"

echo "==> installed $version to $INSTALL_DIR/$BINARY"
echo "    run: skynet-ssg --version"
