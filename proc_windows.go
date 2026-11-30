//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// CREATE_NO_WINDOW: run a console program without opening a console window.
const createNoWindow = 0x08000000

// hideConsole stops a console window flashing up for every child process
// (wsl.exe, snapcraft) this GUI app starts.
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
