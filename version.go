package main

import "strings"

// Version comes from ./VERSION at build time (Siperb convention). CI swaps
// the placeholder below via replace-in-files, and build.sh / build.bat do the
// same locally and put the placeholder back afterwards. Keep the placeholder
// on this line only: every occurrence in this file gets replaced.
var Version = "__VERSION__"

// GetVersion returns the app version for the UI ("dev" for unversioned runs
// such as `wails dev`).
func (a *App) GetVersion() string {
	if Version == "" || strings.HasPrefix(Version, "__") {
		return "dev"
	}
	return Version
}
