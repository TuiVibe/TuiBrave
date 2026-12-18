# TuiBrave — macOS

Native macOS desktop build of TuiBrave. It uses the same shared proxy core as
the Android and Windows apps (`../go/mobile`) and an AppKit UI written in
Objective-C, linked into the Go binary through cgo.

Instead of an Android VPN it flips the **macOS system proxy** for the active
network service (SystemConfiguration) while the switch is on, so Brave and
other Chromium apps route through the local proxy. The CA is trusted for the
current user through the Security framework (`security add-trusted-cert`),
falling back to an administrator prompt if the user trust store refuses it.

## Layout

```
macos/
  main.go        Go side: engine lifecycle, settings, cert/system proxy helpers
  ui_darwin.m    AppKit window, controls, SystemConfiguration and Security glue
  build.sh       builds a universal .app, zip and dmg (run on macOS)
  go.mod         points at the shared core through ../go
```

Settings live in `~/Library/Application Support/TuiBrave/settings.json`; the CA
and leaf keys live in `~/Library/Application Support/TuiBrave/data/pki`.
Deleting that folder forces a new CA, which then has to be trusted again.

## Build locally (macOS)

Requires Xcode command line tools and Go 1.26+.

```bash
cd macos
./build.sh                 # dev build
./build.sh v1.0 1.0        # release build with version tag/name
```

Outputs in `macos/dist/`:

- `TuiBrave.app` — universal (arm64 + amd64) app bundle, ad-hoc signed
- `TuiBrave-<name>-macos-universal.zip`
- `TuiBrave-<name>-macos-universal.dmg`

## Build with GitHub Actions

- `.github/workflows/macos-build.yml` runs on pushes touching `macos/**` or
  `go/**`, on pull requests, and manually. It builds the universal app bundle
  and uploads it as the `tuibrave-macos-app` artifact.
- `.github/workflows/release.yml` builds the same bundle with the release
  version and publishes the zip and dmg on the GitHub Release.

## Use

1. Open `TuiBrave.app` (from the zip/dmg; if Gatekeeper complains, right-click
   → Open once).
2. Click **Install Certificate**. Restart Brave afterwards so it picks up the
   new trust entry.
3. Turn on the proxy switch. The app starts the loopback proxy and points the
   active network service's HTTP/HTTPS proxy at it. macOS may ask for an
   administrator password the first time it changes network settings.
4. Open Brave → **Settings → General → Brave Origin** and enter the same
   Purchase ID as in the app (default `TuiBrave-123`).
5. Open `https://account.brave.com/?intent=recover&product=origin` in Brave and
   tap **Restore**.
6. Turn the switch off when done; the previous system proxy settings are
   restored. The certificate stays installed until you remove it.

## Remove the certificate

Click **Remove Certificate**. It removes the `TuiBrave` entry from the user
trust settings/keychain (and the system keychain if it was installed there).
Manual path: **Keychain Access** → **System** / **login** → **Certificates** →
`TuiBrave` → delete, then check **Keychain Access → Certificate** trust
settings.

## Caveats

- The system proxy applies to every app that honours macOS proxy settings, not
  just Brave. Turn the switch off to restore normal networking.
- Brave must be restarted after installing or removing the CA.
- The synthetic order and token are local test data; they do not grant a real
  purchase.
- No installer, no auto-start: open `TuiBrave.app` directly.
