// Package scan builds a driver report for the local machine: hardware
// inventory, every connected device with its installed driver, Windows Update
// driver offers, and Microsoft Update Catalog releases that are newer than the
// installed driver.
package scan

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/DaniFdz/windows-drivers/internal/catalog"
	"github.com/DaniFdz/windows-drivers/internal/inventory"
	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/pnputil"
	"github.com/DaniFdz/windows-drivers/internal/vercmp"
	"github.com/DaniFdz/windows-drivers/internal/version"
)

// Sources are injectable for tests. Production talks to Windows; tests swap
// these for synthetic machines so hardware the author does not own can be
// exercised end to end.
var (
	readInventory = func(ctx context.Context) (*inventory.Data, error) {
		return inventory.RunWithTimeout(ctx, 120*time.Second)
	}
	enumerateDevices  = pnputil.EnumerateDevices
	enumeratePackages = pnputil.EnumeratePackages
)

// Options controls a scan.
type Options struct {
	SkipCatalog        bool
	SkipWindowsUpdate  bool // inventory is still read, only WU matching is skipped
	CatalogCacheDir    string
	CatalogConcurrency int
	Progress           func(stage string, done, total int)
}

// Run performs a full scan. It never panics on missing data: failures of
// individual sources are recorded in Report.Notes and the scan continues.
func Run(ctx context.Context, opt Options) (*model.Report, error) {
	started := time.Now()
	rep := &model.Report{AppVersion: version.Version, ScannedAt: started}

	var noteMu sync.Mutex
	note := func(format string, a ...any) {
		noteMu.Lock()
		rep.Notes = append(rep.Notes, fmt.Sprintf(format, a...))
		noteMu.Unlock()
	}
	progress := func(stage string, done, total int) {
		if opt.Progress != nil {
			opt.Progress(stage, done, total)
		}
	}

	progress("Reading hardware and drivers", 0, 0)

	// ---- Stage 1: inventory, devices and driver store in parallel ----------
	var (
		inv     *inventory.Data
		invErr  error
		devRows []pnputil.DeviceRow
		devErr  error
		pkgRows []pnputil.PackageRow
		pkgErr  error
		wg      sync.WaitGroup
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		inv, invErr = readInventory(ctx)
	}()
	go func() {
		defer wg.Done()
		devRows, devErr = enumerateDevices(ctx)
	}()
	go func() {
		defer wg.Done()
		pkgRows, pkgErr = enumeratePackages(ctx)
	}()
	wg.Wait()

	if devErr != nil {
		return nil, fmt.Errorf("could not list devices: %w", devErr)
	}
	if pkgErr != nil {
		note("Driver store could not be read: %v", pkgErr)
	}
	if invErr != nil {
		note("System inventory failed: %v", invErr)
	} else {
		rep.OS, rep.Machine = inv.ToModel()
	}

	// ---- Stage 2: build device rows ---------------------------------------
	packages := make(map[string]*model.DriverPackage, len(pkgRows))
	for _, p := range pnputil.PackagesToModel(pkgRows) {
		pp := p
		packages[strings.ToLower(p.DriverName)] = &pp
	}
	signed := map[string]inventory.SignedDriver{}
	if inv != nil {
		for _, s := range inv.SignedDrivers {
			signed[strings.ToLower(s.DeviceID)] = s
		}
	}

	devices := make([]model.Device, 0, len(devRows))
	for _, r := range devRows {
		d := model.Device{
			InstanceID:   r.InstanceID,
			Name:         strings.TrimSpace(r.Description),
			Class:        strings.TrimSpace(r.ClassName),
			ClassGUID:    r.ClassGUID,
			Manufacturer: strings.TrimSpace(r.Manufacturer),
			Status:       r.Status,
			ProblemCode:  NormalizeProblemCode(r.Status, r.ProblemCode),
			DriverInf:    r.DriverName,
			HardwareID:   DeriveHardwareID(r.InstanceID),
			CatalogQuery: DeriveCatalogQuery(r.InstanceID),
		}
		if s, ok := signed[strings.ToLower(r.InstanceID)]; ok {
			// Win32_PnPSignedDriver returns English device names regardless of
			// the Windows display language; prefer them over the localized
			// pnputil description so the list is consistent.
			if n := strings.TrimSpace(s.DeviceName); n != "" && !strings.EqualFold(n, "Unknown") {
				d.Name = n
			} else if d.Name == "" {
				d.Name = n
			}
			if d.Class == "" {
				d.Class = s.DeviceClass
			}
			d.DriverVersion = s.DriverVersion
			d.DriverDate = vercmp.FormatDate(s.DriverDate)
			d.DriverProvider = strings.TrimSpace(s.Provider)
			d.DriverSigner = s.Signer
			d.Signed = s.IsSigned
			if s.InfName != "" {
				d.DriverInf = s.InfName
			}
			d.HasDriver = s.DriverVersion != ""
		}
		if d.DriverProvider == "" {
			d.DriverProvider = d.Manufacturer
		}
		if d.DriverInf != "" {
			if p, ok := packages[strings.ToLower(d.DriverInf)]; ok {
				cp := *p
				// The driver store's version/date is the package's own; the
				// signed-driver value is what the device is actually using.
				if cp.Version == "" {
					cp.Version = d.DriverVersion
				}
				if cp.Date == "" {
					cp.Date = d.DriverDate
				}
				d.DriverPackage = &cp
				if d.DriverVersion == "" && p.Version != "" {
					d.DriverVersion = p.Version
					d.DriverDate = p.Date
					d.HasDriver = true
				}
				if d.DriverSigner == "" {
					d.DriverSigner = p.Signer
					d.Signed = p.Signer != ""
				}
			}
		}
		if d.Name == "" {
			d.Name = "(unnamed device)"
		}
		if d.Class == "" {
			d.Class = "Unknown"
		}
		d.HasProblem = d.ProblemCode > 0
		d.Missing = d.ProblemCode == 28 || (d.HasProblem && !d.HasDriver)
		d.ProblemShort, d.ProblemText = ProblemForCode(d.ProblemCode)
		devices = append(devices, d)
	}

	// ---- Stage 3: Windows Update pending driver updates -------------------
	wuMatched := map[int]bool{}
	if inv == nil {
		note("Windows Update was not checked because the inventory failed.")
	} else if !opt.SkipWindowsUpdate {
		if inv.WU.Error != "" {
			note("Windows Update search failed: %s", inv.WU.Error)
		} else {
			progress("Checking Windows Update", 0, inv.WU.Count)
			for _, u := range inv.WU.Updates {
				up := wuToUpdate(u)
				idx := matchDevice(devices, u.DriverHardwareID)
				if idx >= 0 {
					d := &devices[idx]
					if d.Update == nil || wuBetter(up, d.Update) {
						uCopy := up
						d.Update = &uCopy
					}
					d.Outdated = true
					wuMatched[idx] = true
					continue
				}
				// No connected device matches: show it as its own row.
				sd := model.Device{
					InstanceID:     "wu:" + up.UpdateID,
					Name:           firstNonEmpty(u.DriverModel, stripUpdateSuffix(up.Title)),
					Class:          "Windows Update",
					Manufacturer:   u.DriverManufacturer,
					Status:         "",
					DriverProvider: u.DriverProvider,
					HardwareID:     strings.ToUpper(u.DriverHardwareID),
					Update:         &up,
					Outdated:       true,
					Synthetic:      true,
					Notes:          []string{"Pending Windows Update driver. No matching device is connected right now; installing it makes it available when the device is attached."},
				}
				devices = append(devices, sd)
			}
		}
	}

	// ---- Stage 4: Microsoft Update Catalog --------------------------------
	if opt.SkipCatalog {
		note("Microsoft Update Catalog check was skipped (--no-catalog).")
	} else {
		runCatalog(ctx, devices, rep, opt, note, progress)
	}

	// ---- Stage 5: states, ordering, stats ---------------------------------
	for i := range devices {
		d := &devices[i]
		d.Outdated = d.Update != nil
		switch {
		case d.Missing:
			d.State = model.StateMissing
		case d.Outdated:
			d.State = model.StateOutdated
		case d.HasProblem:
			d.State = model.StateProblem
		default:
			d.State = model.StateOK
		}
		d.Internal = IsSystemNode(d)
	}
	rep.Devices = devices
	rep.SortDevices()
	rep.CountActions()
	rep.DurationMS = time.Since(started).Milliseconds()
	return rep, nil
}

// hiddenClasses are PnP classes made of software functions rather than
// hardware devices. They never appear as devices in the list.
var hiddenClasses = map[string]bool{
	"AUDIOENDPOINT":         true,
	"PROCESSOR":             true,
	"VOLUME":                true,
	"VOLUMESNAPSHOT":        true,
	"PRINTQUEUE":            true,
	"SOFTWARECOMPONENT":     true,
	"AUDIOPROCESSINGOBJECT": true,
	"COMPUTER":              true,
	"SOFTWAREDEVICE":        true,
	"WPD":                   true,
}

// IsSystemNode reports whether a PnP node is a software or virtual entry that
// should be hidden from the hardware list (anything with an actionable
// driver state stays visible).
func IsSystemNode(d *model.Device) bool {
	if d.Synthetic || d.Actionable() {
		return false
	}
	cls := strings.ToUpper(strings.TrimSpace(d.Class))
	inst := strings.ToUpper(d.InstanceID)
	pre := inst
	if i := strings.Index(inst, `\`); i >= 0 {
		pre = inst[:i]
	}
	ms := providerIsMicrosoft(d.DriverProvider)
	if hiddenClasses[cls] {
		return true
	}
	if pre == "SWD" { // software enumerated devices
		return true
	}
	if strings.HasPrefix(pre, "{") { // interface GUID enumerated (virtual adapters)
		return true
	}
	if cls == "SYSTEM" && ms {
		return true
	}
	if pre == "ROOT" && ms {
		return true
	}
	switch pre {
	case "BTH", "BTHENUM", "BTHLE", "BTHLEDEVICE", "BTHHFENUM":
		return true
	}
	if (cls == "HIDCLASS" || cls == "KEYBOARD" || cls == "MOUSE") && ms && (pre == "HID" || pre == "BTHLEDEVICE") {
		return true
	}
	if cls == "UNKNOWN" || cls == "" {
		return true
	}
	return false
}

// wuToUpdate converts a Windows Update driver entry to the report type.
func wuToUpdate(u inventory.WUUpdate) model.AvailableUpdate {
	ver := VersionFromTitle(u.Title)
	size := u.MaxDownloadSize
	if size == 0 {
		size = u.MinDownloadSize
	}
	return model.AvailableUpdate{
		Source:         model.SourceWindowsUpdate,
		UpdateID:       u.UpdateID,
		Title:          u.Title,
		Provider:       u.DriverProvider,
		Version:        ver,
		Date:           vercmp.FormatDate(u.DriverVerDate),
		Classification: u.DriverClass,
		SizeBytes:      size,
		Description:    u.Description,
		HardwareID:     strings.ToUpper(u.DriverHardwareID),
		Installable:    true,
	}
}

func wuBetter(a model.AvailableUpdate, b *model.AvailableUpdate) bool {
	if vercmp.Compare(a.Version, b.Version) != 0 {
		return vercmp.Compare(a.Version, b.Version) > 0
	}
	return a.Date > b.Date
}

var titleVersionRe = regexp.MustCompile(`\((\d+(?:\.\d+){1,3}(?:\.\d+)?)\)\s*$`)
var bareVersionRe = regexp.MustCompile(`\b(\d+(?:\.\d+){2,3})\b`)

// VersionFromTitle pulls the driver version out of a Windows Update title such
// as "NVIDIA Display Driver Update (32.0.16.1724)" or
// "Realtek - Net - 1168.10.720.2022".
func VersionFromTitle(title string) string {
	if m := titleVersionRe.FindStringSubmatch(strings.TrimSpace(title)); m != nil {
		return m[1]
	}
	if m := bareVersionRe.FindStringSubmatch(title); m != nil {
		return m[1]
	}
	return ""
}

func stripUpdateSuffix(title string) string {
	t := strings.TrimSpace(title)
	t = strings.TrimSuffix(t, " Driver Update")
	// Remove a trailing "(version)".
	t = titleVersionRe.ReplaceAllString(t, "")
	t = strings.TrimSuffix(t, " -")
	return strings.TrimSpace(t)
}

func labelClass(c string) string {
	switch strings.ToLower(strings.TrimSpace(c)) {
	case "display":
		return "Display"
	case "net":
		return "Network"
	case "media":
		return "Audio / Media"
	case "bluetooth":
		return "Bluetooth"
	case "system":
		return "System"
	case "otherhardware":
		return "Other hardware"
	}
	if c == "" {
		return ""
	}
	return c
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// DeriveHardwareID returns the device instance ID without its instance suffix:
// "PCI\VEN_10EC&DEV_8168&SUBSYS_7C951462&REV_15\010000...". The part before the
// final backslash is the primary hardware ID for PCI, USB and HDAUDIO devices.
func DeriveHardwareID(instanceID string) string {
	i := strings.LastIndex(instanceID, `\`)
	if i <= 0 {
		return instanceID
	}
	return instanceID[:i]
}

var (
	pciVenDevRe = regexp.MustCompile(`(?i)VEN_([0-9A-F]{4})&DEV_([0-9A-F]{4})`)
	usbVidPidRe = regexp.MustCompile(`(?i)VID_([0-9A-F]{4})&PID_([0-9A-F]{4})`)
	acpiFirstRe = regexp.MustCompile(`(?i)^ACPI\\([A-Z0-9_]+)`)
)

// DeriveCatalogQuery builds the search term used against the Microsoft Update
// Catalog for a device instance ID. It returns "" for buses the catalog does
// not index by hardware ID (storage volumes, software devices, generic ACPI).
//
// The query is deliberately device-level (VEN&DEV, VID&PID) rather than the
// full hardware ID with SUBSYS: catalog packages are published per device, and
// searching with the subsystem ID misses generic vendor packages.
func DeriveCatalogQuery(instanceID string) string {
	upper := strings.ToUpper(instanceID)
	bus := upper
	if i := strings.Index(upper, `\`); i >= 0 {
		bus = upper[:i]
	}
	switch bus {
	case "PCI":
		if m := pciVenDevRe.FindStringSubmatch(upper); m != nil {
			return "PCI\\VEN_" + m[1] + "&DEV_" + m[2]
		}
	case "USB":
		if m := usbVidPidRe.FindStringSubmatch(upper); m != nil {
			return "USB\\VID_" + m[1] + "&PID_" + m[2]
		}
	case "HDAUDIO":
		if m := pciVenDevRe.FindStringSubmatch(upper); m != nil {
			return "HDAUDIO\\FUNC_01&VEN_" + m[1] + "&DEV_" + m[2]
		}
	case "HID":
		if m := usbVidPidRe.FindStringSubmatch(upper); m != nil {
			return "HID\\VID_" + m[1] + "&PID_" + m[2]
		}
	case "ACPI":
		if m := acpiFirstRe.FindStringSubmatch(upper); m != nil {
			name := m[1]
			if strings.HasPrefix(name, "PNP") || strings.HasPrefix(name, "MSFT") || strings.HasPrefix(name, "ACPI") {
				return ""
			}
			return "ACPI\\" + name
		}
	}
	return ""
}

// HWIDMatches reports whether a driver hardware ID (possibly a comma-separated
// list) covers a device instance ID. A driver ID matches when it is a prefix of
// the instance ID at a bus token boundary: a full hardware ID followed by \,
// the base VEN/DEV (or VID/PID) followed by &SUBSYS or &MI_, or a USB composite
// parent (no &MI_) followed by &MI_xx.
func HWIDMatches(driverHWID, instanceID string) bool {
	inst := strings.ToLower(strings.TrimSpace(instanceID))
	for _, h := range strings.FieldsFunc(driverHWID, func(r rune) bool { return r == ',' || r == ';' }) {
		hn := strings.ToLower(strings.TrimSpace(h))
		if hn == "" || !strings.HasPrefix(inst, hn) {
			continue
		}
		rest := inst[len(hn):]
		if rest == "" || rest[0] == '\\' || rest[0] == '&' {
			return true
		}
	}
	return false
}

// matchDevice finds the device a Windows Update hardware ID refers to.
func matchDevice(devices []model.Device, hwid string) int {
	if strings.TrimSpace(hwid) == "" {
		return -1
	}
	for i := range devices {
		if devices[i].Synthetic {
			continue
		}
		if HWIDMatches(hwid, devices[i].InstanceID) {
			return i
		}
	}
	return -1
}

// providerIsMicrosoft reports whether a driver provider is Microsoft's inbox
// driver. Devices using inbox drivers are left alone by the catalog check.
func providerIsMicrosoft(provider string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	return p == "" || strings.HasPrefix(p, "microsoft")
}

// runCatalog checks the Microsoft Update Catalog for newer drivers on devices
// that use a vendor-supplied driver or have a problem.
func runCatalog(ctx context.Context, devices []model.Device, rep *model.Report, opt Options, note func(string, ...any), progress func(string, int, int)) {
	if rep.OS.BuildNumber() == 0 {
		note("Microsoft Update Catalog check skipped: the Windows version could not be determined.")
		return
	}
	type candidate struct {
		devIdx int
		query  string
	}
	var cands []candidate
	seenQuery := map[string]bool{}
	var queries []string
	for i := range devices {
		d := &devices[i]
		if d.Synthetic || d.Internal || d.CatalogQuery == "" || d.Update != nil {
			continue
		}
		// Only third-party drivers, or devices with a problem / no driver.
		if providerIsMicrosoft(d.DriverProvider) && !d.HasProblem {
			continue
		}
		cands = append(cands, candidate{devIdx: i, query: d.CatalogQuery})
		if !seenQuery[d.CatalogQuery] {
			seenQuery[d.CatalogQuery] = true
			queries = append(queries, d.CatalogQuery)
		}
	}
	if len(cands) == 0 {
		return
	}

	client := catalog.New(opt.CatalogCacheDir)
	n := opt.CatalogConcurrency
	if n <= 0 {
		n = 5
	}

	// Fetch all unique searches concurrently.
	type searchRes struct {
		rows []catalog.Row
		err  error
	}
	results := make(map[string]searchRes, len(queries))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, n)
	done := 0
	total := len(queries)
	progress("Checking Microsoft Update Catalog", 0, total)
	for _, q := range queries {
		wg.Add(1)
		go func(q string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			rows, err := client.Search(ctx, q)
			mu.Lock()
			results[q] = searchRes{rows: rows, err: err}
			done++
			progress("Checking Microsoft Update Catalog", done, total)
			mu.Unlock()
		}(q)
	}
	wg.Wait()

	// Evaluate per device; collect the update IDs whose download link we need.
	type found struct {
		devIdx int
		row    catalog.Row
		reason string
		cands  int
	}
	var founds []found
	chosen := map[string]catalog.Row{}
	dlNeeded := map[string]bool{}
	var dlOrder []string
	failed := 0
	firstErr := ""
	for _, c := range cands {
		res := results[c.query]
		if res.err != nil {
			failed++
			if firstErr == "" {
				firstErr = res.err.Error()
			}
			continue
		}
		d := &devices[c.devIdx]
		best, newer, reason := catalog.SelectBest(res.rows, rep.OS, d.DriverVersion, d.DriverDate)
		if best == nil || !newer {
			continue
		}
		founds = append(founds, found{devIdx: c.devIdx, row: *best, reason: reason, cands: countApplicable(res.rows, rep.OS)})
		chosen[best.GUID] = *best
		if !dlNeeded[best.GUID] {
			dlNeeded[best.GUID] = true
			dlOrder = append(dlOrder, best.GUID)
		}
	}
	if failed > 0 {
		note("Microsoft Update Catalog: %d of %d lookups failed (%s)", failed, total, firstErr)
	}

	// Resolve download links for the chosen updates (concurrently, bounded).
	type dlRes struct {
		files []catalog.File
		err   error
	}
	dl := make(map[string]dlRes, len(dlOrder))
	if len(dlOrder) > 0 {
		progress("Resolving catalog downloads", 0, len(dlOrder))
		var wg2 sync.WaitGroup
		var mu2 sync.Mutex
		var done2 int
		for _, guid := range dlOrder {
			wg2.Add(1)
			go func(guid string) {
				defer wg2.Done()
				files, err := client.DownloadInfo(ctx, guid)
				mu2.Lock()
				dl[guid] = dlRes{files: files, err: err}
				done2++
				progress("Resolving catalog downloads", done2, len(dlOrder))
				mu2.Unlock()
			}(guid)
		}
		wg2.Wait()
	}

	for _, f := range founds {
		d := &devices[f.devIdx]
		up := model.AvailableUpdate{
			Source:         model.SourceCatalog,
			UpdateID:       f.row.GUID,
			Title:          f.row.Title,
			Version:        f.row.Version,
			Date:           f.row.Date,
			Classification: f.row.Classification,
			SizeBytes:      f.row.SizeBytes,
			HardwareID:     d.CatalogQuery,
			Query:          d.CatalogQuery,
			Reason:         f.reason,
			Candidates:     f.cands,
			Description:    fmt.Sprintf("Microsoft Update Catalog release %s published %s.", f.row.Version, f.row.Date),
		}
		if info, ok := dl[f.row.GUID]; ok && info.err == nil {
			var cab *catalog.File
			for i := range info.files {
				if info.files[i].IsCab() {
					cab = &info.files[i]
					break
				}
			}
			if cab != nil {
				up.URL = cab.URL
				up.Digest = cab.Digest
				up.FileName = cab.Name
				up.Installable = true
			} else {
				up.URL = info.files[0].URL
				up.FileName = info.files[0].Name
				up.Installable = false
				d.Notes = append(d.Notes, "The catalog package is not a CAB; it must be installed manually.")
			}
		} else if ok && info.err != nil {
			up.Installable = false
			d.Notes = append(d.Notes, "Could not resolve the catalog download link: "+info.err.Error())
		}
		d.Update = &up
		d.Outdated = true
	}
}

// countApplicable counts the distinct catalog driver versions that apply to os
// (used for the details panel: "N releases checked").
func countApplicable(rows []catalog.Row, os model.OSInfo) int {
	seen := map[string]bool{}
	for _, r := range rows {
		if v := catalog.EffectiveVersion(r); v != "" && catalog.Applicable(r, os) {
			seen[v] = true
		}
	}
	return len(seen)
}

// NormalizeProblemCode fills in the Windows error code for states pnputil
// reports only as a status. A disabled device comes back as Status=Disabled
// with an empty ProblemCode; Windows' own code for that state is 22
// (CM_PROB_DISABLED), which Device Manager shows as "This device is disabled".
func NormalizeProblemCode(status string, code int) int {
	if code == 0 && strings.EqualFold(strings.TrimSpace(status), "Disabled") {
		return 22
	}
	return code
}

// ProblemForCode returns a short label and a longer description for a Windows
// Device Manager problem code.
func ProblemForCode(code int) (short, long string) {
	switch code {
	case 0:
		return "", ""
	case 1:
		return "Not configured", "This device is not configured correctly. (Code 1)"
	case 3:
		return "Driver corrupted", "The driver for this device might be corrupted, or your system may be running low on memory. (Code 3)"
	case 10:
		return "Cannot start", "This device cannot start. (Code 10)"
	case 12:
		return "Resource conflict", "This device cannot find enough free resources that it can use. (Code 12)"
	case 14:
		return "Restart required", "This device cannot work properly until you restart your computer. (Code 14)"
	case 16:
		return "Resources not identified", "Windows cannot identify all the resources this device uses. (Code 16)"
	case 18:
		return "Reinstall driver", "Reinstall the drivers for this device. (Code 18)"
	case 19:
		return "Registry damaged", "Windows cannot start this hardware device because its configuration information (in the registry) is incomplete or damaged. (Code 19)"
	case 21:
		return "Being removed", "Windows is removing this device. (Code 21)"
	case 22:
		return "Device disabled", "This device is disabled. (Code 22)"
	case 24:
		return "Device not present", "This device is not present, is not working properly, or does not have all its drivers installed. (Code 24)"
	case 28:
		return "No driver", "The drivers for this device are not installed. (Code 28)"
	case 31:
		return "Driver cannot load", "This device is not working properly because Windows cannot load the drivers required for this device. (Code 31)"
	case 32:
		return "Driver disabled", "A driver for this device was not required, and has been disabled. (Code 32)"
	case 37:
		return "Driver failed to initialize", "Windows cannot initialize the device driver for this hardware. (Code 37)"
	case 39:
		return "Driver corrupted or missing", "Windows cannot load the device driver for this hardware. The driver may be corrupted or missing. (Code 39)"
	case 43:
		return "Device stopped", "Windows has stopped this device because it has reported problems. (Code 43)"
	case 45:
		return "Restart required", "You need to restart your computer before the driver functions properly. (Code 45)"
	case 52:
		return "Signature not verified", "Windows cannot verify the digital signature for the drivers required for this device. (Code 52)"
	}
	return fmt.Sprintf("Error %d", code), fmt.Sprintf("Windows reports error code %d for this device.", code)
}
