# LightWarp app

The Flutter app for Android, Windows, macOS and Linux. It runs the LightWarp
engine (the Go binary from this repository) on the device and talks to it,
and to remote LightWarp servers, over the engine's REST API. What it does is
described in the main [README](../README.md#app).

## Layout

| Path | |
|---|---|
| `lib/src/engine.dart` | the engine on this device: start/stop, Android's VPN, the desktop TUN VPN (with administrator rights) and the system proxy |
| `lib/src/state.dart` | app state: servers, status polling, Connect |
| `lib/src/api.dart` | REST client and models |
| `lib/src/pages/` | Home (Connect), Tunnels, Accounts, Settings and the pages behind them |
| `lib/l10n/` | texts in en, fa, ckb, zh, ru (`flutter gen-l10n`) |
| `android/…/LightWarpService.kt` | foreground service: runs `liblightwarp.so`, builds the VPN and hands its TUN descriptor to the engine (`run --vpn-socket`) |
| `lib/src/theme.dart` | the "Signal" look: colors (light and dark) and fonts |
| `assets/fonts/` | Vazirmatn, Lalezar and JetBrains Mono (SIL Open Font License), bundled so nothing is downloaded |
| `tool/build_engine.sh` | builds the engine where each platform looks for it |
| `tool/package.sh` | release builds into `dist/` |

## Build

```bash
cd app
tool/build_engine.sh linux        # or android, windows, macos
flutter build linux               # the engine is bundled into engine/
```

* **Android:** `tool/build_engine.sh android` puts the engine into
  `android/app/src/main/jniLibs/<abi>/liblightwarp.so` (Android lets apps run
  binaries only from there). arm64 builds without the NDK; `armeabi-v7a` and
  `x86_64` need it (`ANDROID_NDK_HOME`). Release signing reads
  `android/key.properties` or the `ANDROID_KEYSTORE_*` variables.
* **Windows:** the script also fetches `wintun.dll` (checked by hash), which
  the VPN needs next to `lightwarp.exe`.
* **macOS:** one engine binary for both CPUs (`lipo`). `tool/package.sh macos`
  copies it into `LightWarp.app/Contents/Resources/engine/` and signs the app
  ad hoc.
* While developing, `LIGHTWARP_ENGINE=/path/to/lightwarp flutter run` uses
  any engine binary.

## Test

```bash
flutter analyze
tool/build_engine.sh linux && flutter test   # engine_test.dart runs the real engine
```

The VPN code of the engine has its own tests in Go (`internal/tun`,
`internal/sysvpn`; `TestSystemVPN` needs root and a TUN device).

## Release

*Actions → App release → Run workflow* (patch/minor/major or an exact
version). It tags `app-vX.Y.Z`, builds every platform with the engine from
the same commit and publishes the files with `sha256sums.txt`. Android
releases need the repository secret `ANDROID_SIGNING_KEY`
(`ALIAS:PASSWORD:BASE64-OF-THE-KEYSTORE`; the four `ANDROID_KEYSTORE_BASE64`,
`ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`
secrets work too): phones only accept updates signed with the same key, so
keep a backup of it.
