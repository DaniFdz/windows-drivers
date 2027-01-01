// Package repair decides what can be done about a broken device and describes
// the repair in plain language. The actual device operations are performed by
// the elevated helper in internal/apply; this package is pure so it can be
// unit tested.
package repair

import (
	"fmt"
	"strings"

	"github.com/DaniFdz/windows-drivers/internal/model"
)

// Repair kinds understood by the elevated apply helper.
const (
	KindRestartDevice   = "device-restart"
	KindEnableDevice    = "device-enable"
	KindReinstallDevice = "device-reinstall"
	KindRestartWindows  = "restart-windows"
)

// Alt is one alternative action offered in the repair card's chevron menu.
type Alt struct {
	Kind  string
	Label string
}

// Recommendation is the repair suggested for one broken device.
type Recommendation struct {
	// Kind is the recommended action, or "" when no automatic fix applies
	// (the card then shows guidance and details only).
	Kind  string
	Label string
	// What explains what is wrong and what the recommended action does.
	What string
	// Alts lists secondary actions.
	Alts []Alt
}

// IsRepairKind reports whether kind is one of the repair operations.
func IsRepairKind(kind string) bool {
	switch kind {
	case KindRestartDevice, KindEnableDevice, KindReinstallDevice, KindRestartWindows:
		return true
	}
	return false
}

// Recommend picks the repair strategy for a device.
func Recommend(d *model.Device) Recommendation {
	if d == nil {
		return Recommendation{}
	}
	reinstallAlt := Alt{Kind: KindReinstallDevice, Label: "Reinstall device"}
	restartAlt := Alt{Kind: KindRestartDevice, Label: "Restart device"}

	if !d.HasProblem && !d.Missing {
		return Recommendation{Label: "Open details"}
	}
	code := d.ProblemCode
	short := strings.TrimSpace(d.ProblemShort)
	if short == "" {
		short = "device error"
	}

	switch code {
	case 14, 45:
		return Recommendation{
			Kind:  KindRestartWindows,
			Label: "Restart Windows…",
			What: "The driver is installed and Windows will start this device after a restart. " +
				"Save your work, then restart Windows to finish the installation.",
			Alts: []Alt{restartAlt, reinstallAlt},
		}
	case 22:
		return Recommendation{
			Kind:  KindEnableDevice,
			Label: "Enable device",
			What:  "This device is disabled. Enabling it lets Windows load the installed driver again.",
			Alts:  []Alt{restartAlt, reinstallAlt},
		}
	case 52:
		return Recommendation{
			Kind: "",
			What: "Windows blocked this driver because its digital signature could not be verified. " +
				"Windows Update and the Microsoft Update Catalog only serve signed drivers, so install " +
				"the recommended driver from there or from the manufacturer; changing Secure Boot or " +
				"test-signing is not something this app does.",
			Alts: []Alt{reinstallAlt},
		}
	case 28, 0:
		if d.Missing || code == 28 {
			return Recommendation{
				Kind:  KindReinstallDevice,
				Label: "Reinstall device",
				What: "No driver is installed for this device. Reinstalling makes Windows remove the device " +
					"and scan for hardware changes, so it tries every matching driver again — including any " +
					"you have just downloaded. If no official driver exists, check the manufacturer's support page.",
				Alts: []Alt{restartAlt},
			}
		}
	}

	// Codes 10, 31, 43, 39, 37, 18, 19, 24, 1, 3, 12, 16 and anything else:
	// rebinding the driver is the standard repair.
	return Recommendation{
		Kind:  KindReinstallDevice,
		Label: "Reinstall device",
		What: fmt.Sprintf("Windows reports %s (Code %d). Reinstalling makes Windows remove the device and "+
			"scan for hardware changes, so the driver binds from scratch. Installed driver packages are kept. "+
			"If the problem is hardware-related, this may not resolve it.", short, code),
		Alts: []Alt{restartAlt},
	}
}
