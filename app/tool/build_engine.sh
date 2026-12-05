#!/usr/bin/env bash
# Builds the LightWarp engine (the Go binary) and puts it where the app
# looks for it.
#
#   tool/build_engine.sh android        jniLibs/{arm64-v8a,armeabi-v7a,x86_64}/liblightwarp.so
#   tool/build_engine.sh linux|windows|macos   app/engine/ (bundled by the desktop builds)
#
# Windows also gets wintun.dll (the VPN's network adapter, from wintun.net,
# checked against a known hash); macOS gets one binary for Intel and Apple
# silicon.
#
# 32-bit ARM and x86_64 Android builds need cgo, so the Android NDK
# (ANDROID_NDK_HOME or ANDROID_NDK_LATEST_HOME); without it only arm64 is built.
# GOARCH picks the desktop architecture (default: this machine's).
set -euo pipefail

app="$(cd "$(dirname "$0")/.." && pwd)"
repo="$(cd "$app/.." && pwd)"
target="${1:-}"
version="${LIGHTWARP_VERSION:-$(git -C "$repo" describe --tags --match 'v[0-9]*' --always 2>/dev/null || echo dev)}"
ldflags="-s -w -X github.com/iprodev/LightWarp/internal/version.Version=$version"

build() { # out goos goarch [extra env...]
	local out="$1" goos="$2" goarch="$3"
	shift 3
	mkdir -p "$(dirname "$out")"
	(cd "$repo" && env GOOS="$goos" GOARCH="$goarch" "$@" go build -trimpath -ldflags "$ldflags" -o "$out" ./cmd/lightwarp)
	echo "built $out"
}

case "$target" in
android)
	jni="$app/android/app/src/main/jniLibs"
	build "$jni/arm64-v8a/liblightwarp.so" android arm64 CGO_ENABLED=0
	ndk="${ANDROID_NDK_HOME:-${ANDROID_NDK_LATEST_HOME:-}}"
	if [ -n "$ndk" ] && [ -d "$ndk" ]; then
		host="$(ls "$ndk/toolchains/llvm/prebuilt" | head -1)"
		cc="$ndk/toolchains/llvm/prebuilt/$host/bin"
		build "$jni/armeabi-v7a/liblightwarp.so" android arm CGO_ENABLED=1 GOARM=7 CC="$cc/armv7a-linux-androideabi24-clang"
		build "$jni/x86_64/liblightwarp.so" android amd64 CGO_ENABLED=1 CC="$cc/x86_64-linux-android24-clang"
	else
		echo "no Android NDK: built arm64-v8a only" >&2
	fi
	;;
linux)
	build "$app/engine/lightwarp" linux "${GOARCH:-$(go env GOARCH)}" CGO_ENABLED=0
	;;
windows)
	arch="${GOARCH:-amd64}"
	# windowsgui: no console window flashes up when the app starts it.
	ldflags="$ldflags -H=windowsgui"
	build "$app/engine/lightwarp.exe" windows "$arch" CGO_ENABLED=0
	wintun_zip="${TMPDIR:-/tmp}/wintun-0.14.1.zip"
	wintun_sha="07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51"
	if [ ! -f "$wintun_zip" ] || ! echo "$wintun_sha  $wintun_zip" | sha256sum -c --status; then
		curl -fsSL -o "$wintun_zip" https://www.wintun.net/builds/wintun-0.14.1.zip
	fi
	echo "$wintun_sha  $wintun_zip" | sha256sum -c --status || { echo "wintun.zip: hash mismatch" >&2; exit 1; }
	tmp="$(mktemp -d)"
	unzip -q -o "$wintun_zip" -d "$tmp"
	cp "$tmp/wintun/bin/$arch/wintun.dll" "$app/engine/wintun.dll"
	cp "$tmp/wintun/LICENSE.txt" "$app/engine/wintun-LICENSE.txt"
	rm -rf "$tmp"
	echo "added wintun.dll ($arch)"
	;;
macos)
	build "$app/engine/lightwarp-arm64" darwin arm64 CGO_ENABLED=0
	build "$app/engine/lightwarp-amd64" darwin amd64 CGO_ENABLED=0
	if command -v lipo >/dev/null; then
		lipo -create -output "$app/engine/lightwarp" "$app/engine/lightwarp-arm64" "$app/engine/lightwarp-amd64"
		rm "$app/engine/lightwarp-arm64" "$app/engine/lightwarp-amd64"
	else
		mv "$app/engine/lightwarp-$(go env GOARCH)" "$app/engine/lightwarp"
		rm -f "$app/engine/lightwarp-arm64" "$app/engine/lightwarp-amd64"
	fi
	;;
*)
	echo "usage: $0 android|linux|windows|macos" >&2
	exit 2
	;;
esac
