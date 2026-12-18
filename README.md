# TuiBrave

On-device MITM proxy for Brave Origin, it answers Brave's Origin
order / receipt / credential requests locally with the Purchase ID you enter

```
go/            shared Go module — proxy core, certificates, interception
android/       Android app (VpnService, CA installer, Purchase ID UI)
windows/       Windows desktop app (system proxy, per-user Root store)
macos/         macOS desktop app (AppKit UI, system proxy, user trust store)
.github/       CI: debug APK, TuiBrave.exe, TuiBrave.app
```

## Platform behaviour

| | Android | Windows | macOS |
|---|---|---|---|
| Traffic path | `VpnService` + tun2socks → loopback SOCKS5 | Windows system proxy → loopback HTTP proxy | macOS system proxy (SystemConfiguration) → loopback HTTP proxy |
| CA store | User trusted credentials | Current-user Trusted Root | Current-user trust settings / login keychain |
| Install/remove | KeyChain intent + manual fallback | CryptoAPI, no admin prompt | `security` CLI, admin fallback |
| Branding | `TuiBrave` | `TuiBrave` | `TuiBrave` |
| Theme | Material3 DayNight (system) | Windows app mode (system) | macOS system appearance |

## CI

- `.github/workflows/android-debug.yml` — builds the gomobile AAR, then a
  debug-signed APK (artifact `brave-origin-proxy-debug-apk`).
- `.github/workflows/windows-build.yml` — builds `tuibrave.exe`
  (artifact `tuibrave-windows-exe`).
- `.github/workflows/macos-build.yml` — builds the universal `TuiBrave.app`
  bundle (artifact `tuibrave-macos-app`).
- `.github/workflows/release.yml` — manual, takes a version (`v1.0`), builds the
  Android release APK, the Windows exe and the macOS app, and publishes all of
  them on a GitHub Release tagged with that version.

All dev workflows also trigger when `go/**` changes.

## Use (all platforms)

1. Install the CA.
2. Turn the proxy / VPN on.
3. In Brave open **Settings → General → Brave Origin** and enter the same
   Purchase ID (default `TuiBrave-123`).

See [android/README.md](./android/README.md),
[windows/README.md](./windows/README.md) and
[macos/README.md](./macos/README.md) for details.
