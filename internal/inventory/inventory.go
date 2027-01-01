// Package inventory reads the machine summary, installed signed drivers and
// pending Windows Update driver updates with one PowerShell call.
package inventory

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/DaniFdz/windows-drivers/internal/model"
)

//go:embed inventory.ps1
var script string

type MemoryModule struct {
	Capacity     uint64 `json:"Capacity"`
	Speed        int    `json:"Speed"`
	Manufacturer string `json:"Manufacturer"`
	PartNumber   string `json:"PartNumber"`
	Slot         string `json:"Slot"`
	Type         int    `json:"Type"`
}

type SignedDriver struct {
	DeviceName    string `json:"DeviceName"`
	DeviceClass   string `json:"DeviceClass"`
	DeviceID      string `json:"DeviceID"`
	DriverVersion string `json:"DriverVersion"`
	DriverDate    string `json:"DriverDate"`
	Provider      string `json:"Provider"`
	InfName       string `json:"InfName"`
	IsSigned      bool   `json:"IsSigned"`
	Signer        string `json:"Signer"`
}

type WUUpdate struct {
	UpdateID           string `json:"UpdateID"`
	Title              string `json:"Title"`
	DriverClass        string `json:"DriverClass"`
	DriverManufacturer string `json:"DriverManufacturer"`
	DriverModel        string `json:"DriverModel"`
	DriverProvider     string `json:"DriverProvider"`
	DriverVerDate      string `json:"DriverVerDate"`
	DriverHardwareID   string `json:"DriverHardwareID"`
	MaxDownloadSize    int64  `json:"MaxDownloadSize"`
	MinDownloadSize    int64  `json:"MinDownloadSize"`
	IsDownloaded       bool   `json:"IsDownloaded"`
	RebootRequired     bool   `json:"RebootRequired"`
	Description        string `json:"Description"`
}

type WUResult struct {
	Count      int        `json:"Count"`
	ResultCode int        `json:"ResultCode"`
	Updates    []WUUpdate `json:"Updates"`
	Error      string     `json:"Error"`
}

type Data struct {
	Os struct {
		Caption        string `json:"Caption"`
		Version        string `json:"Version"`
		Build          string `json:"Build"`
		Arch           string `json:"Arch"`
		DisplayVersion string `json:"DisplayVersion"`
		ProductName    string `json:"ProductName"`
		UBR            int    `json:"UBR"`
	} `json:"Os"`
	Computer struct {
		Name                string `json:"Name"`
		Manufacturer        string `json:"Manufacturer"`
		Model               string `json:"Model"`
		TotalPhysicalMemory uint64 `json:"TotalPhysicalMemory"`
	} `json:"Computer"`
	Cpu struct {
		Name         string `json:"Name"`
		Manufacturer string `json:"Manufacturer"`
		Cores        int    `json:"Cores"`
		Logical      int    `json:"Logical"`
	} `json:"Cpu"`
	Board struct {
		Manufacturer string `json:"Manufacturer"`
		Product      string `json:"Product"`
		Version      string `json:"Version"`
	} `json:"Board"`
	Bios struct {
		Manufacturer string `json:"Manufacturer"`
		Version      string `json:"Version"`
		ReleaseDate  string `json:"ReleaseDate"`
	} `json:"Bios"`
	Memory []MemoryModule `json:"Memory"`
	Gpus   []struct {
		Name          string `json:"Name"`
		DriverVersion string `json:"DriverVersion"`
		DriverDate    string `json:"DriverDate"`
		PnpId         string `json:"PnpId"`
		Vendor        string `json:"Vendor"`
		Ram           uint64 `json:"Ram"`
	} `json:"Gpus"`
	Disks []struct {
		Model     string `json:"Model"`
		Size      uint64 `json:"Size"`
		Interface string `json:"Interface"`
		Media     string `json:"Media"`
		PnpId     string `json:"PnpId"`
	} `json:"Disks"`
	SignedDrivers []SignedDriver `json:"SignedDrivers"`
	WU            WUResult       `json:"WU"`
}

// memoryTypeName maps SMBIOS memory type codes.
func memoryTypeName(t int) string {
	switch t {
	case 20:
		return "DDR"
	case 21:
		return "DDR2"
	case 22:
		return "DDR2 FB-DIMM"
	case 24:
		return "DDR3"
	case 26:
		return "DDR4"
	case 27:
		return "LPDDR"
	case 28:
		return "LPDDR2"
	case 29:
		return "LPDDR3"
	case 30:
		return "LPDDR4"
	case 34:
		return "DDR5"
	case 35:
		return "LPDDR5"
	case 36:
		return "LPDDR5X"
	default:
		return ""
	}
}

// MemorySummary renders e.g. "64 GB DDR4-3000 (4 × 16 GB)".
func MemorySummary(mods []MemoryModule, totalBytes uint64) string {
	if len(mods) == 0 && totalBytes == 0 {
		return ""
	}
	gb := func(b uint64) string {
		return fmt.Sprintf("%.0f GB", float64(b)/(1<<30))
	}
	var typ string
	var speed int
	for _, m := range mods {
		if typ == "" {
			typ = memoryTypeName(m.Type)
		}
		if speed == 0 {
			speed = m.Speed
		}
		if typ != "" && speed != 0 {
			break
		}
	}
	head := ""
	if totalBytes > 0 {
		head = gb(totalBytes)
	}
	scheme := typ
	if speed > 0 {
		if scheme != "" {
			scheme += "-"
		}
		scheme += fmt.Sprintf("%d", speed)
	}
	if scheme != "" {
		if head != "" {
			head += " " + scheme
		} else {
			head = scheme
		}
	}
	if len(mods) > 0 {
		return fmt.Sprintf("%s (%d × %s)", head, len(mods), gb(mods[0].Capacity))
	}
	return head
}

// Run executes the inventory script on Windows and decodes its JSON.
func Run(ctx context.Context) (*Data, error) {
	tmp, err := os.CreateTemp("", "windows-drivers-inv-*.ps1")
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

	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", path)
	prepareCmd(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("inventory timed out")
		}
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 400 {
			msg = msg[:400] + "…"
		}
		return nil, fmt.Errorf("inventory failed: %v: %s", err, msg)
	}
	d, err := Parse(stdout.Bytes())
	if err != nil {
		return nil, fmt.Errorf("inventory returned invalid JSON: %w", err)
	}
	return d, nil
}

// Parse decodes the JSON document printed by inventory.ps1. It tolerates a
// UTF-8 BOM and leading noise before the opening brace.
func Parse(out []byte) (*Data, error) {
	out = bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})
	if i := bytes.IndexByte(out, '{'); i > 0 {
		out = out[i:]
	}
	if j := bytes.LastIndexByte(out, '}'); j >= 0 && j+1 < len(out) {
		out = out[:j+1]
	}
	var d Data
	if err := json.Unmarshal(out, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// ToModel converts the inventory into the report's OS and Machine sections.
func (d *Data) ToModel() (model.OSInfo, model.Machine) {
	os := model.OSInfo{
		Caption:        strings.TrimSpace(d.Os.Caption),
		Version:        d.Os.Version,
		Build:          d.Os.Build,
		DisplayVersion: strings.TrimSpace(d.Os.DisplayVersion),
		Arch:           d.Os.Arch,
		UBR:            d.Os.UBR,
	}
	m := model.Machine{
		ComputerName:      d.Computer.Name,
		Manufacturer:      strings.TrimSpace(d.Computer.Manufacturer),
		Model:             strings.TrimSpace(d.Computer.Model),
		CPUName:           strings.TrimSpace(d.Cpu.Name),
		Cores:             d.Cpu.Cores,
		LogicalCPUs:       d.Cpu.Logical,
		RAMBytes:          d.Computer.TotalPhysicalMemory,
		MemorySummary:     MemorySummary(d.Memory, d.Computer.TotalPhysicalMemory),
		BoardManufacturer: strings.TrimSpace(d.Board.Manufacturer),
		BoardProduct:      strings.TrimSpace(d.Board.Product),
		BIOSVersion:       strings.TrimSpace(d.Bios.Version),
		BIOSDate:          d.Bios.ReleaseDate,
	}
	for _, g := range d.Gpus {
		m.GPUs = append(m.GPUs, model.GPUInfo{
			Name:          strings.TrimSpace(g.Name),
			DriverVersion: g.DriverVersion,
			DriverDate:    g.DriverDate,
			PNPDeviceID:   g.PnpId,
			Vendor:        strings.TrimSpace(g.Vendor),
			VRAMBytes:     g.Ram,
		})
	}
	for _, dk := range d.Disks {
		m.Disks = append(m.Disks, model.DiskInfo{
			Model:       strings.TrimSpace(dk.Model),
			SizeBytes:   dk.Size,
			Interface:   dk.Interface,
			MediaType:   dk.Media,
			PNPDeviceID: dk.PnpId,
		})
	}
	return os, m
}

// RunWithTimeout runs the inventory with a default timeout.
func RunWithTimeout(parent context.Context, d time.Duration) (*Data, error) {
	ctx, cancel := context.WithTimeout(parent, d)
	defer cancel()
	return Run(ctx)
}

// ScriptPath returns the temp pattern used for the script, for tests.
func ScriptPath() string { return filepath.Join(os.TempDir(), "windows-drivers-inv-*.ps1") }
