//go:build !windows

package main

import "os/exec"

// hideConsole is a no-op off Windows: child processes never open windows.
func hideConsole(cmd *exec.Cmd) {}
