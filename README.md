# TuiBrave

On-device MITM proxy for Brave Origin, it answers Brave's Origin
order / receipt / credential requests locally with the Purchase ID you enter

```
go/            shared Go module — proxy core, certificates, interception
android/       Android app (VpnService, CA installer, Purchase ID UI)
windows/       Windows desktop app (system proxy, per-user Root store)
.github/       CI: debug APK + TuiBrave.exe
```

## Platform behaviour

| | Android | Windows |
|---|---|---|
| Traffic path | `VpnService` + tun2socks → loopback SOCKS5 | Windows system proxy → loopback HTTP proxy |
| CA store | User trusted credentials | Current-user Trusted Root |
| Install/remove | KeyChain intent + manual fallback | CryptoAPI, no admin prompt |
| Branding | `TuiBrave` | `TuiBrave` |
| Theme | Material3 DayNight (system) | Windows app mode (system) |

## CI

- `.github/workflows/android-debug.yml` — builds the gomobile AAR, then a
  debug-signed APK (artifact `brave-origin-proxy-debug-apk`).
- `.github/workflows/windows-build.yml` — builds `tuibrave.exe`
  (artifact `tuibrave-windows-exe`).
- `.github/workflows/release.yml` — manual, takes a version (`v1.0`), builds the
  Android release APK and the Windows exe, and publishes both on a GitHub
  Release tagged with that version.

Both dev workflows also trigger when `go/**` changes.

## Use (both platforms)

1. Install the CA.
2. Turn the proxy / VPN on.
3. In Brave open **Settings → General → Brave Origin** and enter the same
   Purchase ID (default `TuiBrave-123`).

See [android/README.md](./android/README.md) and
[windows/README.md](./windows/README.md) for details.
