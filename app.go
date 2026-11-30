package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the Wails-bound backend. Its exported methods are callable from the
// frontend as window.go.main.App.<Method>().
type App struct {
	ctx      context.Context
	authPath string
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	wr.EventsOn(ctx, "frontend:ready", func(...interface{}) {})
}

// ---------------------------------------------------------------------------
// Paths
// ---------------------------------------------------------------------------

func appDir() string {
	exe, err := os.Executable()
	if err == nil {
		// On macOS the binary lives in Foo.app/Contents/MacOS/Foo; walk up to
		// the directory that contains the .app bundle so a credential file can
		// sit next to the app the user sees.
		dir := filepath.Dir(exe)
		if idx := strings.Index(exe, ".app/Contents/MacOS"); idx >= 0 {
			return filepath.Dir(exe[:idx] + ".app")
		}
		return dir
	}
	wd, _ := os.Getwd()
	return wd
}

// ---------------------------------------------------------------------------
// Architecture awareness -- always both platforms.
// ---------------------------------------------------------------------------

var archLabels = map[string]string{
	"amd64": "AMD64 (x86-64)",
	"arm64": "ARM64 (aarch64)",
}

var archAliases = map[string]string{
	"amd64":   "amd64",
	"x8664":   "amd64",
	"x86":     "amd64",
	"i386":    "amd64",
	"arm64":   "arm64",
	"aarch64": "arm64",
}

func normaliseArch(token string) string {
	t := strings.ToLower(token)
	t = strings.ReplaceAll(t, "-", "")
	t = strings.ReplaceAll(t, "_", "")
	if v, ok := archAliases[t]; ok {
		return v
	}
	return ""
}

// ---------------------------------------------------------------------------
// Tool detection
// ---------------------------------------------------------------------------

type ToolStatus struct {
	Name    string `json:"name"`
	Found   bool   `json:"found"`
	Path    string `json:"path"`
	Version string `json:"version"`
}

type EnvReport struct {
	Tools    map[string]ToolStatus `json:"tools"`
	Ready    bool                  `json:"ready"`
	Platform string                `json:"platform"`
	AppDir   string                `json:"app_dir"`
}

func candidateDirs() []string {
	home, _ := os.UserHomeDir()
	return []string{
		"/snap/bin", "/usr/local/bin", "/opt/homebrew/bin", "/usr/bin",
		filepath.Join(home, ".local", "bin"),
	}
}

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

func toolVersion(path string) string {
	if path == "" {
		return ""
	}
	out, err := exec.Command(path, "--version").CombinedOutput()
	if err != nil && len(out) == 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0])
	}
	return ""
}

// DetectEnvironment reports snapcraft / snap availability.
func (a *App) DetectEnvironment() EnvReport {
	tools := map[string]ToolStatus{}
	for _, name := range []string{"snapcraft", "snap"} {
		p := findTool(name)
		tools[name] = ToolStatus{
			Name: name, Found: p != "", Path: p, Version: toolVersion(p),
		}
	}
	return EnvReport{
		Tools:    tools,
		Ready:    tools["snapcraft"].Found,
		Platform: runtime.GOOS,
		AppDir:   appDir(),
	}
}

// ---------------------------------------------------------------------------
// Auth (exported snapcraft login)
// ---------------------------------------------------------------------------

type AuthResult struct {
	OK         bool   `json:"ok"`
	Path       string `json:"path"`
	Name       string `json:"name"`
	LooksValid bool   `json:"looks_valid"`
	Error      string `json:"error"`
}

var authNamePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)snapcraft[-_.]?login`),
	regexp.MustCompile(`(?i)snap[-_.]?store[-_.]?cred`),
	regexp.MustCompile(`(?i)snap[-_.]?auth`),
	regexp.MustCompile(`(?i)exported[-_.]?login`),
}

var tokenLineRe = regexp.MustCompile(`^[A-Za-z0-9+/=_.\-]{80,}$`)

var authDenyNames = map[string]bool{
	"readme": true, "license": true, "licence": true, "requirements": true,
	"changelog": true, "makefile": true, "dockerfile": true,
}

func looksLikeCredential(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	stem := base
	if i := strings.Index(stem, "."); i > 0 {
		stem = stem[:i]
	}
	if authDenyNames[stem] {
		return false
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > 200000 {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	text := string(data)
	low := strings.ToLower(text)
	if strings.Contains(low, "macaroon") || strings.Contains(low, "exported login") {
		return true
	}
	for _, ln := range strings.Split(text, "\n") {
		if tokenLineRe.MatchString(strings.TrimSpace(ln)) {
			return true
		}
	}
	return false
}

func findAuthFile(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	// 1. name match
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		for _, re := range authNamePatterns {
			if re.MatchString(e.Name()) {
				return filepath.Join(dir, e.Name())
			}
		}
	}
	// 2. content sniff (skip dotfiles)
	sniffExt := map[string]bool{"": true, ".txt": true, ".login": true, ".cfg": true, ".key": true}
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if sniffExt[strings.ToLower(filepath.Ext(e.Name()))] {
			p := filepath.Join(dir, e.Name())
			if looksLikeCredential(p) {
				return p
			}
		}
	}
	return ""
}

// LocateAuth searches next to the app for an exported-login file.
func (a *App) LocateAuth() AuthResult {
	p := findAuthFile(appDir())
	if p == "" {
		return AuthResult{OK: false}
	}
	a.authPath = p
	return AuthResult{OK: true, Path: p, Name: filepath.Base(p), LooksValid: looksLikeCredential(p)}
}

// ImportAuth lets the user pick an exported-login and copies it next to the app.
func (a *App) ImportAuth() AuthResult {
	sel, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{
		Title: "Choose your exported snapcraft-login file",
		Filters: []wr.FileFilter{
			{DisplayName: "Auth / login files", Pattern: "*.txt;*.login;*.cfg;*.key;snapcraft-login"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
	if err != nil || sel == "" {
		return AuthResult{OK: false, Error: "no file chosen"}
	}
	dest := filepath.Join(appDir(), "snapcraft-login")
	if err := copyFile(sel, dest); err != nil {
		// appDir may be read-only (inside a signed bundle); fall back to using
		// the file in place.
		a.authPath = sel
		return AuthResult{OK: true, Path: sel, Name: filepath.Base(sel), LooksValid: looksLikeCredential(sel)}
	}
	a.authPath = dest
	return AuthResult{OK: true, Path: dest, Name: filepath.Base(dest), LooksValid: looksLikeCredential(dest)}
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o600)
}

func readCredential(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// ---------------------------------------------------------------------------
// Snap inspection
// ---------------------------------------------------------------------------

type SnapInfo struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Arch      string `json:"arch"`
	ArchLabel string `json:"arch_label"`
	Size      int64  `json:"size"`
	Valid     bool   `json:"valid"`
	Note      string `json:"note"`
}

var snapNameRe = regexp.MustCompile(`^(?P<name>.+?)_(?P<version>[^_]+)_(?P<arch>[A-Za-z0-9]+)\.snap$`)

// InspectSnap reads name / version / architecture and validates the squashfs.
func (a *App) InspectSnap(path string) SnapInfo {
	info := SnapInfo{Path: path, ArchLabel: "Unknown"}
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		info.Note = "File not found."
		return info
	}
	info.Size = fi.Size()
	info.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if !strings.EqualFold(filepath.Ext(path), ".snap") {
		info.Note = "Not a .snap file."
		return info
	}
	// squashfs magic "hsqs"
	if f, err := os.Open(path); err == nil {
		magic := make([]byte, 4)
		n, _ := f.Read(magic)
		f.Close()
		info.Valid = n == 4 && string(magic) == "hsqs"
		if !info.Valid {
			info.Note = "File is not a squashfs snap image."
		}
	}
	base := filepath.Base(path)
	if m := snapNameRe.FindStringSubmatch(base); m != nil {
		info.Name = m[1]
		info.Version = m[2]
		if a2 := normaliseArch(m[3]); a2 != "" {
			info.Arch = a2
			info.ArchLabel = archLabels[a2]
		} else {
			info.ArchLabel = m[3]
		}
	} else {
		for _, tok := range regexp.MustCompile(`[._-]`).Split(info.Name, -1) {
			if a2 := normaliseArch(tok); a2 != "" {
				info.Arch = a2
				info.ArchLabel = archLabels[a2]
				break
			}
		}
		if info.Arch == "" {
			info.Note = strings.TrimSpace(info.Note + " Architecture not detected from filename.")
		}
	}
	return info
}

// PickSnap opens a native file picker for a .snap.
func (a *App) PickSnap(arch string) string {
	sel, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{
		Title: "Choose the " + strings.ToUpper(arch) + " .snap",
		Filters: []wr.FileFilter{
			{DisplayName: "Snap packages (*.snap)", Pattern: "*.snap"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
	if err != nil {
		return ""
	}
	return sel
}

// ---------------------------------------------------------------------------
// Upload
// ---------------------------------------------------------------------------

type UploadResult struct {
	Code int    `json:"code"`
	Arch string `json:"arch"`
}

// Upload runs `snapcraft upload <file> --release=<channel>`, streaming each
// output line to the frontend via the "log" event, and returns the exit code.
func (a *App) Upload(snapPath, channel, snapName string) UploadResult {
	arch := a.InspectSnap(snapPath).Arch
	sc := findTool("snapcraft")
	if sc == "" {
		a.emitLog("ERROR: snapcraft not found.")
		return UploadResult{Code: 127, Arch: arch}
	}

	args := []string{"upload", snapPath}
	if channel != "" {
		args = append(args, "--release="+channel)
	}
	a.emitLog("$ snapcraft " + strings.Join(args, " "))

	cmd := exec.Command(sc, args...)
	cmd.Dir = filepath.Dir(snapPath)
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1")
	if a.authPath != "" {
		if cred := readCredential(a.authPath); cred != "" {
			cmd.Env = append(cmd.Env, "SNAPCRAFT_STORE_CREDENTIALS="+cred)
		}
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		a.emitLog("ERROR: " + err.Error())
		return UploadResult{Code: 1, Arch: arch}
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		a.emitLog("ERROR: failed to start snapcraft: " + err.Error())
		return UploadResult{Code: 1, Arch: arch}
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		a.emitLog(scanner.Text())
	}
	code := 0
	if err := cmd.Wait(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = 1
		}
	}
	return UploadResult{Code: code, Arch: arch}
}

func (a *App) emitLog(line string) {
	if a.ctx != nil {
		wr.EventsEmit(a.ctx, "log", line)
	}
}

// ---------------------------------------------------------------------------
// Dashboard (promote to release in the browser)
// ---------------------------------------------------------------------------

func (a *App) OpenDashboard(snapName string) string {
	url := "https://snapcraft.io/snaps"
	if strings.TrimSpace(snapName) != "" {
		url = "https://snapcraft.io/" + strings.TrimSpace(snapName) + "/releases"
	}
	wr.BrowserOpenURL(a.ctx, url)
	a.emitLog("Opened Snap Store dashboard: " + url)
	return url
}
