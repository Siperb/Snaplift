# Snaplift

Transporter-style desktop uploader that delivers `.snap` builds (AMD64 + ARM64) to the
Snap Store **edge** channel through the `snapcraft` CLI. Promotion to stable is done by the
user in the Snap Store dashboard. Built with **Wails v2** (Go + native webview) and shipped
as a single no-installer binary: Windows (amd64 exe) and macOS (universal `.app`).

## Key files

| File | Purpose |
|------|---------|
| `main.go` | Wails app: window options, bindings, native file drop |
| `app.go` | Backend bound to JS (`window.go.main.App.*`): tool detection, auth file, snap inspection, upload (streams `log` events) |
| `version.go` | `Version` (`__VERSION__` placeholder) + `GetVersion()` |
| `wails.json` | Wails config; `info.productVersion` holds `__VERSION__` |
| `frontend/dist/` | Plain HTML/CSS/JS UI, no bundler or npm |
| `build.sh` / `build.bat` | Local builds stamped from `VERSION` |
| `prototype-python/` | Earlier pywebview version, reference only |

## Version management

- Version lives in `VERSION` (e.g. `0.0.1`, no trailing newline)
- `wails.json` and `version.go` hold `__VERSION__`; CI replaces it
  (`juliangruber/read-file-action` + `richardrigutins/replace-in-files`, as in Siperb-Electron).
  `build.sh` / `build.bat` do the same locally and restore the placeholder afterwards.
- Never commit a real version into `wails.json` or `version.go`
- Bump `VERSION` with every change; commit convention: `"Version X.Y.Z"`

## CI/CD

- `.github/workflows/build.yml` runs on push to `release` (and manual dispatch): builds
  `windows/amd64` and `darwin/universal`, publishes GitHub Release `v<VERSION>` with
  `Snaplift_<VERSION>_windows-amd64.exe` and `Snaplift_<VERSION>_macos-universal.zip`

## Common pitfalls

- macOS filesystems are case-insensitive: never rename `snaplift.app` to `Snaplift.app`
  (the rename deletes the bundle). `wails.json` `name` is already `Snaplift`.
- `version.go`: keep `__VERSION__` on one line only. replace-in-files swaps every
  occurrence, which is why the dev check uses `HasPrefix("__")`, not the literal.
- A placeholder `productVersion` fails the Windows build: build via `build.bat` or CI,
  not a bare `wails build`.
- `snapcraft-login` is a bearer credential: `.gitignore` covers it; never commit it.
- No test harness yet: verify with `./build.sh`, then launch `build/bin/Snaplift.app`.
