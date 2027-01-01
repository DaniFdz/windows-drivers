// Package apply performs driver installs in an elevated helper process:
// create a restore point, then either install a pending Windows Update driver
// or download, verify and install a Microsoft Update Catalog driver package.
package apply

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/DaniFdz/windows-drivers/internal/catalog"
	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/pnputil"
	"github.com/DaniFdz/windows-drivers/internal/repair"
)

//go:embed wua_install.ps1
var wuaInstallScript string

//go:embed restore_point.ps1
var restorePointScript string

//go:embed verify_signatures.ps1
var verifySignaturesScript string

// Kind values for a job action.
const (
	KindWUInstall      = "wu-install"
	KindCatalogInstall = "catalog-install"
)

// Action is one driver change requested through the UI.
type Action struct {
	Kind       string `json:"kind"`
	UpdateID   string `json:"updateId"`
	Title      string `json:"title"`
	Version    string `json:"version,omitempty"`
	Date       string `json:"date,omitempty"`
	InstanceID string `json:"instanceId,omitempty"`
	HwID       string `json:"hwId,omitempty"` // hardware ID the INF must list
	URL        string `json:"url,omitempty"`
	Digest     string `json:"digest,omitempty"`
	FileName   string `json:"fileName,omitempty"`
}

// Job is the file passed to the elevated helper.
type Job struct {
	Actions []Action `json:"actions"`
}

type RestorePoint struct {
	Attempted    bool   `json:"attempted"`
	Satisfied    bool   `json:"satisfied"`
	Created      bool   `json:"created"`
	RecentExists bool   `json:"recentExists"`
	LatestTime   string `json:"latestTime,omitempty"`
	Message      string `json:"message,omitempty"`
}

type ActionResult struct {
	Kind           string `json:"kind"`
	UpdateID       string `json:"updateId"`
	Title          string `json:"title"`
	OK             bool   `json:"ok"`
	Message        string `json:"message"`
	RebootRequired bool   `json:"rebootRequired,omitempty"`
	Log            string `json:"log,omitempty"`
	DeviceAfter    string `json:"deviceAfter,omitempty"`
}

type Result struct {
	OK             bool           `json:"ok"`
	StartedAt      time.Time      `json:"startedAt"`
	DurationMS     int64          `json:"durationMs"`
	RestorePoint   RestorePoint   `json:"restorePoint"`
	Actions        []ActionResult `json:"actions"`
	RebootRequired bool           `json:"rebootRequired"`
	LogPath        string         `json:"logPath,omitempty"`
	Error          string         `json:"error,omitempty"`
}

// DataDir is the per-user application data directory
// (%LocalAppData%\windows-drivers on Windows).
func DataDir() string {
	if d, err := os.UserCacheDir(); err == nil && d != "" {
		return filepath.Join(d, "windows-drivers")
	}
	return filepath.Join(os.TempDir(), "windows-drivers")
}

// LogDir returns the directory for apply logs.
func LogDir() string { return filepath.Join(DataDir(), "logs") }

// Run executes a job and writes the result JSON. It always attempts to write a
// result file, even when the job fails early, so the GUI can show what happened.
func Run(ctx context.Context, jobPath, resultPath string) (*Result, error) {
	started := time.Now()
	res := &Result{StartedAt: started}
	var logBuf bytes.Buffer
	logPath := filepath.Join(LogDir(), fmt.Sprintf("apply-%s.log", started.Format("20060102-150405")))
	res.LogPath = logPath
	logf := func(format string, a ...any) {
		line := fmt.Sprintf("%s  %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, a...))
		logBuf.WriteString(line)
	}

	finish := func(err error) (*Result, error) {
		res.DurationMS = time.Since(started).Milliseconds()
		if err != nil {
			res.OK = false
			if res.Error == "" {
				res.Error = err.Error()
			}
			logf("FAILED: %v", err)
		}
		logf("done: ok=%v rebootRequired=%v", res.OK, res.RebootRequired)
		_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
		_ = os.WriteFile(logPath, logBuf.Bytes(), 0o644)
		if resultPath != "" {
			writeResult(resultPath, res)
		}
		return res, err
	}

	if !IsElevated() {
		return finish(errors.New("administrator privileges are required to install drivers"))
	}

	jb, err := os.ReadFile(jobPath)
	if err != nil {
		return finish(fmt.Errorf("cannot read job file: %w", err))
	}
	var job Job
	if err := json.Unmarshal(jb, &job); err != nil {
		return finish(fmt.Errorf("invalid job file: %w", err))
	}
	if len(job.Actions) == 0 {
		return finish(errors.New("the job contains no actions"))
	}
	logf("windows-drivers apply: %d action(s)", len(job.Actions))

	// ---- Restore point (only jobs that change drivers need one) ----------
	if jobNeedsRestorePoint(job) {
		rp, err := ensureRestorePoint(ctx, logf)
		res.RestorePoint = rp
		if err != nil {
			return finish(fmt.Errorf("no restore point: %w", err))
		}
	} else {
		logf("no restore point needed for this repair job")
	}

	// ---- Actions ---------------------------------------------------------
	catClient := catalog.New(filepath.Join(DataDir(), "cache"))
	allOK := true
	for i, a := range job.Actions {
		logf("--- action %d/%d: %s: %s", i+1, len(job.Actions), a.Kind, a.Title)
		var ar ActionResult
		switch a.Kind {
		case KindWUInstall:
			ar = installWindowsUpdate(ctx, a, logf)
		case KindCatalogInstall:
			ar = installCatalogDriver(ctx, catClient, a, logf)
		case repair.KindRestartDevice:
			ar = restartOrEnableDevice(ctx, a, "restart", logf)
		case repair.KindEnableDevice:
			ar = restartOrEnableDevice(ctx, a, "enable", logf)
		case repair.KindReinstallDevice:
			ar = reinstallDevice(ctx, a, logf)
		case repair.KindRestartWindows:
			ar = restartWindows(ctx, a, logf)
		default:
			ar = ActionResult{Kind: a.Kind, UpdateID: a.UpdateID, Title: a.Title, OK: false, Message: "unknown action kind"}
		}
		logf("result: ok=%v: %s", ar.OK, ar.Message)
		if ar.RebootRequired {
			res.RebootRequired = true
		}
		if !ar.OK {
			allOK = false
		}
		res.Actions = append(res.Actions, ar)
	}
	res.OK = allOK
	if !allOK {
		res.Error = "one or more actions failed"
	}
	return finish(nil)
}

// jobNeedsRestorePoint reports whether any action in the job modifies driver
// packages (installs). Device restarts, enables and reinstalls leave the
// driver store untouched, so they do not require a restore checkpoint.
func jobNeedsRestorePoint(job Job) bool {
	for _, a := range job.Actions {
		if a.Kind == KindWUInstall || a.Kind == KindCatalogInstall {
			return true
		}
	}
	return false
}

func writeResult(path string, res *Result) {
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		_ = os.Rename(tmp, path)
	}
}

// ensureRestorePoint creates a checkpoint and satisfies the safety check when
// a checkpoint from the last 24 hours already exists (Windows only creates one
// checkpoint per day by default).
func ensureRestorePoint(ctx context.Context, logf func(string, ...any)) (RestorePoint, error) {
	rp := RestorePoint{Attempted: true}
	out, err := runScript(ctx, restorePointScript, nil)
	if err != nil {
		rp.Message = err.Error()
		logf("restore point script: %v", err)
		return rp, fmt.Errorf("%v", err)
	}
	var parsed struct {
		OK             bool    `json:"ok"`
		Created        bool    `json:"created"`
		RecentExists   bool    `json:"recentExists"`
		LatestTime     string  `json:"latestTime"`
		LatestAgeHours float64 `json:"latestAgeHours"`
		Message        string  `json:"message"`
	}
	if err := decodeJSONOutput(out, &parsed); err != nil {
		rp.Message = "could not read the restore point result"
		logf("restore point output: %v (%q)", err, truncate(string(out), 300))
		return rp, fmt.Errorf("could not read the restore point result")
	}
	rp.Created = parsed.Created
	rp.RecentExists = parsed.RecentExists
	rp.LatestTime = parsed.LatestTime
	rp.Message = parsed.Message
	rp.Satisfied = parsed.Created || parsed.RecentExists
	logf("restore point: created=%v recent=%v latest=%q msg=%q", parsed.Created, parsed.RecentExists, parsed.LatestTime, parsed.Message)
	if !rp.Satisfied {
		if rp.Message == "" {
			rp.Message = "no restore point could be created"
		}
		return rp, fmt.Errorf("%s", rp.Message)
	}
	return rp, nil
}

// installWindowsUpdate asks Windows Update Agent to download and install one
// pending driver update.
func installWindowsUpdate(ctx context.Context, a Action, logf func(string, ...any)) ActionResult {
	ar := ActionResult{Kind: a.Kind, UpdateID: a.UpdateID, Title: a.Title}
	args := []string{"-UpdateId", a.UpdateID}
	out, err := runScript(ctx, wuaInstallScript, args)
	if err != nil {
		ar.Message = err.Error()
		return ar
	}
	var parsed struct {
		OK             bool   `json:"ok"`
		Stage          string `json:"stage"`
		ResultCode     int    `json:"resultCode"`
		HResult        string `json:"hresult"`
		RebootRequired bool   `json:"rebootRequired"`
		Message        string `json:"message"`
		UpdateTitle    string `json:"updateTitle"`
	}
	if err := decodeJSONOutput(out, &parsed); err != nil {
		ar.Message = "could not read the Windows Update result"
		ar.Log = truncate(string(out), 600)
		return ar
	}
	if parsed.UpdateTitle != "" && ar.Title == "" {
		ar.Title = parsed.UpdateTitle
	}
	ar.OK = parsed.OK
	ar.RebootRequired = parsed.RebootRequired
	ar.Message = parsed.Message
	if ar.Message == "" {
		if ar.OK {
			ar.Message = "Driver update installed."
		} else {
			ar.Message = fmt.Sprintf("Windows Update install failed (stage %s, result %d, %s)", parsed.Stage, parsed.ResultCode, parsed.HResult)
		}
	}
	logf("windows update: %s", ar.Message)
	return ar
}

// installCatalogDriver downloads a Microsoft Update Catalog CAB, verifies its
// integrity and signatures, checks that its INF covers the device, then adds
// and installs it with pnputil.
func installCatalogDriver(ctx context.Context, client *catalog.Client, a Action, logf func(string, ...any)) ActionResult {
	ar := ActionResult{Kind: a.Kind, UpdateID: a.UpdateID, Title: a.Title}
	if a.UpdateID == "" {
		ar.Message = "missing catalog update ID"
		return ar
	}
	work := filepath.Join(DataDir(), "cache", "downloads", strings.ReplaceAll(a.UpdateID, "-", ""))
	_ = os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o755); err != nil {
		ar.Message = "cannot create work directory: " + err.Error()
		return ar
	}

	// Resolve the download (again) from the catalog. Fall back to the URL the
	// scan already resolved.
	var fileURL, digest, fileName string
	files, err := client.DownloadInfo(ctx, a.UpdateID)
	if err == nil {
		for _, f := range files {
			if f.IsCab() {
				fileURL, digest, fileName = f.URL, f.Digest, f.Name
				break
			}
		}
		if fileURL == "" && len(files) > 0 {
			ar.Message = "the catalog package is not a CAB and cannot be installed automatically"
			return ar
		}
	}
	if fileURL == "" {
		if a.URL == "" || !strings.HasSuffix(strings.ToLower(strings.SplitN(a.URL, "?", 2)[0]), ".cab") {
			msg := "could not resolve the catalog download link"
			if err != nil {
				msg += ": " + err.Error()
			}
			ar.Message = msg
			return ar
		}
		fileURL, digest = a.URL, a.Digest
		fileName = a.FileName
	}
	if fileName == "" {
		fileName = "package.cab"
	}
	cabPath := filepath.Join(work, fileName)
	logf("downloading %s", fileURL)
	n, err := client.Download(ctx, fileURL, digest, cabPath)
	if err != nil {
		ar.Message = "download failed: " + err.Error()
		return ar
	}
	logf("downloaded %d bytes to %s (integrity verified)", n, cabPath)
	ar.Log = fmt.Sprintf("downloaded %d bytes; sha1 verified", n)

	// ---- Extract ---------------------------------------------------------
	extractDir := filepath.Join(work, "extract")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		ar.Message = "cannot create extract directory: " + err.Error()
		return ar
	}
	if out, err := runHidden(ctx, "expand.exe", "-F:*", cabPath, extractDir); err != nil {
		ar.Message = "could not extract the CAB: " + err.Error() + " " + truncate(string(out), 300)
		return ar
	}

	infs, infContents, err := findINFs(extractDir)
	if err != nil {
		ar.Message = err.Error()
		return ar
	}
	if len(infs) == 0 {
		ar.Message = "the CAB does not contain any driver INF files"
		return ar
	}
	logf("found %d INF file(s): %s", len(infs), strings.Join(infs, ", "))
	ar.Log += fmt.Sprintf("; %d INF file(s)", len(infs))

	// ---- Hardware ID check ----------------------------------------------
	if q := strings.TrimSpace(a.HwID); q != "" {
		found := false
		needle := strings.ToLower(q)
		for _, text := range infContents {
			if strings.Contains(strings.ToLower(text), needle) {
				found = true
				break
			}
		}
		if !found {
			ar.Message = fmt.Sprintf("refusing to install: the package INF does not list the device hardware ID %s", q)
			return ar
		}
		logf("INF lists hardware ID %s", q)
	}

	// ---- Signature check -------------------------------------------------
	sigOut, err := runScript(ctx, verifySignaturesScript, []string{"-Directory", extractDir})
	if err != nil {
		ar.Message = "signature check failed to run: " + err.Error()
		return ar
	}
	var sig struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
		Files   []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
			Signer string `json:"signer"`
		} `json:"files"`
	}
	if err := decodeJSONOutput(sigOut, &sig); err != nil {
		ar.Message = "could not read the signature check result"
		return ar
	}
	if !sig.OK {
		ar.Message = "refusing to install: " + sig.Message
		return ar
	}
	signer := ""
	if len(sig.Files) > 0 {
		signer = sig.Files[0].Signer
	}
	logf("signatures valid: %s", signer)
	ar.Log += fmt.Sprintf("; signature valid (%s)", signer)

	// ---- Install with pnputil -------------------------------------------
	// pnputil returns 3010 (ERROR_SUCCESS_REBOOT_REQUIRED) when the package
	// was added successfully but the device only switches to it after a
	// restart. Treat that as success with RebootRequired set.
	installedAny := false
	rebootNeeded := false
	var outBufs []string
	for _, inf := range infs {
		logf("pnputil /add-driver %s /install", inf)
		out, err := pnputil.Run(ctx, "/add-driver", inf, "/install")
		text := strings.TrimSpace(string(out))
		if text != "" {
			outBufs = append(outBufs, text)
		}
		if err == nil {
			installedAny = true
			continue
		}
		switch code := pnputil.ExitCode(err); code {
		case 3010:
			// ERROR_SUCCESS_REBOOT_REQUIRED: package added, device switches
			// to it after a restart.
			installedAny = true
			rebootNeeded = true
			logf("pnputil: package added; Windows reports that a restart is required (exit code 3010)")
			continue
		case 259:
			// ERROR_NO_MORE_ITEMS: the package is already in the driver
			// store and already applied to the device; nothing new to add.
			installedAny = true
			logf("pnputil: package already present and applied (exit code 259)")
			continue
		}
		logf("pnputil error for %s: %v (output: %s)", inf, err, truncate(text, 500))
	}
	if !installedAny {
		ar.Message = "pnputil could not install the driver package: " + truncate(strings.Join(outBufs, " | "), 500)
		ar.Log = strings.TrimSpace(ar.Log + "; " + truncate(strings.Join(outBufs, " | "), 600))
		return ar
	}
	ar.OK = true
	ar.Message = "Driver package installed."
	combined := strings.ToLower(strings.Join(outBufs, " "))
	if rebootNeeded || strings.Contains(combined, "reboot") || strings.Contains(combined, "reiniciar") || strings.Contains(combined, "restart") && strings.Contains(combined, "required") {
		ar.RebootRequired = true
	}
	ar.Log = strings.TrimSpace(ar.Log + "; pnputil: " + truncate(strings.Join(outBufs, " | "), 800))
	logf("pnputil output: %s", truncate(strings.Join(outBufs, " | "), 800))

	// ---- Post-check: is the device working now? --------------------------
	if a.InstanceID != "" {
		dev, derr := queryDevice(ctx, a.InstanceID)
		if derr == nil && dev != nil {
			if dev.ProblemCode > 0 {
				// Windows often resolves "needs restart" (code 14) or a stale
				// failed add (code 31) with a device restart alone.
				logf("device reports problem code %d after install; trying a device restart", dev.ProblemCode)
				if rout, rerr := pnputil.Run(ctx, "/restart-device", a.InstanceID); rerr != nil {
					logf("restart-device failed: %v (%s)", rerr, truncate(string(rout), 300))
				}
				time.Sleep(2 * time.Second)
				if d2, e2 := queryDevice(ctx, a.InstanceID); e2 == nil && d2 != nil {
					dev = d2
				}
			}
			if dev.ProblemCode > 0 {
				ar.RebootRequired = true
				ar.DeviceAfter = fmt.Sprintf("%s — problem code %d (%s)", dev.Status, dev.ProblemCode, codeName(dev.ProblemCode))
				ar.Message = fmt.Sprintf("Driver package installed, but the device still reports problem code %d. A restart is required to finish.", dev.ProblemCode)
			} else {
				ar.RebootRequired = false
				ar.DeviceAfter = fmt.Sprintf("%s (driver %s)", dev.Status, dev.DriverName)
				ar.Message = "Driver installed and the device is working."
			}
		}
	}
	return ar
}

func codeName(code int) string {
	short, _ := problemShort(code)
	if short == "" {
		return "error"
	}
	return short
}

// problemShort mirrors scan.ProblemForCode for the few codes the apply
// result quotes in its message (kept local to avoid an import cycle).
func problemShort(code int) (string, string) {
	switch code {
	case 14, 45:
		return "restart required", ""
	case 31:
		return "driver cannot load", ""
	case 28:
		return "no driver", ""
	case 10:
		return "device cannot start", ""
	case 43:
		return "device stopped", ""
	}
	return "error", ""
}

// queryDevice reads one device's current status with pnputil.
func queryDevice(ctx context.Context, instanceID string) (*pnputil.DeviceRow, error) {
	out, err := pnputil.Run(ctx, "/enum-devices", "/instanceid", instanceID, "/format", "csv")
	if err != nil {
		return nil, err
	}
	rows, err := pnputil.ParseDevices(out)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if strings.EqualFold(rows[i].InstanceID, instanceID) {
			return &rows[i], nil
		}
	}
	return nil, nil
}

// findINFs walks dir for .inf files and returns their paths plus decoded text.
func findINFs(dir string) ([]string, []string, error) {
	var paths, contents []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".inf") {
			b, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil
			}
			paths = append(paths, path)
			contents = append(contents, decodeText(b))
		}
		return nil
	})
	return paths, contents, err
}

// decodeText turns an INF file into a searchable string. INF files may be
// UTF-16 LE with a BOM, UTF-8 with a BOM, or ANSI.
func decodeText(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
		}
		return string(utf16.Decode(u))
	}
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		b = b[3:]
	}
	return string(b)
}

// runScript writes a PowerShell script to a temp file and runs it with args.
func runScript(ctx context.Context, script string, args []string) ([]byte, error) {
	tmp, err := os.CreateTemp("", "windows-drivers-*.ps1")
	if err != nil {
		return nil, err
	}
	path := tmp.Name()
	if _, err := tmp.WriteString(script); err != nil {
		tmp.Close()
		os.Remove(path)
		return nil, err
	}
	tmp.Close()
	defer os.Remove(path)
	argv := append([]string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", path}, args...)
	return runHidden(ctx, "powershell.exe", argv...)
}

func runHidden(ctx context.Context, exe string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	prepareCmd(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return stdout.Bytes(), fmt.Errorf("%v: %s", err, truncate(msg, 400))
	}
	return stdout.Bytes(), nil
}

func decodeJSONOutput(out []byte, v any) error {
	out = bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})
	if i := bytes.IndexByte(out, '{'); i > 0 {
		out = out[i:]
	}
	if j := bytes.LastIndexByte(out, '}'); j >= 0 && j+1 < len(out) {
		out = out[:j+1]
	}
	return json.Unmarshal(out, v)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ActionFromDevice builds a job action for a device's available update.
func ActionFromDevice(d *model.Device) (Action, error) {
	if d.Update == nil {
		return Action{}, errors.New("the device has no available update")
	}
	a := Action{
		UpdateID:   d.Update.UpdateID,
		Title:      d.Update.Title,
		Version:    d.Update.Version,
		Date:       d.Update.Date,
		InstanceID: d.InstanceID,
		HwID:       d.CatalogQuery,
		URL:        d.Update.URL,
		Digest:     d.Update.Digest,
		FileName:   d.Update.FileName,
	}
	if d.Synthetic {
		a.InstanceID = ""
	}
	switch d.Update.Source {
	case model.SourceWindowsUpdate:
		a.Kind = KindWUInstall
	case model.SourceCatalog:
		a.Kind = KindCatalogInstall
		if !d.Update.Installable {
			return a, errors.New("this catalog update cannot be installed automatically")
		}
	default:
		return a, fmt.Errorf("unknown update source %q", d.Update.Source)
	}
	return a, nil
}
