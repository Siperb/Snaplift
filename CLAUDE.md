# Snaplift

Transporter-style desktop uploader that delivers `.snap` builds (AMD64 + ARM64) to the
Snap Store **edge** channel through the `snapcraft` CLI. Promotion to stable is done by the
user in the Snap Store dashboard. Built with **Wails v2** (Go + native webview) and shipped
as a single no-installer binary: Windows (amd64 exe) and macOS (universal `.app`).

**Always use this file and [MEMORY.md](./MEMORY.md) in this project.** Read both at the start
of every session, and keep both up to date as work lands.

## Memory

**`MEMORY.md` in this repo is the persistent memory for Snaplift work.** It has two sections:

- **Architecture**: the current truth (decisions, constraints, gotchas, open questions).
  Edit in place; rewrite or delete stale entries.
- **Session Log**: append-only, new blocks at the bottom, never edit past blocks.

Never use `.claude/` or any hidden/internal memory store: it does not sync via Dropbox.
Cross-repo matters also get a note in the workspace-level `../_memory/`.

## Key files

| File | Purpose |
|------|---------|
| `CLAUDE.md`, `MEMORY.md` | This guide + the persistent memory (always use both) |
| `main.go` | Wails app: window options, bindings, native file drop |
| `app.go` | Backend bound to JS (`window.go.main.App.*`): auth file, snap inspection, upload (streams `log` events), dashboard |
| `snapmeta.go` | Reads `meta/snap.yaml` + `meta/gui/icon.*` from inside the snap (pure-Go `CalebQ42/squashfs`); filename fallback |
| `tools.go` | snapcraft/snap detection and execution: native, or inside WSL on Windows (`snapTool.command`) |
| `testdata/` | Fixture snaps (xz, lzo, no-metadata), rebuilt by `make-fixtures.sh`; `.gitignore` excludes `*.snap` except here |
| `proc_windows.go` / `proc_other.go` | `hideConsole`: no console window per child process on Windows |
| `tools_test.go` | Unit tests (`go test ./...`); CI runs them on Windows + macOS before building |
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

- `.github/workflows/build.yml` runs on push to `release` (and manual dispatch). The `build`
  matrix tests and builds `windows/amd64` and `darwin/universal` and uploads artifacts. A
  separate `release` job (`needs: build`) publishes GitHub Release `v<VERSION>` with
  `Snaplift_<VERSION>_windows-amd64.exe` and `Snaplift_<VERSION>_macos-universal.zip`, only
  when every platform succeeded and both files are present. Never let build jobs publish
  (that's how v0.0.6 went out Mac-only).

## Common pitfalls

- macOS filesystems are case-insensitive: never rename `snaplift.app` to `Snaplift.app`
  (the rename deletes the bundle). `wails.json` `name` is already `Snaplift`.
- `version.go`: keep `__VERSION__` on one line only. replace-in-files swaps every
  occurrence, which is why the dev check uses `HasPrefix("__")`, not the literal.
- A placeholder `productVersion` fails the Windows build: build via `build.bat` or CI,
  not a bare `wails build`.
- `snapcraft-login` is a bearer credential: `.gitignore` covers it; never commit it.
- Start every child process through `snapTool.command` (or call `hideConsole`), otherwise
  Windows flashes a console window per call.
- Snap details come from the snap's own `meta/snap.yaml`. The filename is only a fallback,
  so don't reintroduce filename parsing as the main source.
- Never pass a path containing `/` to the squashfs library (v1.4.1 uses `filepath.Clean`,
  which turns `meta/snap.yaml` into `meta\snap.yaml` on Windows and the lookup fails).
  Use `walkInto` + single file names; `TestSnapMetaNeverPassesSeparators` guards this.
- UI: `[hidden] { display: none !important; }` must stay in `style.css`. Without it,
  `display: flex` rules override the `hidden` attribute and hidden elements reappear.
- Never rely on the inherited PATH for native child processes: an app launched from Finder
  gets launchd's bare `/usr/bin:/bin:/usr/sbin:/sbin`. `toolEnv` sets PATH via `childPath`
  (tool's folder → inherited PATH → usual tool folders). Without it, Homebrew snapcraft
  can't find `unsquashfs` and fails with `FileNotFoundError` (exit 70).
- Pass the store credential in the environment only (`toolEnv`; into WSL via `WSLENV`
  `/u`), never as a command-line argument.
- `wsl.exe` exists on Windows even before WSL is installed; use `wslUsable()` to know
  whether a distro actually runs.
- Verify: `go test ./...`, then `./build.sh` and launch `build/bin/Snaplift.app`. Check
  Windows code from a Mac with
  `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet -tags desktop,production ./...`.
