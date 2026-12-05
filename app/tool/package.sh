#!/usr/bin/env bash
# Builds the app for one platform and packs it into app/dist/.
#
#   tool/package.sh android|linux|windows|macos VERSION
#
# Run tool/build_engine.sh for the same platform first. VERSION is like
# 0.1.0 (or "ci"); the Android version code is derived from it.
set -euo pipefail

app="$(cd "$(dirname "$0")/.." && pwd)"
target="$1"
version="${2:-ci}"
cd "$app"
rm -rf dist && mkdir -p dist

if [[ "$version" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
	name="$version"
	code=$((BASH_REMATCH[1] * 10000 + BASH_REMATCH[2] * 100 + BASH_REMATCH[3]))
else
	name="0.0.0"
	code=1
fi
args=(--release --build-name "$name" --build-number "$code" --dart-define "APP_VERSION=$version")
label="lightwarp-app-$version"

case "$target" in
android)
	flutter build apk "${args[@]}" --split-per-abi
	for f in build/app/outputs/flutter-apk/app-*-release.apk; do
		abi="$(basename "$f" | sed -E 's/app-(.*)-release.apk/\1/')"
		cp "$f" "dist/$label-android-$abi.apk"
	done
	flutter build apk "${args[@]}"
	cp build/app/outputs/flutter-apk/app-release.apk "dist/$label-android-universal.apk"
	;;
linux)
	flutter build linux "${args[@]}"
	arch="$(uname -m)"
	tar -C build/linux/*/release -czf "dist/$label-linux-$arch.tar.gz" --transform "s,^bundle,lightwarp-app," bundle
	;;
windows)
	flutter build windows "${args[@]}"
	(cd build/windows/x64/runner/Release && 7z a -tzip "$app/dist/$label-windows-x64.zip" . >/dev/null)
	;;
macos)
	flutter build macos "${args[@]}"
	appdir="build/macos/Build/Products/Release/LightWarp.app"
	mkdir -p "$appdir/Contents/Resources/engine"
	cp engine/lightwarp "$appdir/Contents/Resources/engine/"
	# The bundle changed: sign it again (ad hoc; not notarized).
	codesign --force --deep --sign - "$appdir"
	ditto -c -k --keepParent "$appdir" "dist/$label-macos-universal.zip"
	;;
*)
	echo "usage: $0 android|linux|windows|macos VERSION" >&2
	exit 2
	;;
esac
ls -l dist
