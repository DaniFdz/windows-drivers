// Package model holds the data types windows-drivers works with: a scan report, the
// devices in it and the driver updates available for them.
package model

import (
	"strconv"
	"strings"
	"time"
)

// Device states, in the order the UI treats them (highest priority first).
const (
	StateMissing  = "missing"  // no driver is installed for the device
	StateOutdated = "outdated" // an official newer driver exists
	StateProblem  = "problem"  // Windows reports an error and no newer driver was found
	StateOK       = "ok"
)

// Update sources.
const (
	SourceWindowsUpdate = "windows-update"
	SourceCatalog       = "catalog"
)

type OSInfo struct {
	Caption        string `json:"caption"`
	Version        string `json:"version"`
	Build          string `json:"build"`
	DisplayVersion string `json:"displayVersion"`
	Arch           string `json:"arch"`
	UBR            int    `json:"ubr,omitempty"`
}

// BuildNumber returns the numeric build, or 0 when unknown.
func (o OSInfo) BuildNumber() int {
	if n, err := strconv.Atoi(strings.TrimSpace(o.Build)); err == nil {
		return n
	}
	// Fall back to the version string: "10.0.26100.1742" (major.minor.build.
	// revision) or the shorter "26100.1742" (build.revision).
	parts := strings.Split(strings.TrimSpace(o.Version), ".")
	candidate := ""
	switch {
	case len(parts) >= 3:
		candidate = parts[2]
	case len(parts) > 0:
		candidate = parts[0]
	}
	if n, err := strconv.Atoi(strings.TrimSpace(candidate)); err == nil {
		return n
	}
	return 0
}

func (o OSInfo) IsWindows11() bool { return o.BuildNumber() >= 22000 }

// MarketingVersion converts the display version ("26H2") into a comparable
// number (262). It falls back to the build number when the display version is
// missing or unparsable.
func (o OSInfo) MarketingVersion() int {
	dv := strings.ToUpper(strings.TrimSpace(o.DisplayVersion))
	if len(dv) >= 3 && dv[len(dv)-2] == 'H' {
		if n, err := strconv.Atoi(dv[:len(dv)-2]); err == nil {
			if m, err := strconv.Atoi(dv[len(dv)-1:]); err == nil {
				return n*10 + m
			}
		}
	}
	switch b := o.BuildNumber(); {
	case b >= 26300:
		return 262
	case b >= 26200:
		return 250
	case b >= 26100:
		return 240
	case b >= 22631:
		return 231
	case b >= 22621:
		return 221
	case b >= 22000:
		return 211
	}
	return 0
}

func (o OSInfo) Is64Bit() bool {
	a := strings.ToLower(o.Arch)
	return strings.Contains(a, "64")
}

func (o OSInfo) ArchCode() string {
	a := strings.ToLower(o.Arch)
	if strings.Contains(a, "arm") {
		return "arm64"
	}
	if o.Is64Bit() {
		return "x64"
	}
	return "x86"
}

type GPUInfo struct {
	Name          string `json:"name"`
	DriverVersion string `json:"driverVersion,omitempty"`
	DriverDate    string `json:"driverDate,omitempty"`
	PNPDeviceID   string `json:"pnpId,omitempty"`
	Vendor        string `json:"vendor,omitempty"`
	VRAMBytes     uint64 `json:"vramBytes,omitempty"`
}

type DiskInfo struct {
	Model       string `json:"model"`
	SizeBytes   uint64 `json:"sizeBytes"`
	Interface   string `json:"interface,omitempty"`
	MediaType   string `json:"mediaType,omitempty"`
	PNPDeviceID string `json:"pnpId,omitempty"`
}

type Machine struct {
	ComputerName      string     `json:"computerName"`
	Manufacturer      string     `json:"manufacturer,omitempty"`
	Model             string     `json:"model,omitempty"`
	CPUName           string     `json:"cpuName,omitempty"`
	Cores             int        `json:"cores,omitempty"`
	LogicalCPUs       int        `json:"logicalCpus,omitempty"`
	RAMBytes          uint64     `json:"ramBytes,omitempty"`
	MemorySummary     string     `json:"memorySummary,omitempty"`
	BoardManufacturer string     `json:"boardManufacturer,omitempty"`
	BoardProduct      string     `json:"boardProduct,omitempty"`
	BIOSVersion       string     `json:"biosVersion,omitempty"`
	BIOSDate          string     `json:"biosDate,omitempty"`
	GPUs              []GPUInfo  `json:"gpus,omitempty"`
	Disks             []DiskInfo `json:"disks,omitempty"`
}

// DriverPackage is a driver package as listed in the Windows Driver Store
// (pnputil /enum-drivers).
type DriverPackage struct {
	DriverName   string `json:"driverName"` // oemNN.inf
	OriginalName string `json:"originalName,omitempty"`
	Provider     string `json:"provider,omitempty"`
	ClassName    string `json:"className,omitempty"`
	ClassGUID    string `json:"classGuid,omitempty"`
	Version      string `json:"version,omitempty"`
	Date         string `json:"date,omitempty"` // YYYY-MM-DD
	Signer       string `json:"signer,omitempty"`
	Attributes   string `json:"attributes,omitempty"`
	InStore      bool   `json:"inStore"`
}

// AvailableUpdate is a driver update found for a device, either pending in
// Windows Update or published in the Microsoft Update Catalog.
type AvailableUpdate struct {
	Source         string `json:"source"` // windows-update | catalog
	UpdateID       string `json:"updateId"`
	Title          string `json:"title"`
	Provider       string `json:"provider,omitempty"`
	Version        string `json:"version,omitempty"`
	Date           string `json:"date,omitempty"` // YYYY-MM-DD
	Classification string `json:"classification,omitempty"`
	SizeBytes      int64  `json:"sizeBytes,omitempty"`
	Description    string `json:"description,omitempty"`
	HardwareID     string `json:"hardwareId,omitempty"`
	Query          string `json:"query,omitempty"` // catalog search term used
	URL            string `json:"url,omitempty"`   // direct download URL (cab)
	Digest         string `json:"digest,omitempty"`
	FileName       string `json:"fileName,omitempty"`
	Installable    bool   `json:"installable"`
	// Reason states why this update is considered newer, e.g.
	// "Installed 1.927.0.202 (2022-06-21) → available 1.1146.2.576 (2026-02-11)".
	Reason string `json:"reason,omitempty"`
	// Candidates is the number of catalog releases found for the device.
	Candidates int `json:"candidates,omitempty"`
}

// Device is one connected hardware device (or, when Synthetic, a pending
// Windows Update driver for a device that is not currently connected).
type Device struct {
	InstanceID     string           `json:"instanceId"`
	Name           string           `json:"name"`
	Class          string           `json:"class"`
	ClassGUID      string           `json:"classGuid,omitempty"`
	Manufacturer   string           `json:"manufacturer,omitempty"`
	Status         string           `json:"status,omitempty"`
	ProblemCode    int              `json:"problemCode,omitempty"`
	ProblemText    string           `json:"problemText,omitempty"`
	ProblemShort   string           `json:"problemShort,omitempty"`
	DriverInf      string           `json:"driverInf,omitempty"`
	DriverVersion  string           `json:"driverVersion,omitempty"`
	DriverDate     string           `json:"driverDate,omitempty"` // YYYY-MM-DD
	DriverProvider string           `json:"driverProvider,omitempty"`
	DriverSigner   string           `json:"driverSigner,omitempty"`
	Signed         bool             `json:"signed"`
	HasDriver      bool             `json:"hasDriver"`
	HardwareID     string           `json:"hardwareId,omitempty"`
	CatalogQuery   string           `json:"catalogQuery,omitempty"`
	DriverPackage  *DriverPackage   `json:"driverPackage,omitempty"`
	Update         *AvailableUpdate `json:"update,omitempty"`
	State          string           `json:"state"`
	HasProblem     bool             `json:"hasProblem,omitempty"`
	Missing        bool             `json:"missing,omitempty"`
	Outdated       bool             `json:"outdated,omitempty"`
	Synthetic      bool             `json:"synthetic,omitempty"`
	// Internal marks software/virtual PnP nodes (audio endpoints, volumes,
	// per-core processor nodes, protocol children) that are not shown as
	// hardware devices. They stay in JSON reports for completeness.
	Internal bool     `json:"internal,omitempty"`
	Notes    []string `json:"notes,omitempty"`
}

func (d *Device) Actionable() bool {
	return d.Missing || d.Outdated || d.HasProblem
}

type Stats struct {
	Total       int `json:"total"`    // hardware devices shown in the list
	Internal    int `json:"internal"` // software/virtual PnP nodes hidden from the list
	Rows        int `json:"rows"`     // rows in the device list (visible devices + pending Windows Update items)
	OK          int `json:"ok"`
	Outdated    int `json:"outdated"`
	Missing     int `json:"missing"`
	Problems    int `json:"problems"`
	NeedsAction int `json:"needsAction"`
	Updates     int `json:"updates"`
	WUUpdates   int `json:"wuUpdates"`
	CatUpdates  int `json:"catUpdates"`
}

type Report struct {
	AppVersion string    `json:"appVersion"`
	ScannedAt  time.Time `json:"scannedAt"`
	DurationMS int64     `json:"durationMs"`
	OS         OSInfo    `json:"os"`
	Machine    Machine   `json:"machine"`
	Stats      Stats     `json:"stats"`
	Devices    []Device  `json:"devices"`
	Notes      []string  `json:"notes,omitempty"`
}

// CountActions recomputes Stats from Devices. Internal (software) nodes are
// counted separately and excluded from the headline numbers.
func (r *Report) CountActions() {
	s := Stats{}
	for i := range r.Devices {
		d := &r.Devices[i]
		if d.Internal && !d.Synthetic {
			s.Internal++
			continue
		}
		s.Rows++
		if !d.Synthetic {
			s.Total++
			if d.Missing {
				s.Missing++
			}
			if d.HasProblem {
				s.Problems++
			}
		}
		switch d.State {
		case StateOK:
			s.OK++
		case StateOutdated:
			s.Outdated++
		}
		if d.Actionable() {
			s.NeedsAction++
		}
		if d.Update != nil {
			s.Updates++
			switch d.Update.Source {
			case SourceWindowsUpdate:
				s.WUUpdates++
			case SourceCatalog:
				s.CatUpdates++
			}
		}
	}
	r.Stats = s
}

// SortDevices orders rows so actionable items come first, then by class and
// name, which is how the list is displayed.
func (r *Report) SortDevices() {
	rank := func(d *Device) int {
		switch {
		case d.Internal && !d.Synthetic:
			return 3
		case d.State == StateMissing:
			return 0
		case d.State == StateOutdated:
			return 1
		case d.State == StateProblem:
			return 2
		}
		return 3
	}
	// insertion sort is stable and fast enough for a few hundred devices
	for i := 1; i < len(r.Devices); i++ {
		for j := i; j > 0; j-- {
			a, b := &r.Devices[j-1], &r.Devices[j]
			less := false
			if rank(a) != rank(b) {
				less = rank(b) < rank(a)
			} else if !strings.EqualFold(a.Class, b.Class) {
				less = strings.ToLower(b.Class) < strings.ToLower(a.Class)
			} else if !strings.EqualFold(a.Name, b.Name) {
				less = strings.ToLower(b.Name) < strings.ToLower(a.Name)
			}
			if !less {
				break
			}
			r.Devices[j-1], r.Devices[j] = r.Devices[j], r.Devices[j-1]
		}
	}
}
