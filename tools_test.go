package main

import (
	"context"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

// envValue returns the effective value of key in env (the last one wins, as
// os/exec does), and whether it was set.
func envValue(env []string, key string) (string, bool) {
	val, found := "", false
	for _, kv := range env {
		if strings.HasPrefix(kv, key+"=") {
			val, found = strings.TrimPrefix(kv, key+"="), true
		}
	}
	return val, found
}

func TestManualWSLPath(t *testing.T) {
	cases := map[string]string{
		`C:\Users\me\builds\app_1.0_amd64.snap`: "/mnt/c/Users/me/builds/app_1.0_amd64.snap",
		`D:\snaps\x.snap`:                       "/mnt/d/snaps/x.snap",
		`c:\lower\case.snap`:                    "/mnt/c/lower/case.snap",
		`C:\Users\me\My Builds\a b.snap`:        "/mnt/c/Users/me/My Builds/a b.snap",
		`relative\dir\x.snap`:                   "relative/dir/x.snap",
	}
	for in, want := range cases {
		if got := manualWSLPath(in); got != want {
			t.Errorf("manualWSLPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestToolEnvWSLForwardsCredentialViaWSLENV(t *testing.T) {
	t.Setenv("WSLENV", "EXISTING/p")
	env := toolEnv(snapTool{Name: "snapcraft", Path: "/snap/bin/snapcraft", ViaWSL: true}, "SECRET-TOKEN")

	if v, _ := envValue(env, "SNAPCRAFT_STORE_CREDENTIALS"); v != "SECRET-TOKEN" {
		t.Errorf("credential = %q, want SECRET-TOKEN", v)
	}
	want := "EXISTING/p:SNAPCRAFT_STORE_CREDENTIALS/u:PYTHONUNBUFFERED/u"
	if v, _ := envValue(env, "WSLENV"); v != want {
		t.Errorf("WSLENV = %q, want %q (existing entries must be kept)", v, want)
	}
	if v, _ := envValue(env, "WSL_UTF8"); v != "1" {
		t.Errorf("WSL_UTF8 = %q, want 1", v)
	}
}

func TestToolEnvWSLWithoutCredential(t *testing.T) {
	t.Setenv("WSLENV", "")
	env := toolEnv(snapTool{ViaWSL: true}, "")
	if _, set := envValue(env, "SNAPCRAFT_STORE_CREDENTIALS"); set {
		t.Error("no credential given, but SNAPCRAFT_STORE_CREDENTIALS was set")
	}
	if v, _ := envValue(env, "WSLENV"); v != "PYTHONUNBUFFERED/u" {
		t.Errorf("WSLENV = %q, want PYTHONUNBUFFERED/u", v)
	}
}

func TestToolEnvNativeDoesNotTouchWSLENV(t *testing.T) {
	t.Setenv("WSLENV", "EXISTING/p")
	env := toolEnv(snapTool{Path: "/opt/homebrew/bin/snapcraft"}, "SECRET-TOKEN")
	if v, _ := envValue(env, "WSLENV"); v != "EXISTING/p" {
		t.Errorf("native run changed WSLENV to %q", v)
	}
	if v, _ := envValue(env, "SNAPCRAFT_STORE_CREDENTIALS"); v != "SECRET-TOKEN" {
		t.Errorf("credential = %q, want SECRET-TOKEN", v)
	}
}

func TestWSLCommandArgsAndCredentialNotOnCommandLine(t *testing.T) {
	tool := snapTool{Name: "snapcraft", Path: "/snap/bin/snapcraft", ViaWSL: true}
	cmd := tool.command(context.Background(), "upload", "/mnt/c/x/app_1.0_amd64.snap", "--release=edge")
	want := []string{"-e", "/snap/bin/snapcraft", "upload", "/mnt/c/x/app_1.0_amd64.snap", "--release=edge"}
	if !reflect.DeepEqual(cmd.Args[1:], want) {
		t.Errorf("wsl args = %q, want %q", cmd.Args[1:], want)
	}
	cmd.Env = toolEnv(tool, "SECRET-TOKEN")
	if strings.Contains(strings.Join(cmd.Args, " "), "SECRET-TOKEN") {
		t.Error("credential leaked onto the command line")
	}
}

func TestNativeCommandArgs(t *testing.T) {
	tool := snapTool{Name: "snapcraft", Path: "/opt/homebrew/bin/snapcraft"}
	cmd := tool.command(context.Background(), "upload", "/tmp/a.snap", "--release=edge")
	want := []string{"/opt/homebrew/bin/snapcraft", "upload", "/tmp/a.snap", "--release=edge"}
	if !reflect.DeepEqual(cmd.Args, want) {
		t.Errorf("native args = %q, want %q", cmd.Args, want)
	}
}

func TestDisplayLine(t *testing.T) {
	cases := map[string]string{
		"plain line":                         "plain line",
		"U\x00p\x00l\x00o\x00a\x00d\x00":     "Upload", // UTF-16 from wsl.exe
		"Uploading 10%\rUploading 55%\rDone": "Done",   // \r progress redraws
		"Revision 42 created\r":              "Revision 42 created",
		"\r\r":                               "",
	}
	for in, want := range cases {
		if got := displayLine(in); got != want {
			t.Errorf("displayLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFirstAndLastLine(t *testing.T) {
	out := cleanOutput("\r\nWelcome to Ubuntu\r\n\r\n/snap/bin/snapcraft\r\n\r\n")
	if got := lastLine(out); got != "/snap/bin/snapcraft" {
		t.Errorf("lastLine = %q (a login banner must not hide the path)", got)
	}
	if got := firstLine("\n\nsnapcraft 8.4.1\nextra\n"); got != "snapcraft 8.4.1" {
		t.Errorf("firstLine = %q", got)
	}
}

func TestWSLHelpersAreInertOffWindows(t *testing.T) {
	if wslExe() != "" {
		t.Skip("running on Windows")
	}
	if findInWSL("snapcraft") != "" || wslUsable() {
		t.Error("WSL helpers must do nothing off Windows")
	}
	if got := toWSLPath(`C:\a\b.snap`); got != "/mnt/c/a/b.snap" {
		t.Errorf("toWSLPath fallback = %q", got)
	}
}

// Smoke test against the real machine: on a Mac/Linux box with snapcraft
// installed, it must be found natively (never via WSL) with a version.
func TestLocateSnapcraftNatively(t *testing.T) {
	if _, err := exec.LookPath("snapcraft"); err != nil {
		t.Skip("snapcraft not installed here")
	}
	tool, ok := locateTool("snapcraft")
	if !ok || tool.ViaWSL {
		t.Fatalf("locateTool = %+v, %v; want native", tool, ok)
	}
	rep := (&App{}).DetectEnvironment()
	sc := rep.Tools["snapcraft"]
	if !rep.Ready || sc.Via != "native" || sc.Version == "" || rep.Hint != "" {
		t.Errorf("DetectEnvironment snapcraft = %+v, ready=%v, hint=%q", sc, rep.Ready, rep.Hint)
	}
}
