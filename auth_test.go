package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A realistic exported login: one long opaque token line.
var fakeToken = strings.Repeat("AgEQYXBpLnNuYXBjcmFmdC5pbw", 6) + "=="

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFindAuthFileByName(t *testing.T) {
	for _, name := range []string{
		"siperb.auth", "store.cred", "snap.credentials",
		"snapcraft-login", "snapcraft.login", "my-snap-auth.txt",
	} {
		dir := t.TempDir()
		writeFile(t, dir, "README.md", "readme")
		want := writeFile(t, dir, name, fakeToken)
		if got := findAuthFile(dir); got != want {
			t.Errorf("%s: findAuthFile = %q, want %q", name, got, want)
		}
	}
}

func TestFindAuthFileByContent(t *testing.T) {
	dir := t.TempDir()
	want := writeFile(t, dir, "conrad.txt", "# exported from snapcraft\n"+fakeToken+"\n")
	if got := findAuthFile(dir); got != want {
		t.Errorf("findAuthFile = %q, want %q", got, want)
	}
}

func TestFindAuthFileIgnoresProjectFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ".gitignore", "snapcraft-login\n*.snapcraft-login\n")
	writeFile(t, dir, "requirements.txt", "pywebview\n")
	writeFile(t, dir, "notes.md", fakeToken) // .md is never sniffed
	writeFile(t, dir, "app_1.0_amd64.snap", "hsqs")
	if got := findAuthFile(dir); got != "" {
		t.Errorf("findAuthFile = %q, want none", got)
	}
}

func TestLooksLikeCredentialAnyExtension(t *testing.T) {
	dir := t.TempDir()
	if !looksLikeCredential(writeFile(t, dir, "x.auth", fakeToken)) {
		t.Error(".auth with a token should look like a credential")
	}
	if looksLikeCredential(writeFile(t, dir, "y.auth", "just some words")) {
		t.Error("plain text should not look like a credential")
	}
}
