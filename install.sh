#!/usr/bin/env bash
set -euo pipefail

INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
BINARY="skynet-ssg"

echo "==> building $BINARY"
go build -o "$BINARY" ./cmd/skynet-ssg/

mkdir -p "$INSTALL_DIR"
mv "$BINARY" "$INSTALL_DIR/$BINARY"

echo "==> installed to $INSTALL_DIR/$BINARY"
echo "    run: skynet-ssg --help"
