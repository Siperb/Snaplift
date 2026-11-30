/* Snap Uploader -- front-end.
   Talks to the Python backend through window.pywebview.api.
   Also exposes window.ui.* so Python can push live updates back in. */

(function () {
  "use strict";

  const state = {
    auth: null,            // {path, name, looks_valid}
    files: { amd64: null, arm64: null },   // SnapInfo per arch
    envReady: false,
    uploading: false,
  };

  // ---- helpers -----------------------------------------------------------
  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));
  const api = () => (window.pywebview && window.pywebview.api) || null;

  function fmtSize(bytes) {
    if (!bytes) return "";
    const u = ["B", "KB", "MB", "GB"];
    let i = 0, n = bytes;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return `${n.toFixed(n < 10 && i > 0 ? 1 : 0)} ${u[i]}`;
  }

  function log(line, cls) {
    const el = $("#log");
    const span = document.createElement("span");
    if (cls) span.className = cls;
    span.textContent = line + "\n";
    el.appendChild(span);
    el.scrollTop = el.scrollHeight;
  }

  // ---- environment / auth ------------------------------------------------
  async function refreshEnv() {
    const a = api();
    if (!a) return;
    const env = await a.detect_environment();
    state.envReady = env.ready;
    const badge = $("#env-badge");
    const text = $("#env-badge-text");
    const sc = env.tools.snapcraft;
    if (sc.found) {
      badge.className = "badge badge--ok";
      text.textContent = "snapcraft " + (sc.version ? sc.version.replace(/^snapcraft\s*/i, "") : "found");
      badge.title = sc.path;
    } else {
      badge.className = "badge badge--err";
      text.textContent = "snapcraft not found";
      badge.title = "Install snapcraft and restart";
      log("snapcraft CLI was not found on this machine.", "l-err");
      log("Install it (Linux: `sudo snap install snapcraft --classic`), then click the badge to re-check.");
    }
    updateDeliverState();
  }

  function setAuth(info) {
    state.auth = info;
    const dot = $("#auth-dot");
    const detail = $("#auth-detail");
    if (info && info.ok !== false) {
      dot.className = "dot dot--ok";
      detail.textContent = info.name + "  —  " + info.path;
      detail.title = info.path;
    } else {
      dot.className = "dot dot--idle";
      detail.textContent = "No auth file selected";
    }
    updateDeliverState();
  }

  async function autoLocateAuth(quiet) {
    const a = api();
    if (!a) return;
    const res = await a.locate_auth();
    if (res && res.ok) {
      setAuth(res);
      log("Auth file located: " + res.path, "l-ok");
    } else if (!quiet) {
      log("No auth file found next to the app. Use “Import auth file…”.");
    }
  }

  async function importAuth() {
    const a = api();
    const res = await a.import_auth();
    if (res && res.ok) {
      setAuth(res);
      log("Imported credentials → " + res.path, "l-ok");
    } else if (res && res.error) {
      log("Import cancelled: " + res.error);
    }
  }

  // ---- file slots --------------------------------------------------------
  function renderSlot(arch) {
    const slot = $(`.slot[data-arch="${arch}"]`);
    const drop = $(".slot__drop", slot);
    const empty = $(".slot__empty", slot);
    const file = $(".slot__file", slot);
    const info = state.files[arch];

    if (!info) {
      drop.classList.remove("filled");
      empty.hidden = false;
      file.hidden = true;
      return;
    }
    drop.classList.add("filled");
    empty.hidden = true;
    file.hidden = false;
    $(".slot__file-name", slot).textContent = info.name + (info.version ? "  " + info.version : "");
    const meta = [];
    if (info.arch_label) meta.push(info.arch_label);
    if (info.size) meta.push(fmtSize(info.size));
    $(".slot__file-meta", slot).textContent = meta.join("  ·  ");

    const stateBadge = $(".slot__state", slot);
    if (info.arch && info.arch !== arch) {
      stateBadge.className = "slot__state badge badge--busy";
      stateBadge.textContent = "Arch mismatch?";
      stateBadge.title = `Filename looks like ${info.arch}, placed in the ${arch} slot`;
    } else if (!info.valid) {
      stateBadge.className = "slot__state badge badge--busy";
      stateBadge.textContent = "Check file";
      stateBadge.title = info.note || "May not be a valid snap";
    } else {
      stateBadge.className = "slot__state badge badge--muted";
      stateBadge.textContent = "Ready";
      stateBadge.title = "";
    }
  }

  async function addFile(arch, path) {
    const a = api();
    const info = await a.inspect_snap(path);
    state.files[arch] = info;
    renderSlot(arch);
    log(`Added ${arch}: ${info.name} ${info.version} (${info.arch_label})`);
    if (!info.valid && info.note) log("  ⚠ " + info.note, "l-err");
    // auto-fill snap name if empty
    const nameInput = $("#snap-name");
    if (!nameInput.value && info.name) nameInput.value = info.name;
    updateDeliverState();
  }

  async function pickFile(arch) {
    const a = api();
    const path = await a.pick_snap(arch);
    if (path) addFile(arch, path);
  }

  function clearFile(arch) {
    state.files[arch] = null;
    renderSlot(arch);
    setBar(arch, 0, false);
    updateDeliverState();
  }

  // ---- deliver -----------------------------------------------------------
  function updateDeliverState() {
    const hasFile = state.files.amd64 || state.files.arm64;
    const ok = state.envReady && state.auth && state.auth.ok !== false && hasFile && !state.uploading;
    $("#btn-deliver").disabled = !ok;
    $("#btn-deliver").textContent = state.uploading ? "Delivering…" : "Deliver";
  }

  function setBar(arch, pct, indeterminate) {
    const slot = $(`.slot[data-arch="${arch}"]`);
    const prog = $(".slot__progress", slot);
    const bar = $(".slot__bar", slot);
    prog.classList.toggle("on", pct > 0 || indeterminate);
    bar.classList.toggle("indeterminate", !!indeterminate);
    if (!indeterminate) bar.style.width = pct + "%";
  }

  function setSlotState(arch, label, kind) {
    const slot = $(`.slot[data-arch="${arch}"]`);
    const badge = $(".slot__state", slot);
    badge.className = "slot__state badge badge--" + (kind || "muted");
    badge.textContent = label;
  }

  async function deliver() {
    if (state.uploading) return;
    const channel = $("#channel").value;
    const name = $("#snap-name").value.trim();
    const targets = ["amd64", "arm64"].filter((a) => state.files[a]);
    if (!targets.length) return;

    state.uploading = true;
    updateDeliverState();
    log(`\n=== Delivering ${targets.length} snap(s) to “${channel}” ===`, "l-cmd");

    const a = api();
    for (const arch of targets) {
      setSlotState(arch, "Uploading…", "busy");
      setBar(arch, 0, true);
      const res = await a.upload(state.files[arch].path, channel, name);
      // upload() resolves when the job finishes; live lines arrive via ui.log
      setBar(arch, res && res.code === 0 ? 100 : 0, false);
      if (res && res.code === 0) {
        setSlotState(arch, "Delivered ✓", "ok");
        log(`${arch}: delivered to ${channel}.`, "l-ok");
      } else {
        setSlotState(arch, "Failed", "err");
        log(`${arch}: upload failed (exit ${res ? res.code : "?"}).`, "l-err");
      }
    }
    log("=== Done ===", "l-cmd");
    state.uploading = false;
    updateDeliverState();
  }

  async function openDashboard() {
    const a = api();
    await a.open_dashboard($("#snap-name").value.trim());
  }

  // ---- drag & drop (best effort; falls back to picker) -------------------
  function wireDrop(arch) {
    const slot = $(`.slot[data-arch="${arch}"]`);
    const drop = $(".slot__drop", slot);
    ["dragenter", "dragover"].forEach((ev) =>
      drop.addEventListener(ev, (e) => { e.preventDefault(); drop.classList.add("dragover"); })
    );
    ["dragleave", "drop"].forEach((ev) =>
      drop.addEventListener(ev, () => drop.classList.remove("dragover"))
    );
    drop.addEventListener("drop", (e) => {
      e.preventDefault();
      const f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0];
      // Webviews rarely expose a real filesystem path. If we get one, use it;
      // otherwise fall back to the native picker.
      const p = f && (f.path || f.name);
      if (f && f.path) addFile(arch, f.path);
      else pickFile(arch);
    });
  }

  // ---- public surface for Python -----------------------------------------
  window.ui = {
    log: (line) => {
      let cls = "";
      if (/error|fail|traceback|denied/i.test(line)) cls = "l-err";
      else if (/success|uploaded|released|published|revision \d+/i.test(line)) cls = "l-ok";
      else if (/^\$ /.test(line)) cls = "l-cmd";
      log(line, cls);
    },
    progress: (arch, pct) => setBar(arch, pct, false),
  };

  // ---- boot --------------------------------------------------------------
  function wire() {
    $("#btn-locate-auth").addEventListener("click", () => autoLocateAuth(false));
    $("#btn-import-auth").addEventListener("click", importAuth);
    $("#btn-deliver").addEventListener("click", deliver);
    $("#btn-dashboard").addEventListener("click", openDashboard);
    $("#btn-clear-log").addEventListener("click", () => ($("#log").textContent = ""));
    $("#env-badge").addEventListener("click", refreshEnv);
    $("#snap-name").addEventListener("input", updateDeliverState);
    $$(".slot__pick").forEach((b) => b.addEventListener("click", () => pickFile(b.dataset.arch)));
    $$(".slot__clear").forEach((b) =>
      b.addEventListener("click", (e) => clearFile(e.target.closest(".slot").dataset.arch))
    );
    ["amd64", "arm64"].forEach(wireDrop);
  }

  function start() {
    wire();
    log("Snap Uploader ready.");
    refreshEnv();
    autoLocateAuth(true);
  }

  // pywebview injects its api just before 'pywebviewready'.
  if (window.pywebview && window.pywebview.api) start();
  else window.addEventListener("pywebviewready", start);
  // Fallback if opened as a plain file for layout preview.
  setTimeout(() => { if (!window.pywebview) { wire(); log("Preview mode (no backend)."); } }, 800);
})();
