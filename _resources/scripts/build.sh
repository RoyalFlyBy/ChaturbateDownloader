#!/usr/bin/env sh
# Builds for every system into dist/. Run it from the root of the repo:
#   VERSION=v1.0.0 sh _resources/scripts/build.sh
set -e
NAME=chaturbate_downloader
COMMIT=$(git rev-parse HEAD)
BUILT=$(date -u +%Y-%m-%dT%H:%M:%SZ)
rm -rf dist
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 linux/arm darwin/amd64 darwin/arm64; do
	GOOS=${target%/*} GOARCH=${target#*/}
	EXT=""; [ "$GOOS" = "windows" ] && EXT=".exe"
	echo "building $target"
	CGO_ENABLED=0 GOOS=$GOOS GOARCH=$GOARCH go build -trimpath \
		-ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X main.ref=$GITHUB_REF -X main.buildTime=$BUILT" \
		-o "dist/${NAME}_${GOOS}_${GOARCH}${EXT}" "./cmd/$NAME"
done
