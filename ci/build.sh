#!/usr/bin/env bash

set -euo pipefail

OUTPUT_DIR="${OUTPUT_DIR:-dist}"
mkdir -p "$OUTPUT_DIR"

for target in "linux/amd64" "linux/arm64" "darwin/amd64" "darwin/arm64"; do
  GOOS="${target%/*}"
  GOARCH="${target#*/}"
  echo "Building ${GOOS}/${GOARCH}..."
  CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags="-s -w" \
    -o "${OUTPUT_DIR}/java-buildpack-memory-calculator-${GOOS}-${GOARCH}" .
done
