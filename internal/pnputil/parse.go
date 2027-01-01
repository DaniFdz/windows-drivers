// Package pnputil parses the CSV output of Windows' pnputil.exe and runs it.
package pnputil

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/vercmp"
)

// DeviceRow is one row of `pnputil /enum-devices /connected /format csv`.
type DeviceRow struct {
	InstanceID     string
	Description    string
	ClassName      string
	ClassGUID      string
	Manufacturer   string
	Status         string
	ProblemCode    int
	ProblemStatus  int
	DriverName     string
	ExtensionNames string
}

// PackageRow is one row of `pnputil /enum-drivers /format csv`.
type PackageRow struct {
	DriverName   string
	OriginalName string
	Provider     string
	ClassName    string
	ClassGUID    string
	Version      string // version part, without the date
	Date         string // YYYY-MM-DD
	Signer       string
	Attributes   string
}

func stripBOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}

func readCSV(data []byte) ([]string, [][]string, error) {
	data = stripBOM(data)
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = false
	rows, err := r.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, errors.New("empty CSV output")
	}
	return rows[0], rows[1:], nil
}

func colIndex(header []string, names ...string) int {
	for i, h := range header {
		h = strings.TrimSpace(strings.TrimPrefix(h, "\uFEFF"))
		for _, n := range names {
			if strings.EqualFold(h, n) {
				return i
			}
		}
	}
	return -1
}

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

// ParseDevices parses `pnputil /enum-devices /connected /format csv`.
func ParseDevices(data []byte) ([]DeviceRow, error) {
	header, rows, err := readCSV(data)
	if err != nil {
		return nil, err
	}
	iID := colIndex(header, "InstanceId", "Instance ID")
	iDesc := colIndex(header, "DeviceDescription", "Device Description")
	iClass := colIndex(header, "ClassName", "Class Name")
	iGUID := colIndex(header, "ClassGuid", "Class GUID")
	iMan := colIndex(header, "ManufacturerName", "Manufacturer Name")
	iStatus := colIndex(header, "Status")
	iProb := colIndex(header, "ProblemCode", "Problem Code")
	iProbStatus := colIndex(header, "ProblemStatus", "Problem Status")
	iDriver := colIndex(header, "DriverName", "Driver Name")
	iExt := colIndex(header, "ExtensionDriverNames", "Extension Driver Names")
	if iID < 0 || iDesc < 0 {
		return nil, fmt.Errorf("pnputil device CSV: unexpected header %q", strings.Join(header, ","))
	}
	out := make([]DeviceRow, 0, len(rows))
	for _, r := range rows {
		id := cell(r, iID)
		if id == "" {
			continue
		}
		d := DeviceRow{
			InstanceID:     id,
			Description:    cell(r, iDesc),
			ClassName:      cell(r, iClass),
			ClassGUID:      cell(r, iGUID),
			Manufacturer:   cell(r, iMan),
			Status:         cell(r, iStatus),
			DriverName:     cell(r, iDriver),
			ExtensionNames: cell(r, iExt),
		}
		if n, err := strconv.Atoi(cell(r, iProb)); err == nil {
			d.ProblemCode = n
		}
		if n, err := strconv.Atoi(cell(r, iProbStatus)); err == nil {
			d.ProblemStatus = n
		}
		out = append(out, d)
	}
	return out, nil
}

// ParsePackages parses `pnputil /enum-drivers /format csv`. The DriverVersion
// column is "<M/D/YYYY> <version>"; pnputil emits the date US-formatted.
func ParsePackages(data []byte) ([]PackageRow, error) {
	header, rows, err := readCSV(data)
	if err != nil {
		return nil, err
	}
	iName := colIndex(header, "DriverName", "Driver Name")
	iOrig := colIndex(header, "OriginalName", "Original Name")
	iProv := colIndex(header, "ProviderName", "Provider Name")
	iClass := colIndex(header, "ClassName", "Class Name")
	iGUID := colIndex(header, "ClassGuid", "Class GUID")
	iVer := colIndex(header, "DriverVersion", "Driver Version")
	iSigner := colIndex(header, "SignerName", "Signer Name")
	iAttr := colIndex(header, "CatalogAttributes", "Catalog Attributes")
	if iName < 0 || iVer < 0 {
		return nil, fmt.Errorf("pnputil driver CSV: unexpected header %q", strings.Join(header, ","))
	}
	out := make([]PackageRow, 0, len(rows))
	for _, r := range rows {
		name := cell(r, iName)
		if name == "" {
			continue
		}
		date, ver := SplitDriverVersionDate(cell(r, iVer))
		out = append(out, PackageRow{
			DriverName:   name,
			OriginalName: cell(r, iOrig),
			Provider:     cell(r, iProv),
			ClassName:    cell(r, iClass),
			ClassGUID:    cell(r, iGUID),
			Version:      ver,
			Date:         date,
			Signer:       cell(r, iSigner),
			Attributes:   cell(r, iAttr),
		})
	}
	return out, nil
}

// SplitDriverVersionDate splits "08/21/2025 25.30.0.1" into "2025-08-21" and
// "25.30.0.1". It tolerates ISO dates and missing dates.
func SplitDriverVersionDate(s string) (date, version string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	parts := strings.Fields(s)
	if len(parts) >= 2 {
		if _, ok := vercmp.ParseDate(parts[0]); ok {
			return vercmp.FormatDate(parts[0]), strings.Join(parts[1:], " ")
		}
	}
	if len(parts) == 1 {
		if _, ok := vercmp.ParseDate(parts[0]); ok {
			return vercmp.FormatDate(parts[0]), ""
		}
	}
	return "", s
}

// PackagesToModel converts parsed rows to the report type.
func PackagesToModel(rows []PackageRow) []model.DriverPackage {
	out := make([]model.DriverPackage, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.DriverPackage{
			DriverName:   r.DriverName,
			OriginalName: r.OriginalName,
			Provider:     r.Provider,
			ClassName:    r.ClassName,
			ClassGUID:    r.ClassGUID,
			Version:      r.Version,
			Date:         r.Date,
			Signer:       r.Signer,
			Attributes:   r.Attributes,
			InStore:      true,
		})
	}
	return out
}

// Run executes pnputil with the given arguments (Windows only in practice).
// Its output is normalized from the console code page (usually CP850) to
// UTF-8. A non-zero exit is returned as an error wrapping *exec.ExitError so
// callers can inspect the code (3010 means "success, reboot required").
func Run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "pnputil.exe", args...)
	prepareCmd(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(decodeConsole(stderr.Bytes()))
		if msg == "" {
			msg = strings.TrimSpace(decodeConsole(stdout.Bytes()))
		}
		return []byte(decodeConsole(stdout.Bytes())), fmt.Errorf("pnputil %s: %w: %s", strings.Join(args, " "), err, msg)
	}
	return []byte(decodeConsole(stdout.Bytes())), nil
}

// ExitCode returns the exit code carried by an error from Run, or -1.
func ExitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

// EnumerateDevices runs pnputil and parses connected devices.
func EnumerateDevices(ctx context.Context) ([]DeviceRow, error) {
	out, err := Run(ctx, "/enum-devices", "/connected", "/format", "csv")
	if err != nil {
		return nil, err
	}
	return ParseDevices(out)
}

// EnumeratePackages runs pnputil and parses the driver store.
func EnumeratePackages(ctx context.Context) ([]PackageRow, error) {
	out, err := Run(ctx, "/enum-drivers", "/format", "csv")
	if err != nil {
		return nil, err
	}
	return ParsePackages(out)
}
