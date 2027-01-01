//go:build !windows

package apply

import "os/exec"

// IsElevated is always false on non-Windows builds (the apply runner is not
// used there).
func IsElevated() bool { return false }

func prepareCmd(cmd *exec.Cmd) {}
