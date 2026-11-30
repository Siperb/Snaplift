package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/CalebQ42/squashfs"
)

// Fixtures are built by testdata/make-fixtures.sh. Their snap.yaml says
// arm64 while the filename says amd64, on purpose.
const (
	fixtureXZ  = "testdata/snaplift-fixture_2.3.4_amd64.snap"
	fixtureLZO = "testdata/snaplift-fixture-lzo_2.3.4_amd64.snap"
	fixtureNo  = "testdata/no-metadata_1.0_amd64.snap"
)

func checkFixtureMeta(t *testing.T, path string) {
	t.Helper()
	m, err := readSnapMeta(path)
	if err != nil {
		t.Fatalf("readSnapMeta(%s): %v", path, err)
	}
	if m.Name != "snaplift-fixture" || m.Title != "Snaplift Fixture" || m.Version != "2.3.4" {
		t.Errorf("name/title/version = %q/%q/%q", m.Name, m.Title, m.Version)
	}
	if m.Base != "core22" || m.Grade != "devel" || m.Confinement != "strict" || m.License != "MIT" {
		t.Errorf("base/grade/confinement/license = %q/%q/%q/%q", m.Base, m.Grade, m.Confinement, m.License)
	}
	if !reflect.DeepEqual(m.Architectures, []string{"arm64"}) {
		t.Errorf("architectures = %v", m.Architectures)
	}
	if !reflect.DeepEqual(m.AppNames, []string{"phone", "sync"}) {
		t.Errorf("apps = %v", m.AppNames)
	}
	if !strings.HasPrefix(m.Icon, "data:image/png;base64,iVBORw0KGgo") {
		t.Errorf("icon = %.40q…", m.Icon)
	}
}

// strictFS reproduces, on any OS, how squashfs v1.4.1 behaves on Windows:
// a name containing a separator is never found. Snaplift must only ever
// pass it single path elements.
type strictFS struct{ inner fs.FS }

func hasSep(name string) bool { return strings.ContainsAny(name, `/\`) }

func (s strictFS) Open(name string) (fs.File, error) {
	if hasSep(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return s.inner.Open(name)
}

func (s strictFS) Sub(dir string) (fs.FS, error) {
	if hasSep(dir) {
		return nil, &fs.PathError{Op: "sub", Path: dir, Err: fs.ErrNotExist}
	}
	sub, err := fs.Sub(s.inner, dir)
	if err != nil {
		return nil, err
	}
	return strictFS{sub}, nil
}

func openFixtureFS(t *testing.T, path string) fs.FS {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	r, err := squashfs.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	return r.FS
}

// Regression for the v0.0.6 Windows CI failure.
func TestSnapMetaNeverPassesSeparators(t *testing.T) {
	strict := strictFS{openFixtureFS(t, fixtureXZ)}

	// the simulator really is strict: the old code's call fails here,
	// exactly like on Windows
	if _, err := fs.ReadFile(strict, "meta/snap.yaml"); err == nil {
		t.Fatal("strictFS accepted a path with a separator")
	}

	m, err := metaFromFS(strict)
	if err != nil {
		t.Fatalf("metaFromFS through strictFS: %v", err)
	}
	if m.Name != "snaplift-fixture" || m.Version != "2.3.4" || !reflect.DeepEqual(m.AppNames, []string{"phone", "sync"}) {
		t.Errorf("name/version/apps = %q/%q/%v", m.Name, m.Version, m.AppNames)
	}
	if !strings.HasPrefix(m.Icon, "data:image/png;base64,") {
		t.Errorf("icon not read through strictFS: %.30q", m.Icon)
	}
}

func TestReadSnapMetaXZ(t *testing.T)  { checkFixtureMeta(t, fixtureXZ) }
func TestReadSnapMetaLZO(t *testing.T) { checkFixtureMeta(t, fixtureLZO) }

func TestInspectSnapTrustsSnapYAMLOverFilename(t *testing.T) {
	info := (&App{}).InspectSnap(fixtureXZ)
	if info.Source != "snap.yaml" || !info.Valid {
		t.Fatalf("source=%q valid=%v note=%q", info.Source, info.Valid, info.Note)
	}
	// filename says amd64, the snap itself says arm64: the snap wins
	if info.Arch != "arm64" || info.ArchLabel != "ARM64 (aarch64)" {
		t.Errorf("arch = %q (%q), want arm64 from snap.yaml", info.Arch, info.ArchLabel)
	}
	if info.Name != "snaplift-fixture" || info.Title != "Snaplift Fixture" || info.Version != "2.3.4" {
		t.Errorf("name/title/version = %q/%q/%q", info.Name, info.Title, info.Version)
	}
	if info.Note != "" {
		t.Errorf("unexpected note %q", info.Note)
	}
}

func TestInspectSnapFallsBackToFilename(t *testing.T) {
	info := (&App{}).InspectSnap(fixtureNo)
	if !info.Valid || info.Source != "filename" {
		t.Fatalf("valid=%v source=%q", info.Valid, info.Source)
	}
	if info.Name != "no-metadata" || info.Version != "1.0" || info.Arch != "amd64" {
		t.Errorf("name/version/arch = %q/%q/%q", info.Name, info.Version, info.Arch)
	}
	if !strings.Contains(info.Note, "meta/snap.yaml") {
		t.Errorf("note should explain the fallback, got %q", info.Note)
	}
}

func TestArchFromList(t *testing.T) {
	cases := []struct {
		in          []string
		arch, label string
	}{
		{[]string{"amd64"}, "amd64", "AMD64 (x86-64)"},
		{[]string{"arm64"}, "arm64", "ARM64 (aarch64)"},
		{nil, "", "All architectures"},
		{[]string{"all"}, "", "All architectures"},
		{[]string{"amd64", "arm64"}, "", "amd64, arm64"},
		{[]string{"riscv64"}, "", "riscv64"},
	}
	for _, c := range cases {
		if a, l := archFromList(c.in); a != c.arch || l != c.label {
			t.Errorf("archFromList(%v) = %q, %q; want %q, %q", c.in, a, l, c.arch, c.label)
		}
	}
}

// Opt-in check against a real snap:
//   SNAPLIFT_TEST_SNAP=~/Downloads/x_1.0_amd64.snap go test -run RealSnap -v
func TestReadRealSnap(t *testing.T) {
	p := os.Getenv("SNAPLIFT_TEST_SNAP")
	if p == "" {
		t.Skip("set SNAPLIFT_TEST_SNAP to a real .snap")
	}
	info := (&App{}).InspectSnap(p)
	t.Logf("source=%s name=%s title=%q version=%s arch=%s base=%s grade=%s confinement=%s license=%q apps=%v icon=%d bytes note=%q",
		info.Source, info.Name, info.Title, info.Version, info.Arch, info.Base, info.Grade,
		info.Confinement, info.License, info.Apps, len(info.Icon), info.Note)
	if info.Source != "snap.yaml" {
		t.Errorf("could not read snap.yaml from the real snap: %q", info.Note)
	}
	// Optional: dump what the UI receives (for UI work / debugging).
	if out := os.Getenv("SNAPLIFT_DUMP_JSON"); out != "" {
		data, _ := json.MarshalIndent(info, "", "  ")
		if err := os.WriteFile(out, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
