package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

// Tool detection (native + WSL) lives in tools.go.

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
	regexp.MustCompile(`(?i)\.(auth|cred|creds|credentials)$`),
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
	sniffExt := map[string]bool{
		"": true, ".txt": true, ".login": true, ".cfg": true, ".key": true,
		".auth": true, ".cred": true, ".creds": true, ".credentials": true,
	}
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
	// No file-type filter: the exported login can have any name or extension
	// (.auth, .txt, none...). On macOS Wails merges every filter into one
	// allowed-extensions list, so any filter would grey out other names. The
	// content is checked after picking instead (LooksValid).
	sel, err := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{
		Title: "Choose your exported Snap Store login file (any name)",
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
	Path        string   `json:"path"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Arch        string   `json:"arch"`
	ArchLabel   string   `json:"arch_label"`
	Size        int64    `json:"size"`
	Valid       bool     `json:"valid"`
	Note        string   `json:"note"`
	Source      string   `json:"source"` // "snap.yaml" (read from the snap) or "filename"
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	Base        string   `json:"base"`
	Grade       string   `json:"grade"`
	Confinement string   `json:"confinement"`
	License     string   `json:"license"`
	Apps        []string `json:"apps"`
	Icon        string   `json:"icon"` // data: URL from meta/gui/icon.*
}

var snapNameRe = regexp.MustCompile(`^(?P<name>.+?)_(?P<version>[^_]+)_(?P<arch>[A-Za-z0-9]+)\.snap$`)

// InspectSnap validates the squashfs and reads the snap's own details from
// meta/snap.yaml (see snapmeta.go), falling back to the filename.
func (a *App) InspectSnap(path string) SnapInfo {
	info := SnapInfo{Path: path, ArchLabel: "Unknown", Source: "filename"}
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
	applyFilename(&info, filepath.Base(path))
	if info.Valid {
		if m, err := readSnapMeta(path); err == nil && m.Name != "" {
			applySnapMeta(&info, m)
		} else {
			reason := "it has no name"
			if err != nil {
				reason = err.Error()
			}
			info.Note = strings.TrimSpace(info.Note + " Couldn't read meta/snap.yaml (" + reason + "); details come from the filename.")
		}
	}
	if info.Source == "filename" && info.Arch == "" {
		info.Note = strings.TrimSpace(info.Note + " Architecture not detected from filename.")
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

// Upload runs `snapcraft upload <file> --release=<channel>` (inside WSL on
// Windows), streaming each output line to the frontend via the "log" event,
// and returns the exit code. The UI always passes "edge"; snapcraft reads the
// snap's name from inside the file.
func (a *App) Upload(snapPath, channel string) UploadResult {
	arch := a.InspectSnap(snapPath).Arch
	tool, ok := locateTool("snapcraft")
	if !ok {
		a.emitLog("ERROR: snapcraft not found. " + installHint())
		return UploadResult{Code: 127, Arch: arch}
	}
	if msg := missingHelper(tool); msg != "" {
		a.emitLog("ERROR: " + msg)
		return UploadResult{Code: 127, Arch: arch}
	}

	target := snapPath
	if tool.ViaWSL {
		target = toWSLPath(snapPath)
	}
	args := []string{"upload", target}
	if channel != "" {
		args = append(args, "--release="+channel)
	}
	prefix := "$ snapcraft "
	if tool.ViaWSL {
		prefix = "$ wsl snapcraft "
	}
	a.emitLog(prefix + strings.Join(args, " "))

	cred := ""
	if a.authPath != "" {
		cred = readCredential(a.authPath)
	}
	cmd := tool.command(context.Background(), args...)
	cmd.Dir = filepath.Dir(snapPath)
	cmd.Env = toolEnv(tool, cred)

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
		if ln := displayLine(scanner.Text()); ln != "" {
			a.emitLog(ln)
		}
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
