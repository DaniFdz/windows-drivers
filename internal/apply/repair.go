package apply

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/DaniFdz/windows-drivers/internal/pnputil"
)

// restartOrEnableDevice runs pnputil /restart-device or /enable-device on one
// device, then re-checks whether Windows reports it healthy.
func restartOrEnableDevice(ctx context.Context, a Action, mode string, logf func(string, ...any)) ActionResult {
	ar := ActionResult{Kind: a.Kind, UpdateID: a.UpdateID, Title: a.Title}
	if strings.TrimSpace(a.InstanceID) == "" {
		ar.Message = "the repair request has no device instance ID"
		return ar
	}
	arg := "/restart-device"
	if mode == "enable" {
		arg = "/enable-device"
	}
	logf("pnputil %s %s", arg, a.InstanceID)
	out, err := pnputil.Run(ctx, arg, a.InstanceID)
	text := strings.TrimSpace(string(out))
	if text != "" {
		ar.Log = truncate(text, 600)
	}
	if err != nil {
		logf("pnputil %s failed: %v (%s)", arg, err, truncate(text, 300))
		ar.Message = fmt.Sprintf("Windows could not %s the device: %s", modeWord(mode), truncate(firstNonEmptyS(text, err.Error()), 300))
		return ar
	}
	time.Sleep(800 * time.Millisecond)
	dev := waitSettled(ctx, a.InstanceID, 8*time.Second, 2500*time.Millisecond)
	if dev == nil {
		ar.Message = "The device was not found after the operation."
		return ar
	}
	ar.DeviceAfter = deviceSummary(dev)
	if dev.ProblemCode > 0 {
		ar.Message = fmt.Sprintf("The device was %s, but Windows still reports problem code %d (%s).",
			pastTense(mode), dev.ProblemCode, codeName(dev.ProblemCode))
		return ar
	}
	ar.OK = true
	ar.Message = fmt.Sprintf("The device was %s and is working now.", pastTense(mode))
	return ar
}

// reinstallDevice removes the device and scans for hardware changes, which
// makes Windows bind the best matching driver from scratch. Driver packages
// stay in the driver store.
func reinstallDevice(ctx context.Context, a Action, logf func(string, ...any)) ActionResult {
	ar := ActionResult{Kind: a.Kind, UpdateID: a.UpdateID, Title: a.Title}
	if strings.TrimSpace(a.InstanceID) == "" {
		ar.Message = "the repair request has no device instance ID"
		return ar
	}
	logf("removing device %s", a.InstanceID)
	out, err := pnputil.Run(ctx, "/remove-device", a.InstanceID)
	text := strings.TrimSpace(string(out))
	if err != nil {
		ar.Message = "Windows could not remove the device: " + truncate(firstNonEmptyS(text, err.Error()), 300)
		ar.Log = truncate(text, 600)
		logf("remove-device failed: %v (%s)", err, truncate(text, 300))
		return ar
	}
	// Give the PnP manager a moment to tear the device down before rescanning.
	time.Sleep(700 * time.Millisecond)
	logf("scanning for hardware changes")
	sout, serr := pnputil.Run(ctx, "/scan-devices")
	if serr != nil {
		logf("scan-devices warning: %v (%s)", serr, truncate(string(sout), 200))
	}
	dev := waitDevice(ctx, a.InstanceID, 10*time.Second)
	if dev == nil {
		ar.Message = "The device did not come back after the hardware scan. A restart may be required."
		return ar
	}
	// The freshly re-enumerated device can briefly report a transitional
	// problem (Code 1 / 10) while its driver finishes starting. Wait until it
	// is healthy or until the same problem has persisted for a few seconds.
	dev = waitSettled(ctx, a.InstanceID, 8*time.Second, 3*time.Second)
	if dev == nil {
		ar.Message = "The device disappeared while it was being re-checked."
		return ar
	}
	ar.DeviceAfter = deviceSummary(dev)
	if dev.ProblemCode > 0 {
		ar.Message = fmt.Sprintf("The device was reinstalled, but Windows still reports problem code %d (%s).",
			dev.ProblemCode, codeName(dev.ProblemCode))
		return ar
	}
	ar.OK = true
	ar.Message = "The device was reinstalled and is working now."
	return ar
}

// restartWindows schedules a restart in five seconds. The user confirmed this
// in the window before the job was created.
func restartWindows(ctx context.Context, a Action, logf func(string, ...any)) ActionResult {
	ar := ActionResult{Kind: a.Kind, UpdateID: a.UpdateID, Title: a.Title}
	out, err := runHidden(ctx, "shutdown.exe", "/r", "/t", "5", "/c", "windows-drivers: restarting to finish device setup")
	if err != nil {
		ar.Message = "Windows could not schedule the restart: " + truncate(firstNonEmptyS(strings.TrimSpace(string(out)), err.Error()), 300)
		return ar
	}
	ar.OK = true
	ar.RebootRequired = true
	ar.Message = "Windows will restart in 5 seconds."
	logf("shutdown scheduled: Windows restarts in 5 seconds")
	return ar
}

func firstNonEmptyS(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func modeWord(mode string) string {
	if mode == "enable" {
		return "enable"
	}
	return "restart"
}

func pastTense(mode string) string {
	if mode == "enable" {
		return "enabled"
	}
	return "restarted"
}

// waitDevice polls for a device row until it shows up (again) or times out.
func waitDevice(ctx context.Context, instanceID string, timeout time.Duration) *pnputil.DeviceRow {
	deadline := time.Now().Add(timeout)
	for {
		if d, err := queryDevice(ctx, instanceID); err == nil && d != nil {
			return d
		}
		if time.Now().After(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(350 * time.Millisecond):
		}
	}
}

// waitSettled polls until the device reports no problem, or until a problem
// has persisted for "settle" (meaning it is not just a re-enumeration blip),
// or until timeout. It returns the last observation.
func waitSettled(ctx context.Context, instanceID string, timeout, settle time.Duration) *pnputil.DeviceRow {
	deadline := time.Now().Add(timeout)
	var last *pnputil.DeviceRow
	var badSince time.Time
	for {
		if d, err := queryDevice(ctx, instanceID); err == nil && d != nil {
			last = d
			if d.ProblemCode == 0 {
				return d
			}
			if badSince.IsZero() {
				badSince = time.Now()
			}
			if time.Since(badSince) >= settle {
				return d
			}
		} else {
			badSince = time.Time{}
		}
		if time.Now().After(deadline) {
			return last
		}
		select {
		case <-ctx.Done():
			return last
		case <-time.After(350 * time.Millisecond):
		}
	}
}

func deviceSummary(dev *pnputil.DeviceRow) string {
	if dev.ProblemCode > 0 {
		return fmt.Sprintf("%s — problem code %d (%s)", dev.Status, dev.ProblemCode, codeName(dev.ProblemCode))
	}
	return fmt.Sprintf("%s (driver %s)", dev.Status, dev.DriverName)
}
