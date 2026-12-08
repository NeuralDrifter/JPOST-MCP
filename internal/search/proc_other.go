// Copyright (c) 2026 Michael P. Burgus (https://github.com/NeuralDrifter)
// SPDX-License-Identifier: MIT

//go:build !windows

package search

import "os/exec"

// hideConsole is a no-op off Windows.
func hideConsole(cmd *exec.Cmd) {}
