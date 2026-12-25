#!/usr/bin/env bash
# Builds the release binaries, their checksums and the release notes into dist/.
set -euo pipefail
cd "$(dirname "$0")/.."

version="$(tr -d '[:space:]' < VERSION)"
if [ -n "${1:-}" ] && [ "$1" != "v$version" ]; then
  echo "tag $1 does not match VERSION ($version)" >&2
  exit 1
fi

rm -rf dist
mkdir dist
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  echo "==> $target"
  CGO_ENABLED=0 GOOS="${target%/*}" GOARCH="${target#*/}" \
    go build -trimpath -ldflags "-s -w -X main.version=$version" \
    -o "dist/skynet-ssg-${target%/*}-${target#*/}" ./cmd/skynet-ssg/
done
(cd dist && sha256sum skynet-ssg-* > checksums.txt)

# The section of this version, without its heading.
awk -v v="## [$version]" 'index($0, "## [") == 1 { on = index($0, v) == 1; next } on' CHANGELOG.md > dist/notes.md
if ! grep -q '[^[:space:]]' dist/notes.md; then
  echo "CHANGELOG.md has no section for $version" >&2
  exit 1
fi
