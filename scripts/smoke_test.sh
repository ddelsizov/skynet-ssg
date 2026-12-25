#!/usr/bin/env bash
set -euo pipefail

BINARY="./skynet-ssg"
TESTDATA="./testdata/site"
OUTDIR="$(mktemp -d)"

cleanup() { rm -rf "$OUTDIR" "$BINARY"; }
trap cleanup EXIT

echo "==> building binary"
go build -o "$BINARY" ./cmd/skynet-ssg/

echo "==> full build"
"$BINARY" build --output "$OUTDIR" "$TESTDATA"

echo "==> asserting output files"
[ -f "$OUTDIR/posts/hello-world/index.html" ] || { echo "FAIL: hello-world not generated"; exit 1; }
[ -f "$OUTDIR/pages/about/index.html" ]        || { echo "FAIL: about page not generated"; exit 1; }
[ -f "$OUTDIR/tags/intro/index.html" ]          || { echo "FAIL: tag page not generated"; exit 1; }
[ -f "$OUTDIR/index.html" ]                     || { echo "FAIL: index not generated"; exit 1; }
[ -f "$OUTDIR/assets/default.css" ]             || { echo "FAIL: CSS not copied"; exit 1; }

echo "==> asserting content"
grep -q "Hello World" "$OUTDIR/posts/hello-world/index.html" || { echo "FAIL: title missing from post"; exit 1; }
grep -q "My skynet-ssg Site" "$OUTDIR/index.html"            || { echo "FAIL: site title missing from index"; exit 1; }

echo "==> incremental build (no-op)"
"$BINARY" build --incremental --output "$OUTDIR" "$TESTDATA"

echo "==> race detector"
go test -race ./...

echo ""
echo "SMOKE TEST PASSED"
