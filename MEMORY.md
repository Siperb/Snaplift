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
  (`snapcraft-login`, `snap-auth*`, `*.auth`, `*.cred`, `*.credentials`, …), else by content
  sniff (a long token line, or "macaroon" / "exported login") on extension-less, `.txt`,
  `.login`, `.cfg`, `.key`, `.auth`, `.cred` files. Dotfiles and README/requirements/etc. are
  excluded: a loose "contains snapcraft" sniff matched `.gitignore`. **Import auth file…**
  accepts **any** file (no picker filter) and copies it to `snapcraft-login` next to the app
  (falls back to using it in place if that folder is read-only); the amber dot flags content
  that doesn't look like a login. Passed to snapcraft via `SNAPCRAFT_STORE_CREDENTIALS`; the app never
  sees a password or 2FA.
- **Always both architectures:** two slots, AMD64 and ARM64. A mismatched slot shows "Arch
  mismatch?". A dropped file is routed to the slot matching its detected arch.
- **Snap details, Transporter style (`snapmeta.go`):** the squashfs magic `hsqs` is checked,
  then `meta/snap.yaml` and `meta/gui/icon.{png,svg,jpg}` (≤ 512 KB, sent as a data: URL)
  are read from inside the snap with the pure-Go `github.com/CalebQ42/squashfs` (xz, lzo,
  lz4, zstd, gzip; CGO-free, so the Windows build is unaffected) + `gopkg.in/yaml.v3`.
  snap.yaml is the source of truth for name, title, version, summary, base, grade,
  confinement, license, apps and architectures (absent or "all" → "All architectures"). The
  filename `<name>_<version>_<arch>.snap` is only the fallback (`Source: "filename"`, with a
  note). A 170 MB real snap reads in about 0.1 s (only the metadata blocks). The card shows
  icon (or a letter tile), title, snap name, version, summary, and arch · size · base · grade
  · confinement. The log warns on different snaps or different versions across the slots,
  and on `devel` grade (can't go to candidate/stable).
- **Pick and put, like Transporter (Conrad's rule):** no fields to type in. The snap's
  name comes from the picked files (AMD64 first) and only feeds "Open Snap Store"
  (`snapcraft.io/<name>/releases`). With no files picked, that button opens the general
  snaps list. If the two slots hold different snap names, the log warns (non-blocking).
- **Upload:** `snapcraft upload <file> --release=edge` per arch, one after the other. The
  channel is fixed at **edge** (shown as a "Delivers to edge" chip, no picker; `CHANNEL` in
  `app.js`). Promotion is done in the Snap Store. snapcraft reads the name from inside the
  snap, so `Upload(path, channel)` takes no name. Exit code 0 = delivered.
- **Tool detection (`tools.go`):** `snapcraft` and `snap` are looked for natively first (PATH,
  then `/snap/bin`, `/usr/local/bin`, `/opt/homebrew/bin`, `/usr/bin`, `~/.local/bin`).
  **On Windows they fall back to WSL:** `wsl.exe -e sh -lc "command -v snapcraft || /snap/bin/…"`
  in the default distro. A login shell is used so `/snap/bin` is on PATH. The badge shows
  "· WSL". If snapcraft is missing, `EnvReport.hint` gives the exact install steps for the OS
  (Windows says whether WSL itself or only snapcraft is missing). Upload stays disabled until
  snapcraft is found and an auth file is set.
- **Uploads through WSL:** the `.snap` path is converted with `wsl.exe -e wslpath -a`
  (fallback `C:\…` → `/mnt/c/…`). Runs as `wsl.exe -e /snap/bin/snapcraft upload …` (no shell,
  so no quoting issues). The credential goes in only as `SNAPCRAFT_STORE_CREDENTIALS` in the
  environment, forwarded with `WSLENV=…:SNAPCRAFT_STORE_CREDENTIALS/u:PYTHONUNBUFFERED/u`,
  never on the command line. `WSL_UTF8=1` is set, and stray UTF-16 NULs and `\r` progress
  redraws are cleaned out of every output line.
- **Child PATH (native, macOS/Linux):** `toolEnv` sets PATH = `childPath`: the tool's folder
  first, then the inherited PATH unchanged, then the usual tool folders. Before uploading
  on macOS, `missingHelper` checks that `unsquashfs` is reachable and says
  `brew install squashfs` if not. WSL runs keep their PATH.
- **No console windows on Windows:** every child process goes through `snapTool.command`,
  which calls `hideConsole` (`CREATE_NO_WINDOW`, in `proc_windows.go`).
- **Tests:** `go test ./...` (`tools_test.go`) covers path conversion, the WSL env hand-off,
  credential-not-on-command-line, output clean-up and native detection. CI runs the tests on
  Windows and macOS before building, so a failure blocks the release.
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
- **squashfs v1.4.1 on Windows:** its `FS` methods run names through `filepath.Clean`, so
  `meta/snap.yaml` becomes `meta\snap.yaml` and is then split on `/`, so every nested lookup
  fails on Windows only. `walkInto` enters directories one element at a time and reads bare
  file names. `strictFS` in `snapmeta_test.go` simulates the Windows behaviour on any OS.
- **CI must be all-or-nothing:** a build job that publishes its own file releases a partial
  version when another platform fails (v0.0.6 = Mac zip only). Only the separate `release`
  job (`needs: build`) publishes, after checking both files exist.
- **`[hidden]` vs `display:flex`:** author CSS like `.slot__empty { display: flex }` overrides
  the HTML `hidden` attribute, so "hidden" elements stayed visible (an empty slot showed a blank
  "Ready" card; a filled slot still showed the drop prompt). Fixed globally with
  `[hidden] { display: none !important; }`. Found only by rendering the UI.
- **UI visual check without the native window:** serve a scratch copy of `frontend/dist` with
  a `mock.js` that defines `window.go.main.App` / `window.runtime` (real `InspectSnap` JSON via
  `SNAPLIFT_TEST_SNAP=… SNAPLIFT_DUMP_JSON=… go test -run RealSnap`), and open it in the
  browser pane at 760×720.
- **Finder-launched apps get a bare PATH** (`/usr/bin:/bin:/usr/sbin:/sbin`, no
  `/opt/homebrew/bin`). Finding snapcraft by absolute path isn't enough: snapcraft's own
  subprocesses (`unsquashfs`) use the PATH it inherits. Terminal launches hide the bug.
- Wails file-picker filters on macOS: every filter's patterns are merged into **one**
  allowed-extensions list (`darwin/dialog.go`), with no "All files" choice, so `*.*` doesn't
  help and a bare name like `snapcraft-login` is read as an extension. Pass **no**
  filter when any file must be pickable (`WailsContext.m`: no filter means no
  restriction).
- `wsl.exe` exists on Windows even before WSL is installed (an inbox stub), so check that a
  distro actually runs (`wslUsable`), not just that the exe exists.
- `wsl.exe`'s own messages can be UTF-16 (NUL bytes between letters). Set `WSL_UTF8=1` and
  strip NULs (`cleanOutput` / `displayLine`).

### Open questions
- **The WSL route is untested on a real Windows machine.** It is built (0.0.3), unit-tested,
  and cross-compiles, but nobody has yet run an upload through WSL. Things to check: the first
  WSL call can take seconds to start the distro (the badge shows "Checking…"); `snap` inside
  WSL needs systemd (`[boot] systemd=true`); WSLENV forwarding with the real credential.
- **Code signing** is not set up (Apple Developer ID + notarization; Windows cert), so
  unsigned builds warn on first run. The workaround for each OS is in README "First launch".
  Windows 11 Smart App Control hard-blocks unsigned apps with no override, so those PCs
  need a signed build. The Developer ID Application cert is a different type from the Mac
  App Store certs in the Electron pipeline. Candidate: the AWS Secrets Manager setup in
  `../_memory/2026-11-25-mac-store-signing-secrets.md`.
- **Untested:** the local `build.bat` (CI's Windows build works), and the released
  Windows `.exe` has not been launched on a real Windows machine.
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

-------------------------

Date: 2026-11-30  
Title: First release: v0.0.2 published from the `release` branch  
Summary: Created `release` from `main` (`b3d4b2f`) with `git push origin main:release`. The
first CI run (Actions run 46396946016) passed both jobs: windows/amd64 and darwin/universal.
softprops/action-gh-release published GitHub Release `v0.0.2` (not a draft or
prerelease). Same pattern as Siperb-Electron's `build.yml`. The repo is public, so
resellers can download without a GitHub account.  
Result: https://github.com/Siperb/Snaplift/releases/tag/v0.0.2 with
`Snaplift_0.0.2_windows-amd64.exe` (11.3 MB) and `Snaplift_0.0.2_macos-universal.zip`
(6.8 MB). Both are unsigned. The Windows app can't find snapcraft in WSL yet.

-------------------------

Date: 2026-11-30  
Title: Windows: run snapcraft inside WSL  
Summary: Conrad asked for WSL support. Moved tool handling into `tools.go`: `snapTool`
(native, or through `wsl.exe`), a WSL fallback for detection on Windows, `wslpath`
conversion, the credential forwarded via `WSLENV` (never in the command line), `WSL_UTF8=1`
plus NUL/`\r` clean-up, and per-OS install hints. Found and fixed a second Windows bug on
the way: every child process opened a console window (`hideConsole` with `CREATE_NO_WINDOW`
in `proc_windows.go`). The badge shows "· WSL" and "Checking…" during re-checks. Added
`tools_test.go` (10 tests) and a `go test` step in CI before the build.  
Result: All 10 tests pass on macOS (including native snapcraft found, not via WSL). The
Windows `go vet` is clean, and a real Windows GUI `.exe` cross-compiles, as does the
Windows test binary. Not yet run on a real Windows machine. Version 0.0.3.

-------------------------

Date: 2026-11-30  
Title: Release v0.0.3 published; tests now run in CI on Windows + macOS  
Summary: Committed `9681730 Version 0.0.3` and pushed it to `main` and `release`. Actions run
46400226861 passed: the new Test step succeeded on windows-latest and macos-latest, then both
builds ran.  
Result: https://github.com/Siperb/Snaplift/releases/tag/v0.0.3 with
`Snaplift_0.0.3_windows-amd64.exe` (11.3 MB) and `Snaplift_0.0.3_macos-universal.zip`
(6.8 MB). An upload through WSL on a real Windows PC is still untested.

-------------------------

Date: 2026-11-30  
Title: First-launch steps for unsigned builds (README)  
Summary: Conrad downloaded the v0.0.3 Mac app from the Release and it was blocked.
Diagnosis on macOS 26.5.2: the app was intact (universal, ad-hoc signature valid) but
carried Chrome's quarantine flag, and Gatekeeper rejected it (no Developer ID).
Right-click → Open no longer bypasses this on macOS 15+. Conrad opened it via Privacy &
Security → Open Anyway (or `xattr -dr com.apple.quarantine`). Added a README "First launch"
section covering macOS (Open Anyway, or the xattr command) and Windows (SmartScreen More
info → Run anyway, Properties → Unblock, or `Unblock-File` with a wildcard; the Smart App
Control hard block).  
Result: Docs only. Version 0.0.4.

-------------------------

Date: 2026-11-30  
Title: Auth file: any name or extension  
Summary: Conrad runs Snaplift from the Desktop (macOS wouldn't let him put it in
Applications). Import couldn't select his `.auth` login. Cause: the picker filter
(`*.txt;*.login;*.cfg;*.key;snapcraft-login` + `*.*`), which Wails on macOS merges into one
allowed-extensions list, so `.auth` was greyed out (as was a file named `snapcraft-login`).
Fix: Import has no filter (any file; content checked afterwards), and auto-locate now
recognises `*.auth` / `*.cred` / `*.creds` / `*.credentials` by name and sniffs those
extensions too. `.gitignore` now covers those patterns. Added `auth_test.go` (4 tests).  
Result: 14/14 tests pass on macOS, Windows `go vet` is clean, and the 0.0.4 Mac build
launches. The picker itself wasn't clicked through in this session; the no-filter =
no-restriction behaviour was confirmed in the Wails source. Still Version 0.0.4.

-------------------------

Date: 2026-11-30  
Title: Pick and put: removed the Snap name field and the channel picker  
Summary: Conrad: "like Transporter, it should just be pick and put." Removed the typed
Snap name field: the name now comes from the picked files, and only the Open Snap Store
button uses it. Removed the edge/beta/candidate dropdown, which was my addition; the brief
was always edge (TestFlight-like) with promotion in the Snap Store. It's now a fixed
"Delivers to edge" chip. `Upload` lost its unused name argument. Added a non-blocking
warning when the AMD64 and ARM64 files are different snaps.  
Result: No leftover references; `app.js` parses; tests and Windows `go vet` pass; the
0.0.4 build launches; the binding regenerated as `Upload(arg1, arg2)`. The new layout
wasn't viewed by eye in this session. Still Version 0.0.4.

-------------------------

Date: 2026-11-30  
Title: Release v0.0.4 published  
Summary: Committed `594fa7a Version 0.0.4` (auth file with any extension, pick and put UI,
README first-launch steps) and pushed it to `main` and `release`. Actions run 46403142345:
Test and Build passed on windows-latest and macos-latest.  
Result: https://github.com/Siperb/Snaplift/releases/tag/v0.0.4 with
`Snaplift_0.0.4_windows-amd64.exe` (11.3 MB) and `Snaplift_0.0.4_macos-universal.zip`
(6.8 MB).

-------------------------

Date: 2026-11-30  
Title: First real upload failed: snapcraft couldn't find unsquashfs  
Summary: Conrad's first real delivery (siperb 1.11.245, amd64 + arm64, v0.0.4 launched from
the Desktop) failed for both arches: "Unsquashing snap file …", then "snapcraft internal
error: FileNotFoundError(2, …)", exit 70. The snapcraft log named `unsquashfs`. It *was*
installed (`/opt/homebrew/bin`, Homebrew squashfs, a snapcraft dependency), but the
Finder-launched app passes launchd's bare PATH, and snapcraft (found by absolute path) then
couldn't find its helper. Fix: `childPath` / `toolEnv` give native children the tool's
folder + inherited PATH + the usual folders; `missingHelper` adds a macOS pre-check with a
`brew install squashfs` hint. Added `path_test.go` (5 tests, including a Finder-PATH
reproduction).  
Result: 19/19 tests pass; Windows `go vet` is clean. End-to-end with the real snapcraft
9.2.0 on a dummy snap, store URLs pointed at 127.0.0.1:9 and a fake credential: the bare
PATH reproduces the exact failure (exit 70, unsquashfs); the new PATH unsquashes fine and
stops only at the fake credential. Version 0.0.5. A real upload with Conrad's credentials
is still to be confirmed by Conrad.

-------------------------

Date: 2026-11-30  
Title: Release v0.0.5 published  
Summary: Committed `9162b04 Version 0.0.5` (Finder-PATH / unsquashfs fix) and pushed it to
`main` and `release`. Actions run 46404295099: Test and Build passed on windows-latest and
macos-latest.  
Result: https://github.com/Siperb/Snaplift/releases/tag/v0.0.5 with
`Snaplift_0.0.5_windows-amd64.exe` (11.3 MB) and `Snaplift_0.0.5_macos-universal.zip`
(6.8 MB).

-------------------------

Date: 2026-11-30  
Title: Transporter-style snap details read from inside the snap  
Summary: Conrad asked for Transporter-like package details when a `.snap` is picked. Added
`snapmeta.go`: reads `meta/snap.yaml` + the icon straight out of the squashfs with the
pure-Go `CalebQ42/squashfs` v1.4.1 + `yaml.v3`, falling back to the filename. Redesigned
the slot into a card (icon, title, snap name, version, summary, arch · size · base · grade ·
confinement). Added warnings for different snaps or versions across the slots and for
`devel` grade. Fixtures in `testdata/` (xz, lzo, no-metadata) with `make-fixtures.sh`, and
5 new tests plus an opt-in real-snap test. Rendering the UI (mock backend fed with real
data) exposed an old bug: `hidden` was overridden by `display:flex`, so the drop prompt and
a blank card showed when they shouldn't. Fixed with `[hidden] { display:none !important }`.
The drop area now fills the slot.  
Result: Conrad's real `siperb_1.11.245` amd64/arm64 snaps (172 / 165 MB) read in about
0.1 s each: "SIPERB Softphone - SIP VoIP", 1.11.245, amd64/arm64, core20, stable, strict,
app `siperb`, 17.5 KB icon. The rendered card showed the real icon and details. 24/24 tests
pass; Windows `go vet` and test build are clean; the 0.0.6 build launches. Version 0.0.6.

-------------------------

Date: 2026-11-30  
Title: v0.0.6 Windows test failure; partial release; fixed in 0.0.7  
Summary: Committed `20ba7ab Version 0.0.6` and pushed it to `main` and `release`. Actions run
46406585857: the Windows **Test** step failed (Build skipped); macOS passed, and its job
still published Release v0.0.6 with **only the Mac zip**. The job log needs GitHub auth
(403), so the cause was found in the library source: squashfs v1.4.1 `FS.OpenFile` and
friends call `filepath.Clean`, which on Windows turns `meta/snap.yaml` into
`meta\snap.yaml`, and the lookup misses, so snap details would silently fall back to the
filename on Windows. Fix: `walkInto` (one path element per `fs.Sub`) and bare-name
`fs.ReadFile` / `fs.Stat`, plus `TestSnapMetaNeverPassesSeparators` with a `strictFS` that
rejects separators like Windows does (and proves the old call fails). CI restructured: the
build jobs only upload artifacts; a `release` job (`needs: build`) publishes once every
platform passed and both files exist.  
Result: 25/25 tests pass on macOS; real snaps still read via snap.yaml; Windows `go vet` and
test build are clean; the 0.0.7 build launches. Not yet run on the Windows CI runner.
Release v0.0.6 on GitHub is Mac-only. Conrad to delete it or leave it (gh isn't
authenticated here, and deleting needs his OK). Version 0.0.7.
