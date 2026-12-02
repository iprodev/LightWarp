#!/usr/bin/env bash
# Cross-compiles static LightWarp binaries into ./dist with sha256 sums.
# usage: scripts/build-release.sh [version]
set -euo pipefail

VERSION="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
PKG="github.com/iprodev/LightWarp"
OUT="dist"
LDFLAGS="-s -w -buildid= -X ${PKG}/internal/version.Version=${VERSION}"

# name            GOOS     GOARCH   extra env
TARGETS=(
  "linux-amd64            linux    amd64"
  "linux-386              linux    386"
  "linux-arm64            linux    arm64"
  "linux-armv7            linux    arm      GOARM=7"
  "linux-armv6            linux    arm      GOARM=6"
  "linux-mips-softfloat   linux    mips     GOMIPS=softfloat"
  "linux-mipsle-softfloat linux    mipsle   GOMIPS=softfloat"
  "linux-mips64           linux    mips64"
  "linux-mips64le         linux    mips64le"
  "linux-riscv64          linux    riscv64"
  "linux-loong64          linux    loong64"
  "android-arm64          android  arm64"
  "darwin-amd64           darwin   amd64"
  "darwin-arm64           darwin   arm64"
  "windows-amd64          windows  amd64"
  "windows-arm64          windows  arm64"
  "freebsd-amd64          freebsd  amd64"
)

rm -rf "$OUT" && mkdir -p "$OUT"
for t in "${TARGETS[@]}"; do
  read -r name goos goarch extra <<<"$t"
  ext=""; [ "$goos" = windows ] && ext=".exe"
  echo "building ${name}"
  env CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" ${extra:-} \
    go build -trimpath -ldflags "$LDFLAGS" -o "${OUT}/lightwarp-${name}${ext}" ./cmd/lightwarp
done

cd "$OUT"
sha256sum lightwarp-* > sha256sums.txt
ls -lh
