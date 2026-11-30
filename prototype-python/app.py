#!/usr/bin/env python3
"""
Snap Uploader -- a Transporter-style GUI for delivering snaps to the
Snap Store edge channel.

Runs as a lightweight native window (pywebview -> WKWebView on macOS,
WebView2 on Windows). No installer required: run `python app.py`, or build a
single portable executable with build-mac.sh / build-win.bat.
"""

from __future__ import annotations

import os
import sys
import json
import queue
import threading
import webbrowser
from pathlib import Path

import backend

try:
    import webview  # pywebview
except ImportError:
    sys.stderr.write(
        "\nThis app needs 'pywebview'. Install it with:\n"
        "    python -m pip install pywebview\n\n"
    )
    raise


class Api:
    """Bridge exposed to the web UI as window.pywebview.api.*"""

    def __init__(self):
        self.window = None
        self.auth_path: str | None = None
        self._jobs: list[backend.UploadJob] = []

    # -- wiring ----------------------------------------------------------
    def _js(self, fn: str, *args):
        """Call a JS function window.ui.<fn>(...) safely from any thread."""
        if not self.window:
            return
        payload = ", ".join(json.dumps(a) for a in args)
        try:
            self.window.evaluate_js(f"window.ui && window.ui.{fn}({payload})")
        except Exception:
            pass

    # -- environment -----------------------------------------------------
    def detect_environment(self):
        return backend.detect_environment()

    # -- auth ------------------------------------------------------------
    def locate_auth(self):
        found = backend.find_auth_file()
        if not found:
            return {"ok": False}
        self.auth_path = found
        v = backend.validate_auth_file(found)
        v["ok"] = True
        v["path"] = found
        v["name"] = Path(found).name
        return v

    def import_auth(self):
        sel = self.window.create_file_dialog(
            webview.OPEN_DIALOG, allow_multiple=False,
            file_types=("Auth / login files (*.txt;*.login;*.cfg;*.*)",),
        )
        if not sel:
            return {"ok": False, "error": "no file chosen"}
        src = sel[0] if isinstance(sel, (list, tuple)) else sel
        v = backend.validate_auth_file(src)
        if not v.get("ok"):
            return v
        try:
            dest = backend.import_auth_file(src)
        except Exception as e:
            return {"ok": False, "error": str(e)}
        self.auth_path = dest
        return {"ok": True, "path": dest, "name": Path(dest).name,
                "looks_valid": v.get("looks_valid", False)}

    # -- snap files ------------------------------------------------------
    def pick_snap(self, arch):
        sel = self.window.create_file_dialog(
            webview.OPEN_DIALOG, allow_multiple=False,
            file_types=("Snap packages (*.snap)", "All files (*.*)"),
        )
        if not sel:
            return None
        return sel[0] if isinstance(sel, (list, tuple)) else sel

    def inspect_snap(self, path):
        return backend.inspect_snap(path)

    # -- upload ----------------------------------------------------------
    def upload(self, snap_path, channel, snap_name):
        """Blocking from the UI's await point; streams lines meanwhile."""
        sc = backend.find_tool("snapcraft")
        if not sc:
            self._js("log", "ERROR: snapcraft not found.")
            return {"code": 127}

        done = queue.Queue()
        arch = (backend.inspect_snap(snap_path).get("arch")) or ""

        def on_line(line):
            self._js("log", line)

        def on_done(code):
            done.put(code)

        job = backend.UploadJob(
            sc, snap_path, self.auth_path, channel=channel,
            on_line=on_line, on_done=on_done,
        )
        self._jobs.append(job)
        job.start()
        code = done.get()  # wait for this job to finish
        return {"code": code, "arch": arch}

    # -- dashboard -------------------------------------------------------
    def open_dashboard(self, snap_name):
        url = backend.dashboard_url(snap_name or None)
        webbrowser.open(url)
        self._js("log", "Opened Snap Store dashboard: " + url)
        return {"ok": True, "url": url}


def main():
    api = Api()
    index = backend.resource_dir() / "ui" / "index.html"
    if not index.exists():
        # when running from source the ui folder sits next to app.py
        index = Path(__file__).resolve().parent / "ui" / "index.html"

    window = webview.create_window(
        "Snap Uploader",
        url=str(index),
        js_api=api,
        width=760,
        height=720,
        min_size=(620, 600),
        background_color="#ececec",
    )
    api.window = window
    webview.start()


if __name__ == "__main__":
    main()
