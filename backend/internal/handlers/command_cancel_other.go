//go:build !windows

package handlers

import "os/exec"

// CommandContext already cancels the directly executed npm process on non-Windows hosts.
func configureCommandCancellation(_ *exec.Cmd) {}
