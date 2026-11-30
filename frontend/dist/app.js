/* Snaplift -- front-end (Wails build).
   Talks to the Go backend through window.go.main.App.*
   Live upload output arrives via the Wails "log" event. */

(function () {
  "use strict";

  const state = {
    auth: null,
    files: { amd64: null, arm64: null },
    envReady: false,
    uploading: false,
  };

  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));
  const App = () => (window.go && window.go.main && window.go.main.App) || null;
  const RT = () => window.runtime || null;

  function fmtSize(bytes) {
    if (!bytes) return "";
    const u = ["B", "KB", "MB", "GB"];
    let i = 0, n = bytes;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return `${n.toFixed(n < 10 && i > 0 ? 1 : 0)} ${u[i]}`;
  }

  function logLine(line, cls) {
    const el = $("#log");
    const span = document.createElement("span");
    if (cls) span.className = cls;
    span.textContent = line + "\n";
    el.appendChild(span);
    el.scrollTop = el.scrollHeight;
  }

  function autoLog(line) {
    let cls = "";
    if (/error|fail|traceback|denied|not found/i.test(line)) cls = "l-err";
    else if (/success|uploaded|released|published|revision \d+|processing/i.test(line)) cls = "l-ok";
    else if (/^\$ /.test(line)) cls = "l-cmd";
    logLine(line, cls);
  }

  // ---- environment / auth ------------------------------------------------
  async function refreshEnv() {
    const a = App();
    if (!a) return;
    $("#env-badge").className = "badge badge--muted";
    $("#env-badge-text").textContent = "Checking…";
    const env = await a.DetectEnvironment();
    state.envReady = env.ready;
    const badge = $("#env-badge");
    const text = $("#env-badge-text");
    const sc = env.tools.snapcraft;
    if (sc.found) {
      badge.className = "badge badge--ok";
      text.textContent = "snapcraft " + (sc.version ? sc.version.replace(/^snapcraft\s*/i, "") : "found") +
        (sc.via === "wsl" ? " · WSL" : "");
      badge.title = sc.path;
      if (sc.via === "wsl") logLine("Using snapcraft inside WSL: " + sc.path.replace(/^WSL:\s*/, ""));
    } else {
      badge.className = "badge badge--err";
      text.textContent = "snapcraft not found";
      badge.title = env.hint || "Install snapcraft and click to re-check";
      logLine("snapcraft CLI was not found on this machine.", "l-err");
      logLine((env.hint || "Install snapcraft.") + " Then click the badge to re-check.");
    }
    updateDeliverState();
  }

  function setAuth(info) {
    state.auth = info;
    const dot = $("#auth-dot");
    const detail = $("#auth-detail");
    if (info && info.ok) {
      dot.className = "dot dot--ok";
      detail.textContent = info.name + "  —  " + info.path;
      detail.title = info.path;
      if (info.looks_valid === false) {
        dot.className = "dot dot--busy";
        detail.textContent += "  (unrecognised format?)";
      }
    } else {
      dot.className = "dot dot--idle";
      detail.textContent = "No auth file selected";
    }
    updateDeliverState();
  }

  async function autoLocateAuth(quiet) {
    const a = App();
    if (!a) return;
    const res = await a.LocateAuth();
    if (res && res.ok) {
      setAuth(res);
      logLine("Auth file located: " + res.path, "l-ok");
    } else if (!quiet) {
      logLine("No auth file found next to the app. Use “Import auth file…”.");
    }
  }

  async function importAuth() {
    const res = await App().ImportAuth();
    if (res && res.ok) {
      setAuth(res);
      logLine("Imported credentials → " + res.path, "l-ok");
    } else if (res && res.error) {
      logLine("Import cancelled: " + res.error);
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
    // Transporter-style card: the snap's own icon, title, version and details.
    const wrap = $(".slot__icon-wrap", slot);
    const img = $(".slot__icon", slot);
    const letter = $(".slot__icon-letter", slot);
    if (info.icon) {
      img.src = info.icon;
      img.hidden = false;
      letter.textContent = "";
      wrap.classList.add("has-icon");
    } else {
      img.removeAttribute("src");
      img.hidden = true;
      letter.textContent = (info.title || info.name || "?").charAt(0).toUpperCase();
      wrap.classList.remove("has-icon");
    }
    $(".slot__file-name", slot).textContent = info.title || info.name;
    $(".slot__file-id", slot).textContent = info.title && info.title !== info.name ? info.name : "";
    $(".slot__file-version", slot).textContent = info.version ? "Version " + info.version : "";
    $(".slot__file-summary", slot).textContent = info.summary || "";
    $(".slot__file-meta", slot).textContent =
      [info.arch_label, fmtSize(info.size), info.base, info.grade, info.confinement].filter(Boolean).join("  ·  ");
    $(".slot__file", slot).title =
      (info.apps && info.apps.length ? "Apps: " + info.apps.join(", ") + "\n" : "") +
      (info.license ? "License: " + info.license + "\n" : "") +
      (info.source === "snap.yaml" ? "Details read from the snap's meta/snap.yaml" : "Details from the filename");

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

  // Like Transporter: pick and put, nothing to type. Builds always go to
  // edge; promotion to a release channel happens in the Snap Store.
  const CHANNEL = "edge";

  // The snap's name comes from the picked files (AMD64 first).
  function snapName() {
    const f = state.files.amd64 || state.files.arm64;
    return f && f.name ? f.name : "";
  }

  // The two slots should hold the same snap; different names is almost
  // always a mistake, so say so (without blocking).
  function checkSameSnap() {
    const a = state.files.amd64, b = state.files.arm64;
    if (!a || !b || !a.name || !b.name) return;
    if (a.name !== b.name) {
      logLine(`⚠ The AMD64 and ARM64 files are different snaps (${a.name} vs ${b.name}).`, "l-err");
    } else if (a.version && b.version && a.version !== b.version) {
      logLine(`⚠ AMD64 is version ${a.version} but ARM64 is ${b.version}.`, "l-err");
    }
  }

  // What Snaplift learned about a newly added snap.
  function describeSnap(arch, info) {
    const from = info.source === "snap.yaml" ? "" : " (from filename)";
    logLine(`Added ${arch}: ${info.title || info.name} ${info.version} · ${info.arch_label}${from}`);
    if (info.note) logLine("  ⚠ " + info.note, "l-err");
    if (info.grade === "devel") {
      logLine(`  ℹ ${info.name} is grade "devel": fine for edge, but the Snap Store won't let it be promoted to candidate or stable.`);
    }
  }

  async function addFile(arch, path) {
    const info = await App().InspectSnap(path);
    state.files[arch] = info;
    renderSlot(arch);
    describeSnap(arch, info);
    checkSameSnap();
    updateDeliverState();
  }

  async function pickFile(arch) {
    const path = await App().PickSnap(arch);
    if (path) addFile(arch, path);
  }

  function clearFile(arch) {
    state.files[arch] = null;
    renderSlot(arch);
    setBar(arch, 0, false);
    updateDeliverState();
  }

  // Route a dropped file to the slot matching its detected architecture.
  async function routeDroppedPath(path) {
    if (!/\.snap$/i.test(path)) return;
    const info = await App().InspectSnap(path);
    let arch = info.arch;
    if (!arch) arch = state.files.amd64 ? "arm64" : "amd64"; // best guess
    state.files[arch] = info;
    renderSlot(arch);
    describeSnap(arch, info);
    checkSameSnap();
    updateDeliverState();
  }

  // ---- deliver -----------------------------------------------------------
  function updateDeliverState() {
    const hasFile = state.files.amd64 || state.files.arm64;
    const ok = state.envReady && state.auth && state.auth.ok && hasFile && !state.uploading;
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
    const channel = CHANNEL;
    const targets = ["amd64", "arm64"].filter((a) => state.files[a]);
    if (!targets.length) return;

    state.uploading = true;
    updateDeliverState();
    logLine(`\n=== Delivering ${targets.length} snap(s) to “${channel}” ===`, "l-cmd");

    for (const arch of targets) {
      setSlotState(arch, "Uploading…", "busy");
      setBar(arch, 0, true);
      const res = await App().Upload(state.files[arch].path, channel);
      setBar(arch, res && res.code === 0 ? 100 : 0, false);
      if (res && res.code === 0) {
        setSlotState(arch, "Delivered ✓", "ok");
        logLine(`${arch}: delivered to ${channel}.`, "l-ok");
      } else {
        setSlotState(arch, "Failed", "err");
        logLine(`${arch}: upload failed (exit ${res ? res.code : "?"}).`, "l-err");
      }
    }
    logLine("=== Done ===", "l-cmd");
    state.uploading = false;
    updateDeliverState();
  }

  async function openDashboard() {
    await App().OpenDashboard(snapName());
  }

  // ---- drag & drop (Wails native file drop -> real paths) ----------------
  function wireDropVisuals(arch) {
    const slot = $(`.slot[data-arch="${arch}"]`);
    const drop = $(".slot__drop", slot);
    ["dragenter", "dragover"].forEach((ev) =>
      drop.addEventListener(ev, (e) => { e.preventDefault(); drop.classList.add("dragover"); })
    );
    ["dragleave", "drop"].forEach((ev) =>
      drop.addEventListener(ev, (e) => { e.preventDefault(); drop.classList.remove("dragover"); })
    );
  }

  // ---- boot --------------------------------------------------------------
  function wire() {
    $("#btn-locate-auth").addEventListener("click", () => autoLocateAuth(false));
    $("#btn-import-auth").addEventListener("click", importAuth);
    $("#btn-deliver").addEventListener("click", deliver);
    $("#btn-dashboard").addEventListener("click", openDashboard);
    $("#btn-clear-log").addEventListener("click", () => ($("#log").textContent = ""));
    $("#env-badge").addEventListener("click", refreshEnv);
    $$(".slot__pick").forEach((b) => b.addEventListener("click", () => pickFile(b.dataset.arch)));
    $$(".slot__clear").forEach((b) =>
      b.addEventListener("click", (e) => clearFile(e.target.closest(".slot").dataset.arch))
    );
    ["amd64", "arm64"].forEach(wireDropVisuals);
  }

  function wireRuntime() {
    const rt = RT();
    if (!rt) return;
    rt.EventsOn("log", (line) => autoLog(String(line)));
    if (rt.OnFileDrop) {
      rt.OnFileDrop((x, y, paths) => {
        (paths || []).forEach(routeDroppedPath);
      }, true);
    }
  }

  async function showVersion() {
    try {
      const v = await App().GetVersion();
      $("#app-version").textContent = v === "dev" ? "dev" : "v" + v;
      return v;
    } catch (e) {
      return "";
    }
  }

  function start() {
    if (/Mac/i.test(navigator.platform || navigator.userAgent)) document.body.classList.add("is-mac");
    wire();
    wireRuntime();
    showVersion().then((v) =>
      logLine("Snaplift " + (v && v !== "dev" ? "v" + v : "(dev build)") + " ready.")
    );
    refreshEnv();
    autoLocateAuth(true);
  }

  // Wait until the Wails runtime + bindings are injected.
  function boot(attempt) {
    if (App() && RT()) { start(); return; }
    if (attempt > 100) { wire(); logLine("Backend not reachable."); return; }
    setTimeout(() => boot((attempt || 0) + 1), 50);
  }
  window.addEventListener("DOMContentLoaded", () => boot(0));
})();
