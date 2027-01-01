//go:build !windows

package pnputil

import "os/exec"

func prepareCmd(cmd *exec.Cmd) {}
