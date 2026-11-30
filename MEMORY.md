# Project Memory

## Architecture
<!-- Durable notes: architecture, key decisions, constraints, gotchas.
     Edit in place. Delete or rewrite stale entries — this section shows
     the CURRENT truth, not history. -->

- **Purpose:** a Transporter-style uploader that delivers `.snap` builds to the Snap Store
  **edge** channel, the Snap equivalent of TestFlight / Play internal testing. Promotion to
  stable is deliberately **not** in the app: "Open Snap Store" opens
  `snapcraft.io/<name>/releases`, where the user logs in and promotes (the
  Apple / Google / Microsoft model).
- **Users: Siperb resellers, non-technical.** They must never install Python or run commands,
  so the app ships as a single no-installer binary: Windows amd64 `.exe`, macOS universal
  `.app` (Intel + Apple Silicon, ~16 MB). Name: **Snaplift**, tagline "Lift your snaps to the
  store." (Conrad's pick).
- **Stack:** Wails v2.17.1 (Go, `go 1.26` in `go.mod`) with the OS webview (WKWebView /
  WebView2). Frontend is plain HTML/CSS/JS in `frontend/dist/`, no npm or bundler. JS calls Go
  via `window.go.main.App.*`. Upload output streams to the UI over the Wails `log` event.
- **Auth = exported login file** from `snapcraft export-login`. Found next to the app (on
  macOS, the folder *containing* the `.app` bundle) by filename pattern
  (`snapcraft-login`, `snap-auth*`, …), else by content sniff (a long token line, or
  "macaroon" / "exported login"). Dotfiles and README/requirements/etc. are excluded: a
  loose "contains snapcraft" sniff matched `.gitignore`. **Import auth file…** copies the
  chosen file to `snapcraft-login` next to the app (falls back to using it in place if that
  folder is read-only). Passed to snapcraft via `SNAPCRAFT_STORE_CREDENTIALS`; the app never
  sees a password or 2FA.
- **Always both architectures:** two slots, AMD64 and ARM64. Arch, name and version come from
  the filename `<name>_<version>_<arch>.snap` (aliases `x86_64` → amd64, `aarch64` → arm64).
  The squashfs magic `hsqs` is checked. A mismatched slot shows "Arch mismatch?". A dropped
  file is routed to the slot matching its detected arch.
- **Upload:** `snapcraft upload <file> --release=<channel>` per arch, one after the other.
  Channel defaults to `edge`; `beta` / `candidate` can be picked. Exit code 0 = delivered.
- **Tool detection:** `snapcraft` and `snap` on PATH, then `/snap/bin`, `/usr/local/bin`,
  `/opt/homebrew/bin`, `/usr/bin`, `~/.local/bin`. Upload stays disabled until snapcraft
  is found and an auth file is set.
- **Versioning / CI:** Siperb convention, as described in `CLAUDE.md`. `VERSION` file;
  `__VERSION__` placeholders in `wails.json` + `version.go`; `Version X.Y.Z` commits; push
  to `release` builds and publishes GitHub Release `v<VERSION>`.
- **`prototype-python/`** is the first pywebview version, kept for reference only. Don't
  extend it.

### Gotchas
- macOS filesystems are case-insensitive: renaming `snaplift.app` → `Snaplift.app` deletes the
  bundle. Fixed by setting `wails.json` `name` to `Snaplift`, so no rename is needed.
- `version.go`: the placeholder may appear only once (replace-in-files swaps every
  occurrence); the dev check uses `HasPrefix("__")`.
- A placeholder `productVersion` breaks the Windows build: use `build.bat` / CI, not a bare
  `wails build`.
- macOS hidden-inset title bar: the header needs `--wails-draggable: drag` (or the window
  can't be moved) and `body.is-mac` left padding to clear the traffic lights.

### Open questions
- **Windows can't see snapcraft yet.** On Windows, snapcraft lives inside WSL, not on the
  Windows PATH, so `findTool` reports "not found". Needs a `wsl snapcraft …` fallback, with
  `.snap` and auth paths translated to `/mnt/c/…` and the credential passed into WSL.
  Not built.
- **Code signing** is not set up (Apple Developer ID + notarization; Windows cert), so
  unsigned builds warn on first run. Candidate: the AWS Secrets Manager setup in
  `../_memory/2026-11-25-mac-store-signing-secrets.md`.
- **Never run yet:** the Windows build (`build.bat`) and the CI workflow (first run is the
  first push to `release`).
- **Unverified visually:** the macOS title-bar fix (traffic-light padding, window drag) and
  the version label. No screen-recording permission in the session that made them.
- **No real upload tested end to end** with a real `.snap` and real credentials.
- Upload progress is indeterminate. snapcraft output is streamed, but no % is parsed.

## Session Log
<!-- Append-only. New blocks go at the BOTTOM. Never modify or delete
     past blocks — history lives here. -->

-------------------------

Date: 2026-11-30  
Title: First version — Python / pywebview prototype  
Summary: Built a Transporter-style uploader from Conrad's brief: snapcraft/snap detection
badge, auth file next to the app or imported, AMD64 + ARM64 slots, Deliver to edge with a
live log, and an Open Snap Store button for promotion. Python backend + pywebview window +
PyInstaller build scripts. Launched in a real WKWebView and checked boot, detection, styling
and the bridge. Fixed an auth auto-locate false positive (`.gitignore` matched).  
Result: Working, but resellers would need the bundled build. Now in `prototype-python/`.

-------------------------

Date: 2026-11-30  
Title: Rebuilt in Wails (Go): single no-installer binary  
Summary: Conrad flagged that resellers can't install Python or run commands. Compared Wails,
Tauri, Fyne, Electron and PyInstaller; Conrad chose **Wails (Go)**. Ported the backend to
`app.go`, reused the UI almost verbatim, and added native file drop that routes by
architecture. Noted that code signing, not the language, is the real reseller hurdle.  
Result: Compiles; `.app` built, self-signed and launched; all 7 Go↔JS bindings match.

-------------------------

Date: 2026-11-30  
Title: Named Snaplift  
Summary: Conrad picked "Snaplift" from a shortlist. Renamed everywhere and wrote the
tagline and description. Hit the case-insensitive `snaplift.app` / `Snaplift.app` rename bug
and fixed it with `wails.json` `name: "Snaplift"`.  
Result: `build/bin/Snaplift.app` builds and launches.

-------------------------

Date: 2026-11-30  
Title: Moved into Siperb/Snaplift; VERSION convention; Version 0.0.1  
Summary: Conrad moved the folder to `Snaplift` and created the GitHub repo
(`Siperb/Snaplift`). The copy had split the README (ours became `README copy.md`), lost
`.github/`, and left `.gitignore` as GitHub's VisualStudio template without the credential
rules. Fixed all three. Wired `VERSION` the Siperb-Electron way: `__VERSION__` in
`wails.json` + `version.go`, `read-file-action` + `replace-in-files` in CI, build scripts
that stamp and restore. CI builds on push to `release` and publishes GitHub Release
`v<VERSION>`. Switched macOS to one universal build. Version shown in the title bar.
Added `CLAUDE.md` and a workspace `_memory/` entry.  
Result: Universal 0.0.1 build verified (Info.plist 0.0.1, no placeholder left in the binary,
placeholders restored). Committed `9503bf0 Version 0.0.1` and pushed `main`. `release` not
pushed.

-------------------------

Date: 2026-11-30  
Title: CLAUDE.md + MEMORY.md bootstrap  
Summary: Conrad: always use **both** `CLAUDE.md` and `MEMORY.md` in this project. Created
this `MEMORY.md` (Architecture + Session Log, WebHID layout) and added the Memory section and
that standing rule to `CLAUDE.md`. Logged the Windows/WSL snapcraft gap as the top open
question.  
Result: Docs only. Version 0.0.2.
