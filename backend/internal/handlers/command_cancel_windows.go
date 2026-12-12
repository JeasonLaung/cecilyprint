//go:build windows

package handlers

import (
	"os/exec"
	"strconv"
)

// npm.cmd may leave its Node child alive when only the wrapper process is killed.
// taskkill /T limits cancellation to the selected build process tree.
func configureCommandCancellation(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		if err := exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F").Run(); err == nil {
			return nil
		}
		return cmd.Process.Kill()
	}
}
