//go:build !windows

package inventory

import "os/exec"

func prepareCmd(cmd *exec.Cmd) {}
