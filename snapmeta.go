package main

import (
	"encoding/base64"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/CalebQ42/squashfs"
	"gopkg.in/yaml.v3"
)

// ---------------------------------------------------------------------------
// Snap metadata, Transporter style: read the package's own details from
// meta/snap.yaml (and its icon) straight out of the snap's squashfs image.
// Pure Go: no unpacking, no unsquashfs, no WSL. Works the same on every OS.
// ---------------------------------------------------------------------------

// snapYAML is the part of meta/snap.yaml Snaplift shows.
type snapYAML struct {
	Name          string                 `yaml:"name"`
	Title         string                 `yaml:"title"`
	Version       string                 `yaml:"version"`
	Summary       string                 `yaml:"summary"`
	Base          string                 `yaml:"base"`
	Grade         string                 `yaml:"grade"`
	Confinement   string                 `yaml:"confinement"`
	License       string                 `yaml:"license"`
	Architectures []string               `yaml:"architectures"`
	Apps          map[string]interface{} `yaml:"apps"`
}

type snapMeta struct {
	snapYAML
	AppNames []string
	Icon     string // data: URL, or "" when the snap has no icon
}

const maxIconBytes = 512 * 1024

var iconTypes = map[string]string{
	".png":  "image/png",
	".svg":  "image/svg+xml",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
}

// readSnapMeta reads meta/snap.yaml and the icon from a .snap file.
func readSnapMeta(p string) (snapMeta, error) {
	var m snapMeta
	f, err := os.Open(p)
	if err != nil {
		return m, err
	}
	defer f.Close()
	r, err := squashfs.NewReader(f)
	if err != nil {
		return m, err
	}
	return metaFromFS(r.FS)
}

// walkInto enters dirs one path element at a time.
//
// Never hand the squashfs library a path containing a separator: v1.4.1 runs
// every name through filepath.Clean, which on Windows turns "meta/snap.yaml"
// into `meta\snap.yaml`, so the lookup fails (seen in CI for v0.0.6).
// Single elements are left alone by filepath.Clean on every OS.
func walkInto(fsys fs.FS, dirs ...string) (fs.FS, error) {
	cur := fsys
	for _, d := range dirs {
		sub, err := fs.Sub(cur, d)
		if err != nil {
			return nil, err
		}
		cur = sub
	}
	return cur, nil
}

// metaFromFS reads meta/snap.yaml and the icon from a snap's filesystem.
func metaFromFS(fsys fs.FS) (snapMeta, error) {
	var m snapMeta
	meta, err := walkInto(fsys, "meta")
	if err != nil {
		return m, err
	}
	raw, err := fs.ReadFile(meta, "snap.yaml")
	if err != nil {
		return m, err
	}
	if err := yaml.Unmarshal(raw, &m.snapYAML); err != nil {
		return m, err
	}
	for name := range m.Apps {
		m.AppNames = append(m.AppNames, name)
	}
	sort.Strings(m.AppNames)
	m.Icon = readSnapIcon(meta)
	return m, nil
}

// readSnapIcon returns the snap's icon (meta/gui/icon.*) as a data: URL.
func readSnapIcon(meta fs.FS) string {
	gui, err := walkInto(meta, "gui")
	if err != nil {
		return ""
	}
	for _, name := range []string{"icon.png", "icon.svg", "icon.jpg", "icon.jpeg"} {
		fi, err := fs.Stat(gui, name)
		if err != nil || fi.IsDir() || fi.Size() == 0 || fi.Size() > maxIconBytes {
			continue
		}
		data, err := fs.ReadFile(gui, name)
		if err != nil {
			continue
		}
		return "data:" + iconTypes[strings.ToLower(path.Ext(name))] + ";base64," +
			base64.StdEncoding.EncodeToString(data)
	}
	return ""
}

// applyFilename fills name / version / arch from <name>_<version>_<arch>.snap.
// It is the fallback when snap.yaml can't be read.
func applyFilename(info *SnapInfo, base string) {
	if m := snapNameRe.FindStringSubmatch(base); m != nil {
		info.Name, info.Version = m[1], m[2]
		if a := normaliseArch(m[3]); a != "" {
			info.Arch, info.ArchLabel = a, archLabels[a]
		} else {
			info.ArchLabel = m[3]
		}
		return
	}
	for _, tok := range regexp.MustCompile(`[._-]`).Split(info.Name, -1) {
		if a := normaliseArch(tok); a != "" {
			info.Arch, info.ArchLabel = a, archLabels[a]
			return
		}
	}
}

// applySnapMeta makes the snap's own metadata the source of truth.
func applySnapMeta(info *SnapInfo, m snapMeta) {
	info.Source = "snap.yaml"
	info.Name = m.Name
	if m.Version != "" {
		info.Version = m.Version
	}
	info.Title, info.Summary, info.Base = m.Title, m.Summary, m.Base
	info.License, info.Apps, info.Icon = m.License, m.AppNames, m.Icon
	// snap.yaml defaults when the keys are absent
	info.Grade, info.Confinement = m.Grade, m.Confinement
	if info.Grade == "" {
		info.Grade = "stable"
	}
	if info.Confinement == "" {
		info.Confinement = "strict"
	}
	info.Arch, info.ArchLabel = archFromList(m.Architectures)
}

// archFromList maps snap.yaml `architectures` to Snaplift's arch + label.
// An absent list means "all" (the snap.yaml default).
func archFromList(list []string) (string, string) {
	if len(list) == 0 {
		return "", "All architectures"
	}
	for _, a := range list {
		if strings.EqualFold(a, "all") {
			return "", "All architectures"
		}
	}
	if len(list) == 1 {
		if a := normaliseArch(list[0]); a != "" {
			return a, archLabels[a]
		}
		return "", list[0]
	}
	return "", strings.Join(list, ", ")
}
