#!/bin/sh
# Builds a release into dist/: static Linux binaries (amd64, arm64) on any machine, macOS
# binaries (arm64, amd64) when run on a Mac (they use cgo, so they are built there), install.sh,
# and SHA256SUMS. Releases are built by .github/workflows/release.yml, which runs this on a Mac
# when a version tag is pushed; run it yourself to try a build.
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
    codesign -f -s - "dist/desk-darwin-$arch" 2>/dev/null # ad hoc, as the arm64 linker already does
  done
fi
cp install.sh dist/
(cd dist && shasum -a 256 desk-* install.sh > SHA256SUMS)
ls -l dist
