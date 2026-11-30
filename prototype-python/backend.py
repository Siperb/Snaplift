"""
Snap Uploader -- backend logic.

Pure-Python, no third-party dependencies. Handles:
  * locating the snapcraft CLI
  * locating / importing the Snap Store auth (exported-login) file
  * inspecting .snap files (name / version / architecture)
  * uploading a .snap to a channel (default: edge) while streaming output

The UI layer (app.py / pywebview) imports this module and calls into it.
Everything here is also usable head-less, which keeps it testable.
"""

from __future__ import annotations

import os
import re
import sys
import shutil
import struct
import subprocess
import threading
from dataclasses import dataclass, asdict
from pathlib import Path

# ---------------------------------------------------------------------------
# Paths
# ---------------------------------------------------------------------------

def app_dir() -> Path:
    """Folder the app lives in.

    When frozen by PyInstaller we want the directory that *contains* the
    executable (so the auth file can sit next to the portable binary), not the
    temporary _MEIPASS unpack dir.
    """
    if getattr(sys, "frozen", False):
        return Path(sys.executable).resolve().parent
    return Path(__file__).resolve().parent


def resource_dir() -> Path:
    """Folder bundled read-only resources (the ui/ folder) live in."""
    if getattr(sys, "frozen", False):
        # PyInstaller unpacks data files to _MEIPASS
        return Path(getattr(sys, "_MEIPASS", app_dir()))
    return Path(__file__).resolve().parent


# ---------------------------------------------------------------------------
# Architecture helpers -- the app is always aware of both platforms.
# ---------------------------------------------------------------------------

ARCHES = ("amd64", "arm64")

ARCH_LABELS = {
    "amd64": "AMD64 (x86-64)",
    "arm64": "ARM64 (aarch64)",
}

# Map every alias snap filenames / debian use onto our two canonical arches.
_ARCH_ALIASES = {
    "amd64": "amd64",
    "x86_64": "amd64",
    "x8664": "amd64",
    "arm64": "arm64",
    "aarch64": "arm64",
}


def normalise_arch(token: str) -> str | None:
    t = token.lower().replace("-", "").replace("_", "")
    return _ARCH_ALIASES.get(t)


# ---------------------------------------------------------------------------
# snapcraft / snap CLI detection
# ---------------------------------------------------------------------------

def _candidate_paths(cmd: str) -> list[str]:
    """Places snapcraft/snap might live on macOS / Windows / Linux."""
    extra = [
        "/snap/bin",
        "/usr/local/bin",
        "/opt/homebrew/bin",
        "/usr/bin",
        str(Path.home() / ".local" / "bin"),
    ]
    found = []
    for d in extra:
        for suffix in ("", ".exe", ".bat", ".cmd"):
            p = Path(d) / (cmd + suffix)
            if p.exists():
                found.append(str(p))
    return found


def find_tool(cmd: str) -> str | None:
    """Return a path to `cmd` on PATH or in a known location, else None."""
    found = shutil.which(cmd)
    if found:
        return found
    cands = _candidate_paths(cmd)
    return cands[0] if cands else None


def _tool_version(path: str) -> str:
    try:
        out = subprocess.run(
            [path, "--version"],
            capture_output=True, text=True, timeout=20,
        )
        txt = (out.stdout or out.stderr or "").strip().splitlines()
        return txt[0].strip() if txt else ""
    except Exception:
        return ""


@dataclass
class ToolStatus:
    name: str
    found: bool
    path: str = ""
    version: str = ""

    def dict(self):
        return asdict(self)


def detect_environment() -> dict:
    """Report on snapcraft + snap availability. Called on startup and refresh."""
    tools = {}
    for name in ("snapcraft", "snap"):
        p = find_tool(name)
        tools[name] = ToolStatus(
            name=name,
            found=bool(p),
            path=p or "",
            version=_tool_version(p) if p else "",
        ).dict()
    return {
        "tools": tools,
        "ready": tools["snapcraft"]["found"],
        "platform": sys.platform,
        "app_dir": str(app_dir()),
    }


# ---------------------------------------------------------------------------
# Auth file (exported snapcraft login / store credentials)
# ---------------------------------------------------------------------------

# Filenames we will treat as an exported-login credential by default.
_AUTH_PATTERNS = [
    re.compile(r"snapcraft[-_.]?login", re.I),
    re.compile(r"snap[-_.]?store[-_.]?cred", re.I),
    re.compile(r"snap[-_.]?auth", re.I),
    re.compile(r"\.snapcraft[-_.]?login$", re.I),
    re.compile(r"exported[-_.]?login", re.I),
]


_TOKEN_RE = re.compile(r"^[A-Za-z0-9+/=_.\-]{80,}$")

# Files that are never credentials even if a keyword appears inside them.
_AUTH_DENY_NAMES = {
    "readme", "license", "licence", "requirements", "changelog",
    "makefile", "dockerfile",
}


def _looks_like_credential(path: Path) -> bool:
    """A quick content sniff for an exported snapcraft login.

    Exported logins are a long opaque token (optionally preceded by a
    `snapcraft export-login` comment header). We require that strong shape
    rather than a loose keyword match, so project files like .gitignore or
    requirements.txt are not mistaken for credentials.
    """
    if path.name.lower().split(".")[0] in _AUTH_DENY_NAMES:
        return False
    try:
        if path.stat().st_size > 200_000:
            return False
        text = path.read_text(errors="ignore")
    except Exception:
        return False
    lines = [ln.strip() for ln in text.splitlines() if ln.strip()]
    if not lines:
        return False
    # A long opaque token line is the defining feature.
    has_token = any(_TOKEN_RE.match(ln) for ln in lines)
    low = text.lower()
    strong_phrase = "macaroon" in low or "exported login" in low
    return has_token or strong_phrase


def find_auth_file(search_dir: Path | None = None) -> str | None:
    """Look for a credential file next to the app (default behaviour)."""
    search_dir = search_dir or app_dir()
    candidates: list[Path] = []
    try:
        entries = sorted(search_dir.iterdir())
    except Exception:
        entries = []
    # 1. name match
    for p in entries:
        if not p.is_file():
            continue
        if any(pat.search(p.name) for pat in _AUTH_PATTERNS):
            candidates.append(p)
    # 2. content sniff for anything else small & tokenish (skip dotfiles)
    if not candidates:
        for p in entries:
            if p.name.startswith("."):
                continue
            if p.is_file() and p.suffix.lower() in ("", ".txt", ".login", ".cfg", ".key"):
                if _looks_like_credential(p):
                    candidates.append(p)
    return str(candidates[0]) if candidates else None


def validate_auth_file(path: str) -> dict:
    p = Path(path)
    if not p.exists() or not p.is_file():
        return {"ok": False, "error": "File does not exist."}
    try:
        content = p.read_text(errors="ignore").strip()
    except Exception as e:
        return {"ok": False, "error": f"Cannot read file: {e}"}
    if not content:
        return {"ok": False, "error": "File is empty."}
    return {
        "ok": True,
        "path": str(p),
        "name": p.name,
        "looks_valid": _looks_like_credential(p),
    }


def read_credential(path: str) -> str:
    """Return the token to feed snapcraft via SNAPCRAFT_STORE_CREDENTIALS."""
    return Path(path).read_text(errors="ignore").strip()


def import_auth_file(source: str, dest_dir: Path | None = None) -> str:
    """Copy a user-picked exported-login into the app folder as the default."""
    dest_dir = dest_dir or app_dir()
    dest = dest_dir / "snapcraft-login"
    shutil.copyfile(source, dest)
    return str(dest)


# ---------------------------------------------------------------------------
# .snap file inspection
# ---------------------------------------------------------------------------

@dataclass
class SnapInfo:
    path: str
    name: str
    version: str
    arch: str | None          # canonical amd64 / arm64 / None
    arch_label: str
    size: int
    valid: bool
    note: str = ""

    def dict(self):
        return asdict(self)


def _squashfs_arch_hint(path: Path) -> None:
    # Reserved for future deep inspection; filename parsing is sufficient and
    # avoids unpacking squashfs. Kept as a hook.
    return None


_SNAP_NAME_RE = re.compile(
    r"^(?P<name>.+?)_(?P<version>[^_]+)_(?P<arch>[A-Za-z0-9]+)\.snap$"
)


def inspect_snap(path: str) -> dict:
    p = Path(path)
    info = SnapInfo(
        path=str(p), name=p.stem, version="", arch=None,
        arch_label="Unknown", size=0, valid=False,
    )
    if not p.exists() or not p.is_file():
        info.note = "File not found."
        return info.dict()
    info.size = p.stat().st_size
    if p.suffix.lower() != ".snap":
        info.note = "Not a .snap file."
        return info.dict()

    # Verify it is actually a squashfs image (snaps are squashfs).
    try:
        with open(p, "rb") as fh:
            magic = fh.read(4)
        # squashfs little-endian magic 'hsqs'
        info.valid = magic == b"hsqs"
        if not info.valid:
            info.note = "File is not a squashfs snap image."
    except Exception as e:
        info.note = f"Could not read file: {e}"

    m = _SNAP_NAME_RE.match(p.name)
    if m:
        info.name = m.group("name")
        info.version = m.group("version")
        a = normalise_arch(m.group("arch"))
        info.arch = a
        info.arch_label = ARCH_LABELS.get(a, m.group("arch"))
    else:
        # Fall back: scan filename tokens for an arch.
        for token in re.split(r"[._-]", p.stem):
            a = normalise_arch(token)
            if a:
                info.arch = a
                info.arch_label = ARCH_LABELS.get(a, token)
                break
        if not info.arch:
            info.note = (info.note + " " if info.note else "") + \
                "Architecture not detected from filename."
    return info.dict()


# ---------------------------------------------------------------------------
# Upload
# ---------------------------------------------------------------------------

def _snapcraft_env(auth_path: str | None) -> dict:
    env = dict(os.environ)
    if auth_path:
        try:
            env["SNAPCRAFT_STORE_CREDENTIALS"] = read_credential(auth_path)
        except Exception:
            pass
    # Make snapcraft non-interactive / CI friendly where possible.
    env.setdefault("SNAPCRAFT_BUILD_ENVIRONMENT", env.get("SNAPCRAFT_BUILD_ENVIRONMENT", ""))
    env["PYTHONUNBUFFERED"] = "1"
    return env


def build_upload_command(snapcraft_path: str, snap_file: str,
                         channel: str = "edge") -> list[str]:
    cmd = [snapcraft_path, "upload", snap_file]
    if channel:
        cmd.append(f"--release={channel}")
    return cmd


class UploadJob:
    """Runs a single snapcraft upload, streaming each output line to a callback."""

    def __init__(self, snapcraft_path: str, snap_file: str, auth_path: str | None,
                 channel: str = "edge", on_line=None, on_done=None):
        self.snapcraft_path = snapcraft_path
        self.snap_file = snap_file
        self.auth_path = auth_path
        self.channel = channel
        self.on_line = on_line or (lambda s: None)
        self.on_done = on_done or (lambda code: None)
        self._proc: subprocess.Popen | None = None
        self._thread: threading.Thread | None = None
        self._cancelled = False

    def start(self):
        self._thread = threading.Thread(target=self._run, daemon=True)
        self._thread.start()

    def cancel(self):
        self._cancelled = True
        if self._proc and self._proc.poll() is None:
            try:
                self._proc.terminate()
            except Exception:
                pass

    def _run(self):
        cmd = build_upload_command(self.snapcraft_path, self.snap_file, self.channel)
        self.on_line(f"$ {' '.join(cmd)}")
        try:
            self._proc = subprocess.Popen(
                cmd,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                text=True,
                bufsize=1,
                env=_snapcraft_env(self.auth_path),
                cwd=str(Path(self.snap_file).parent),
            )
        except FileNotFoundError:
            self.on_line("ERROR: snapcraft executable not found.")
            self.on_done(127)
            return
        except Exception as e:
            self.on_line(f"ERROR: failed to start snapcraft: {e}")
            self.on_done(1)
            return

        assert self._proc.stdout is not None
        for line in self._proc.stdout:
            if self._cancelled:
                break
            self.on_line(line.rstrip("\n"))
        code = self._proc.wait()
        if self._cancelled:
            self.on_line("Upload cancelled.")
        self.on_done(code)


# ---------------------------------------------------------------------------
# Snap Store dashboard URL (for promoting edge -> stable in the browser)
# ---------------------------------------------------------------------------

def dashboard_url(snap_name: str | None = None) -> str:
    base = "https://snapcraft.io/snaps"
    if snap_name:
        return f"https://snapcraft.io/{snap_name}/releases"
    return base
