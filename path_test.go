package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The PATH macOS gives an app launched from Finder (launchd's default).
const finderPATH = "/usr/bin:/bin:/usr/sbin:/sbin"

func TestChildPathToolDirFirstThenUserOrder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix PATH layout")
	}
	got := strings.Split(childPath("/opt/homebrew/bin/snapcraft", "/a:/b"), ":")
	if got[0] != "/opt/homebrew/bin" || got[1] != "/a" || got[2] != "/b" {
		t.Fatalf("childPath order = %v, want tool dir, then /a, /b", got)
	}
	seen := map[string]bool{}
	for _, d := range got {
		if seen[d] {
			t.Errorf("duplicate PATH entry %q in %v", d, got)
		}
		seen[d] = true
	}
	for _, want := range []string{"/usr/local/bin", "/snap/bin"} {
		if !seen[want] {
			t.Errorf("fallback dir %q missing from %v", want, got)
		}
	}
}

func TestChildPathFinderLaunchGetsHomebrew(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix PATH layout")
	}
	p := childPath("/opt/homebrew/bin/snapcraft", finderPATH)
	if !strings.HasPrefix(p, "/opt/homebrew/bin:/usr/bin:/bin:") {
		t.Errorf("childPath = %q", p)
	}
}

func TestToolEnvSetsPATHOnlyForNative(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("native PATH handling is unix-only")
	}
	t.Setenv("PATH", finderPATH)
	native, _ := envValue(toolEnv(snapTool{Path: "/opt/homebrew/bin/snapcraft"}, ""), "PATH")
	if !strings.HasPrefix(native, "/opt/homebrew/bin:") {
		t.Errorf("native PATH = %q, want the tool's folder first", native)
	}
	wsl, _ := envValue(toolEnv(snapTool{Path: "/snap/bin/snapcraft", ViaWSL: true}, ""), "PATH")
	if wsl != finderPATH {
		t.Errorf("WSL run changed PATH to %q; it must be left alone", wsl)
	}
}

func TestLookPathIn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("exec bit")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "unsquashfs")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	notExe := filepath.Join(dir, "plain")
	if err := os.WriteFile(notExe, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := lookPathIn("unsquashfs", "/nope:"+dir); got != exe {
		t.Errorf("lookPathIn = %q, want %q", got, exe)
	}
	if got := lookPathIn("plain", dir); got != "" {
		t.Errorf("non-executable file found: %q", got)
	}
}

// The regression itself: with the bare Finder PATH, Snaplift's environment
// for snapcraft must still let snapcraft find unsquashfs.
func TestSnapcraftFindsUnsquashfsWhenLaunchedFromFinder(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS Finder launch")
	}
	if _, err := os.Stat("/opt/homebrew/bin/unsquashfs"); err != nil {
		t.Skip("Homebrew squashfs not installed here")
	}
	t.Setenv("PATH", finderPATH)

	tool, ok := locateTool("snapcraft")
	if !ok {
		t.Skip("snapcraft not installed here")
	}
	if msg := missingHelper(tool); msg != "" {
		t.Fatalf("missingHelper = %q under the Finder PATH", msg)
	}
	cmd := exec.Command("/bin/sh", "-c", "command -v unsquashfs")
	cmd.Env = toolEnv(tool, "")
	out, err := cmd.Output()
	if err != nil || !strings.HasSuffix(strings.TrimSpace(string(out)), "/unsquashfs") {
		t.Fatalf("unsquashfs not resolvable from snapcraft's env: %q, %v", out, err)
	}
}
