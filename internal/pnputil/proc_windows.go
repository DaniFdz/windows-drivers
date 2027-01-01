//go:build windows

package pnputil

import (
	"os/exec"
	"syscall"
)

// prepareCmd keeps child processes (pnputil, powershell, expand) from
// flashing a console window when windows-drivers runs as a GUI application.
func prepareCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
