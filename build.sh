#!/bin/sh
# Builds desk into dist/, with SHA256SUMS: static Linux binaries (amd64, arm64) on any machine,
# and macOS binaries (arm64, amd64) when run on a Mac (they use cgo, so they are built there).
set -eu
cd "$(dirname "$0")"
go vet ./...
go test ./...
rm -rf dist
mkdir -p dist
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "dist/desk-linux-$arch" ./cmd/desk
done
if [ "$(uname -s)" = Darwin ]; then
  for arch in arm64 amd64; do
    CGO_ENABLED=1 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "dist/desk-darwin-$arch" ./cmd/desk
  done
fi
(cd dist && shasum -a 256 desk-* > SHA256SUMS)
ls -l dist
