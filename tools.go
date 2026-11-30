package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Tool detection: native first, then (Windows only) inside WSL.
//
// snapcraft is a Linux tool. On macOS it comes from Homebrew; on Windows it
// lives inside WSL, where the Windows PATH can't see it, so Snaplift runs it
// through wsl.exe. Every child process goes through snapTool.command so the
// WSL routing and hidden console windows apply everywhere.
// ---------------------------------------------------------------------------

type ToolStatus struct {
	Name    string `json:"name"`
	Found   bool   `json:"found"`
	Path    string `json:"path"`
	Version string `json:"version"`
	Via     string `json:"via"` // "native" or "wsl"
}

type EnvReport struct {
	Tools    map[string]ToolStatus `json:"tools"`
	Ready    bool                  `json:"ready"`
	Platform string                `json:"platform"`
	AppDir   string                `json:"app_dir"`
	Hint     string                `json:"hint"` // install guidance when snapcraft is missing
}

// snapTool is a located snapcraft / snap executable.
type snapTool struct {
	Name   string
	Path   string // native path, or the Linux path inside WSL
	ViaWSL bool
}

// command builds the process for this tool, routed through wsl.exe if needed.
func (t snapTool) command(ctx context.Context, args ...string) *exec.Cmd {
	var cmd *exec.Cmd
	if t.ViaWSL {
		cmd = exec.CommandContext(ctx, wslExe(), append([]string{"-e", t.Path}, args...)...)
	} else {
		cmd = exec.CommandContext(ctx, t.Path, args...)
	}
	hideConsole(cmd)
	return cmd
}

func (t snapTool) version() string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := t.command(ctx, "--version")
	cmd.Env = toolEnv(t, "")
	out, _ := cmd.CombinedOutput()
	return firstLine(cleanOutput(string(out)))
}

// locateTool finds a tool natively, or inside WSL on Windows.
func locateTool(name string) (snapTool, bool) {
	if p := findTool(name); p != "" {
		return snapTool{Name: name, Path: p}, true
	}
	if runtime.GOOS == "windows" {
		if p := findInWSL(name); p != "" {
			return snapTool{Name: name, Path: p, ViaWSL: true}, true
		}
	}
	return snapTool{Name: name}, false
}

func candidateDirs() []string {
	home, _ := os.UserHomeDir()
	return []string{
		"/snap/bin", "/usr/local/bin", "/opt/homebrew/bin", "/usr/bin",
		filepath.Join(home, ".local", "bin"),
	}
}

// findTool looks for a native executable on PATH and in known locations.
func findTool(cmd string) string {
	if p, err := exec.LookPath(cmd); err == nil {
		return p
	}
	suffixes := []string{""}
	if runtime.GOOS == "windows" {
		suffixes = []string{".exe", ".bat", ".cmd", ""}
	}
	for _, d := range candidateDirs() {
		for _, s := range suffixes {
			p := filepath.Join(d, cmd+s)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p
			}
		}
	}
	return ""
}

// DetectEnvironment reports snapcraft / snap availability.
func (a *App) DetectEnvironment() EnvReport {
	tools := map[string]ToolStatus{}
	for _, name := range []string{"snapcraft", "snap"} {
		st := ToolStatus{Name: name}
		if t, ok := locateTool(name); ok {
			st.Found = true
			st.Path = t.Path
			st.Version = t.version()
			st.Via = "native"
			if t.ViaWSL {
				st.Via = "wsl"
				st.Path = "WSL: " + t.Path
			}
		}
		tools[name] = st
	}
	rep := EnvReport{
		Tools:    tools,
		Ready:    tools["snapcraft"].Found,
		Platform: runtime.GOOS,
		AppDir:   appDir(),
	}
	if !rep.Ready {
		rep.Hint = installHint()
	}
	return rep
}

// installHint tells the user exactly how to get snapcraft on this OS.
func installHint() string {
	switch runtime.GOOS {
	case "windows":
		if wslExe() == "" || !wslUsable() {
			return "On Windows, Snaplift runs snapcraft inside WSL. Install WSL (PowerShell as administrator: wsl --install), restart, then in the Ubuntu terminal run: sudo snap install snapcraft --classic"
		}
		return "WSL is installed but snapcraft isn't. In the Ubuntu (WSL) terminal run: sudo snap install snapcraft --classic"
	case "darwin":
		return "Install snapcraft with Homebrew: brew install snapcraft"
	default:
		return "Install snapcraft: sudo snap install snapcraft --classic"
	}
}

// ---------------------------------------------------------------------------
// WSL helpers (Windows only; all return "" / false elsewhere)
// ---------------------------------------------------------------------------

func wslExe() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	if p, err := exec.LookPath("wsl.exe"); err == nil {
		return p
	}
	p := filepath.Join(os.Getenv("SystemRoot"), "System32", "wsl.exe")
	if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
		return p
	}
	return ""
}

// wslUsable reports whether WSL has a working default distro. wsl.exe ships
// with Windows even before WSL is installed, so its presence alone proves
// nothing.
func wslUsable() bool {
	wsl := wslExe()
	if wsl == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, wsl, "-e", "sh", "-c", "true")
	hideConsole(cmd)
	return cmd.Run() == nil
}

// findInWSL returns the Linux path of a tool inside the default WSL distro.
// A login shell puts /snap/bin on PATH; /snap/bin is also checked directly.
// name is always a constant ("snapcraft" / "snap"), never user input.
func findInWSL(name string) string {
	wsl := wslExe()
	if wsl == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	script := "command -v " + name + " 2>/dev/null || { [ -x /snap/bin/" + name + " ] && echo /snap/bin/" + name + "; } || true"
	cmd := exec.CommandContext(ctx, wsl, "-e", "sh", "-lc", script)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "WSL_UTF8=1")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	if p := lastLine(cleanOutput(string(out))); strings.HasPrefix(p, "/") {
		return p
	}
	return ""
}

// toWSLPath converts a Windows path to the path WSL sees, using wslpath
// (which respects custom automount roots and \\wsl$ paths), with a fallback
// for the default /mnt/<drive> layout.
func toWSLPath(winPath string) string {
	if wsl := wslExe(); wsl != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, wsl, "-e", "wslpath", "-a", winPath)
		hideConsole(cmd)
		cmd.Env = append(os.Environ(), "WSL_UTF8=1")
		if out, err := cmd.Output(); err == nil {
			if p := lastLine(cleanOutput(string(out))); strings.HasPrefix(p, "/") {
				return p
			}
		}
	}
	return manualWSLPath(winPath)
}

// manualWSLPath: C:\Users\me\app.snap -> /mnt/c/Users/me/app.snap
func manualWSLPath(p string) string {
	if len(p) >= 2 && p[1] == ':' {
		return "/mnt/" + strings.ToLower(p[:1]) + strings.ReplaceAll(p[2:], `\`, "/")
	}
	return strings.ReplaceAll(p, `\`, "/")
}

// toolEnv is the environment for running a tool. The store credential goes in
// the environment, never on the command line (where other processes can read
// it). Into WSL it is forwarded with WSLENV; the /u flag means "only when
// going from Windows into WSL". os/exec uses the last value of a duplicated
// key, so appending overrides safely.
func toolEnv(t snapTool, cred string) []string {
	env := append(os.Environ(), "PYTHONUNBUFFERED=1")
	if !t.ViaWSL && runtime.GOOS != "windows" {
		env = append(env, "PATH="+childPath(t.Path, os.Getenv("PATH")))
	}
	if cred != "" {
		env = append(env, "SNAPCRAFT_STORE_CREDENTIALS="+cred)
	}
	if t.ViaWSL {
		forward := "PYTHONUNBUFFERED/u"
		if cred != "" {
			forward = "SNAPCRAFT_STORE_CREDENTIALS/u:" + forward
		}
		if cur := os.Getenv("WSLENV"); cur != "" {
			forward = cur + ":" + forward
		}
		env = append(env, "WSLENV="+forward, "WSL_UTF8=1")
	}
	return env
}

// childPath is the PATH for a native child process. An app launched from
// Finder gets launchd's bare PATH (/usr/bin:/bin:/usr/sbin:/sbin), without
// /opt/homebrew/bin, so snapcraft could not run its own helper `unsquashfs`
// ("FileNotFoundError ... 'unsquashfs'"). Order: the tool's own folder first
// (its helpers are installed alongside it), then the inherited PATH unchanged,
// then the usual tool folders as a fallback. Duplicates are dropped.
func childPath(toolPath, current string) string {
	var dirs []string
	if toolPath != "" {
		dirs = append(dirs, filepath.Dir(toolPath))
	}
	dirs = append(dirs, filepath.SplitList(current)...)
	dirs = append(dirs, candidateDirs()...)
	seen := map[string]bool{}
	var out []string
	for _, d := range dirs {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

// lookPathIn finds an executable in an explicit PATH list.
func lookPathIn(name, pathList string) string {
	for _, d := range filepath.SplitList(pathList) {
		p := filepath.Join(d, name)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// missingHelper explains a helper that snapcraft needs but can't find, or
// returns "". On macOS (Homebrew snapcraft) uploading unpacks the snap with
// unsquashfs; snap-installed snapcraft on Linux / WSL bundles its own.
func missingHelper(t snapTool) string {
	if t.ViaWSL || runtime.GOOS != "darwin" {
		return ""
	}
	if lookPathIn("unsquashfs", childPath(t.Path, os.Getenv("PATH"))) == "" {
		return "snapcraft needs unsquashfs to read the snap, and it isn't installed. Install it with: brew install squashfs"
	}
	return ""
}

// ---------------------------------------------------------------------------
// Output clean-up
// ---------------------------------------------------------------------------

// cleanOutput strips the NULs wsl.exe emits when it writes UTF-16, and the
// carriage returns of Windows line endings.
func cleanOutput(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	return strings.ReplaceAll(s, "\r", "")
}

// displayLine prepares one streamed output line for the log: NULs removed,
// and for progress output that redraws with \r, only the final state kept.
func displayLine(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	parts := strings.Split(s, "\r")
	for i := len(parts) - 1; i >= 0; i-- {
		if strings.TrimSpace(parts[i]) != "" {
			return parts[i]
		}
	}
	return ""
}

func firstLine(s string) string {
	for _, ln := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			return t
		}
	}
	return ""
}

func lastLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}
