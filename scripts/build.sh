#!/bin/sh
# Run from a clean checkout. Use the same Go toolchain to reproduce a release.
set -eu
cd "$(dirname "$0")/.."
mkdir -p dist
export CGO_ENABLED=0 GOOS=linux GOAMD64=v1 GOARM64=v8.0
for arch in amd64 arm64; do
    GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=false \
        -ldflags='-s -w -buildid=' -o "dist/hcutop-linux-$arch" ./cmd/hcutop
done
cd dist
if command -v sha256sum >/dev/null 2>&1; then
    sha256sum hcutop-linux-amd64 hcutop-linux-arm64 > SHA256SUMS
else
    shasum -a 256 hcutop-linux-amd64 hcutop-linux-arm64 > SHA256SUMS
fi
cat SHA256SUMS
