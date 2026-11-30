# TuiBrave — Windows

Desktop build of TuiBrave. Same proxy core as the Android app (`../go/mobile`),
native Win32 window drawn with GDI/GDI+, no cgo and no external UI toolkit.

Instead of an Android VPN it flips the **Windows system proxy** (per-user WinINET
settings) while the switch is on, so Brave and other Chromium apps route through
the local proxy. The CA is trusted for the **current user only** — no admin
rights, no machine-wide store changes.

## Layout

```
windows/
  main.go        window creation, message loop
  app.go         engine lifecycle, settings, actions
  ui.go          layout, painting, input
  gdiplus.go     rounded surfaces (integer GDI+ flat API only)
  winapi.go      Win32 syscalls and structs
  certstore.go   per-user Root store install/remove
  sysproxy.go    HKCU system proxy + WinINET refresh
  logo.go        embedded header logo (logo.png)
  app.ico        multi-size app/taskbar icon
  rsrc.syso      compiled icon resource (amd64) linked into the exe
```

Only integer GDI+ entry points are used: the `REAL` variants pass floats in XMM
registers on amd64, which `syscall.SyscallN` cannot set.

## Icon

`rsrc.syso` embeds `app.ico` (16–256 px) into the executable, so Explorer,
the taskbar and Alt+Tab show the TuiBrave icon. The same icon is loaded at
runtime with `LoadImageW` and installed on the window (`WM_SETICON`), and
`logo.png` is embedded by `logo.go` and drawn as the in-app header logo.

`rsrc.syso` is an amd64 COFF object — rebuild it if you ever target another
architecture.

## Theme

The window follows the Windows app theme
(**Settings → Personalization → Colors → Choose your default app mode**).
Switching Light/Dark applies immediately — the app re-reads
`AppsUseLightTheme` on `WM_SETTINGCHANGE` / `WM_THEMECHANGED`, no restart
needed.

## Build with GitHub Actions

`.github/workflows/windows-build.yml` runs on pushes touching `windows/**` or
`go/**`, on pull requests, and manually. It vets and builds `tuibrave.exe` with
`CGO_ENABLED=0` and uploads it as the `tuibrave-windows-exe` artifact.

The release workflow (`.github/workflows/release.yml`) builds the same exe with
`-X main.appVersion=<tag>` and packs it as
`TuiBrave-<version>-windows-amd64.zip`; the version is shown in the header.

## Build locally

```powershell
cd windows
go vet ./...
go build -ldflags "-H=windowsgui -s -w" -o tuibrave.exe .
```

`-H=windowsgui` marks the binary as a GUI app, so no console window opens
alongside the UI. `build.bat` runs the same command.

Requires Go 1.26+. The `go.mod` points at the shared core through
`replace brave-origin-proxy => ../go`.

## Use

1. Tap **Install certificate**. The CA (`TuiBrave`) is added to
   **Current User → Trusted Root Certification Authorities**. Restart Brave
   afterwards so it picks up the new trust entry.
2. Turn on the proxy switch. The app starts the loopback proxy and points the
   Windows system proxy at it.
3. Open Brave → **Settings → General → Brave Origin** and enter the same
   Purchase ID as in the app (default `TuiBrave-123`). Brave's requests are
   answered by the proxy, so this only works once the proxy is on.
4. Open `https://account.brave.com/?intent=recover&product=origin` in Brave and
   tap **Restore**.
5. Turn the switch off when done; the previous system proxy settings are
   restored. The certificate stays installed until you remove it.

The certificate card shows the CA name, expiry, SHA-256 fingerprint and whether
the exact CA is trusted for the current user.

## Remove the certificate

Tap **Remove certificate…**. It deletes the `TuiBrave` entry from the current
user's Root store. Manual path:
`certmgr.msc` → **Trusted Root Certification Authorities → Certificates** →
`TuiBrave` → **Delete**.

## Data and reinstall

Settings live in `%APPDATA%\TuiBrave\settings.json`; the CA and leaf keys live
in `%APPDATA%\TuiBrave\data\pki`. Deleting that folder forces a new CA, which
then has to be trusted again (remove the old `TuiBrave` entry first — compare
the SHA-256 fingerprint shown in the app).

If the app is killed while the proxy is on, the saved proxy backup is restored
on the next launch.

## Caveats

- The system proxy applies to every WinINET/WinHTTP-aware app, not just Brave.
  Turn the switch off to restore normal networking.
- Brave must be restarted after installing or removing the CA.
- The synthetic order and token are local test data; they do not grant a real
  purchase.
- No installer, no auto-start: run `tuibrave.exe` directly.
