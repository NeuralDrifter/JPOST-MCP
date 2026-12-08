// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

//go:build windows

package search

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// hideConsole stops a console window flashing up when the server runs Python
// (copied from internal/osproc in J-POST).
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
