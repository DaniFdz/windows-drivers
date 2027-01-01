package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/DaniFdz/windows-drivers/internal/catalog"
	"github.com/DaniFdz/windows-drivers/internal/inventory"
	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/pnputil"
	"github.com/DaniFdz/windows-drivers/internal/testutil"
)

// ---- fake Microsoft Update Catalog server ------------------------------------

type fakeCatalog struct {
	t       *testing.T
	mu      sync.Mutex
	rows    map[string][]testutil.CatalogRow
	queries []string
	fail    bool
	server  *httptest.Server
}

func newFakeCatalog(t *testing.T, rows map[string][]testutil.CatalogRow) *fakeCatalog {
	t.Helper()
	f := &fakeCatalog{t: t, rows: map[string][]testutil.CatalogRow{}}
	for k, v := range rows {
		f.rows[strings.ToLower(k)] = v
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/Search.aspx", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		f.mu.Lock()
		f.queries = append(f.queries, q)
		fail := f.fail
		rows := f.rows[strings.ToLower(q)]
		f.mu.Unlock()
		if fail {
			http.Error(w, "catalog unavailable", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, testutil.CatalogSearchHTML(rows))
	})
	mux.HandleFunc("/DownloadDialog.aspx", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		id := "00000000-0000-4000-8000-000000000000"
		var arr []struct {
			UpdateID string `json:"updateID"`
		}
		if json.Unmarshal([]byte(r.PostForm.Get("updateIDs")), &arr) == nil && len(arr) > 0 {
			id = arr[0].UpdateID
		}
		fmt.Fprint(w, testutil.DownloadDialogHTML(testutil.DownloadFile{
			URL:    "http://" + r.Host + "/files/" + id + ".cab",
			Digest: "AAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		}))
	})
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeCatalog) baseURL() string { return f.server.URL }

func (f *fakeCatalog) queried(query string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, q := range f.queries {
		if strings.EqualFold(q, query) {
			return true
		}
	}
	return false
}

func (f *fakeCatalog) querySet() map[string]bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := map[string]bool{}
	for _, q := range f.queries {
		m[strings.ToLower(q)] = true
	}
	return m
}

// ---- stub sources ------------------------------------------------------------

// stubSources swaps the scanner's Windows data sources for synthetic ones for
// the duration of the test and points the catalog client at the fake server.
func stubSources(t *testing.T, inv *inventory.Data, invErr error, devCSV, drvCSV string, devErr, drvErr error, baseURL string) {
	t.Helper()
	oldInv, oldDev, oldPkg, oldBase := readInventory, enumerateDevices, enumeratePackages, catalog.DefaultBaseURL
	t.Cleanup(func() {
		readInventory, enumerateDevices, enumeratePackages, catalog.DefaultBaseURL = oldInv, oldDev, oldPkg, oldBase
	})
	readInventory = func(ctx context.Context) (*inventory.Data, error) { return inv, invErr }

	var devRows []pnputil.DeviceRow
	if devErr == nil {
		var err error
		devRows, err = pnputil.ParseDevices([]byte(devCSV))
		if err != nil {
			t.Fatalf("invalid devices fixture: %v", err)
		}
	}
	var pkgRows []pnputil.PackageRow
	if drvErr == nil {
		var err error
		pkgRows, err = pnputil.ParsePackages([]byte(drvCSV))
		if err != nil {
			t.Fatalf("invalid packages fixture: %v", err)
		}
	}
	enumerateDevices = func(ctx context.Context) ([]pnputil.DeviceRow, error) {
		return devRows, devErr
	}
	enumeratePackages = func(ctx context.Context) ([]pnputil.PackageRow, error) {
		return pkgRows, drvErr
	}
	if baseURL != "" {
		catalog.DefaultBaseURL = baseURL
	}
}

// ---- synthetic building blocks -----------------------------------------------

const (
	guidDisplay = "{4d36e968-e325-11ce-bfc1-08002be10318}"
	guidNet     = "{4d36e972-e325-11ce-bfc1-08002be10318}"
	guidMedia   = "{4d36e96c-e325-11ce-bfc1-08002be10318}"
	guidSystem  = "{4d36e97d-e325-11ce-bfc1-08002be10318}"
	guidBT      = "{e0cbf06c-cd8b-4647-bb8a-263b43f0f974}"
	guidPorts   = "{4d36e978-e325-11ce-bfc1-08002be10318}"
	guidCamera  = "{ca3d4e2c-6a1b-4f3e-9a2b-1c2d3e4f5a6b}"
	guidUSB     = "{36fc9e60-c465-11cf-8056-444553540000}"
	guidHID     = "{745a17a0-74d3-11d0-b6fe-00a0c90f57da}"
	guidDisk    = "{4d36e967-e325-11ce-bfc1-08002be10318}"
	guidAudEnd  = "{c166523c-fe0c-4a94-a586-f1a80cfbbf3e}"

	whcp = "Microsoft Windows Hardware Compatibility Publisher"
	msft = "Microsoft Windows"
)

func devRow(instance, desc, class, guid, manufacturer, status, problem, problemStatus, driver string) []string {
	return []string{instance, desc, class, guid, manufacturer, status, problem, problemStatus, driver, ""}
}

func pkgRow(name, orig, provider, class, versionDate, signer string) []string {
	return []string{name, orig, provider, class, versionDate, signer}
}

func signed(instance, name, class, version, date, provider, inf, signer string) inventory.SignedDriver {
	return inventory.SignedDriver{
		DeviceName: name, DeviceClass: strings.ToUpper(class), DeviceID: instance,
		DriverVersion: version, DriverDate: date, Provider: provider, InfName: inf,
		IsSigned: true, Signer: signer,
	}
}

func baseInventory(caption, version, build, display, arch string) *inventory.Data {
	inv := &inventory.Data{}
	inv.Os.Caption = caption
	inv.Os.Version = version
	inv.Os.Build = build
	inv.Os.DisplayVersion = display
	inv.Os.Arch = arch
	inv.Os.UBR = 1000
	inv.Computer.Name = "DEMO-PC"
	inv.Computer.Manufacturer = "Contoso"
	inv.Computer.Model = "Demo Workstation"
	inv.Computer.TotalPhysicalMemory = 32 << 30
	inv.Cpu.Name = "Demo CPU"
	inv.Cpu.Cores = 8
	inv.Cpu.Logical = 16
	inv.Board.Manufacturer = "Contoso"
	inv.Board.Product = "Demo Board"
	inv.Bios.Version = "1.20"
	inv.Bios.ReleaseDate = "2025-03-11"
	inv.Memory = []inventory.MemoryModule{
		{Capacity: 16 << 30, Speed: 4800, Type: 34},
		{Capacity: 16 << 30, Speed: 4800, Type: 34},
	}
	return inv
}

func findDevice(t *testing.T, rep *model.Report, name string) *model.Device {
	t.Helper()
	for i := range rep.Devices {
		if rep.Devices[i].Name == name {
			return &rep.Devices[i]
		}
	}
	t.Fatalf("device %q not found in report (%d devices)", name, len(rep.Devices))
	return nil
}

func hasNote(rep *model.Report, substr string) bool {
	for _, n := range rep.Notes {
		if strings.Contains(n, substr) {
			return true
		}
	}
	return false
}

// ---- scenario 1: Windows 11 24H2 "gamer" ---------------------------------------

func TestPipelineWin11GamerZoo(t *testing.T) {
	inv := baseInventory("Microsoft Windows 11 Pro", "10.0.26100", "26100", "24H2", "64 bits")

	const (
		instGPU     = `PCI\VEN_1002&DEV_747E&SUBSYS_12341002&REV_C8\4&1A2B3C4D&0&0008`
		instNIC     = `PCI\VEN_8086&DEV_15F3&SUBSYS_12348086&REV_03\4&2B3C4D5E&0&00E0`
		instWifi    = `USB\VID_1234&PID_5678&MI_00\7&11223344&0&0000`
		instWebcam  = `USB\VID_2222&PID_3333&MI_00\7&55667788&0&0000`
		instCOM     = `ACPI\PNP0501\0`
		instSensor  = `USB\VID_3333&PID_4444\5&66778899&0&1`
		instNV      = `PCI\VEN_10DE&DEV_2504&SUBSYS_123410DE&REV_A1\4&3C4D5E6F&0&0019`
		instMSNIC   = `PCI\VEN_8086&DEV_1250&SUBSYS_12348086&REV_03\4&4D5E6F70&0&0099`
		instChipset = `PCI\VEN_1022&DEV_148A&SUBSYS_12341022&REV_00\4&5D6E7F80&0&0039`
		instBT      = `USB\VID_0BDA&PID_8771\5&778899AA&0&3`
		instAudio   = `HDAUDIO\FUNC_01&VEN_10EC&DEV_0B00&SUBSYS_12341043&REV_1000\5&8899AABB&0&0001`
		instAudEnd  = `SWD\MMDEVAPI\{0.0.0.00000000}.{11111111-2222-3333-4444-555555555555}`
		instACPI    = `ACPI\PNP0C02\0`
		instBLE     = `BTHLEDEVICE\{00001812-0000-1000-8000-00805F9B34FB}_DEV_VID&001234_PID&5678\9&1&0&0029`
		instHID     = `HID\VID_5678&PID_1234&MI_00\8&11223344&0&0000`
		instBus     = `ROOT\COMPOSITEBUS\0000`
	)

	devices := testutil.DevicesCSV(
		devRow(instGPU, "Radeon RX 7800 XT", "Display", guidDisplay, "Advanced Micro Devices, Inc.", "Started", "", "", "oem21.inf"),
		devRow(instNIC, "Intel(R) Ethernet Controller I225-V", "Net", guidNet, "Intel", "Started", "", "", "oem14.inf"),
		devRow(instWifi, "Qualcomm FastConnect 6900 Wi-Fi", "Net", guidNet, "Qualcomm", "Problem", "31", "0xC0000001", "oem12.inf"),
		devRow(instWebcam, "USB Video Device", "Camera", guidCamera, "Generic", "Problem", "28", "0xC0000490", ""),
		devRow(instCOM, "Communications Port (COM1)", "Ports", guidPorts, "(Standard port types)", "Disabled", "", "", "msports.inf"),
		devRow(instSensor, "Demo Lab Sensor", "USB", guidUSB, "Fabrikam Labs", "Problem", "52", "0xC0000428", "oem77.inf"),
		devRow(instNV, "NVIDIA GeForce RTX 3060", "Display", guidDisplay, "NVIDIA", "Started", "", "", "oem32.inf"),
		devRow(instMSNIC, "Intel(R) PRO/1000 MT Desktop Adapter", "Net", guidNet, "Microsoft", "Started", "", "", "e1i65x64.inf"),
		devRow(instChipset, "AMD PCI", "System", guidSystem, "Advanced Micro Devices", "Started", "", "", "oem53.inf"),
		devRow(instBT, "Realtek Bluetooth Adapter", "Bluetooth", guidBT, "Realtek", "Started", "", "", "oem47.inf"),
		devRow(instAudio, "Realtek High Definition Audio", "MEDIA", guidMedia, "Realtek", "Started", "", "", "oem41.inf"),
		// Hidden system / software nodes:
		devRow(instAudEnd, "Speakers (Realtek High Definition Audio)", "AudioEndpoint", guidAudEnd, "Microsoft", "Started", "", "", ""),
		devRow(instACPI, "Motherboard resources", "System", guidSystem, "Microsoft", "Started", "", "", "machine.inf"),
		devRow(instBLE, "Bluetooth LE HID", "Bluetooth", guidBT, "Microsoft", "Started", "", "", "hidbthle.inf"),
		devRow(instHID, "HID Keyboard Device", "HIDClass", guidHID, "Microsoft", "Started", "", "", "input.inf"),
		devRow(instBus, "Composite Bus Enumerator", "System", guidSystem, "Microsoft", "Started", "", "", "compositebus.inf"),
	)
	packages := testutil.PackagesCSV(
		pkgRow("oem21.inf", "amduw23g.inf", "Advanced Micro Devices, Inc.", "Display", "12/6/2023 31.0.24033.1003", whcp),
		pkgRow("oem14.inf", "e2f68.inf", "Intel", "Net", "5/10/2023 2.1.3.2", whcp),
		pkgRow("oem12.inf", "qcwlan.inf", "Qualcomm", "Net", "1/1/2022 1.0.0.1", whcp),
		pkgRow("oem77.inf", "demosensor.inf", "Fabrikam Labs", "USB", "3/3/2023 3.1.4.0", whcp),
		pkgRow("oem32.inf", "nv_dispi.inf", "NVIDIA", "Display", "1/20/2025 32.0.15.6094", whcp),
		pkgRow("oem53.inf", "amdpcidev.inf", "Advanced Micro Devices", "System", "9/9/2025 1.0.0.90", whcp),
		pkgRow("oem47.inf", "rtkbtfilter.inf", "Realtek Semiconductor Corp.", "Bluetooth", "6/11/2024 1.8.1030.3010", whcp),
		pkgRow("oem41.inf", "hdaudio.inf", "Realtek Semiconductor Corp.", "MEDIA", "3/12/2024 6.0.9600.1", whcp),
	)
	inv.SignedDrivers = []inventory.SignedDriver{
		signed(instGPU, "Radeon RX 7800 XT", "Display", "31.0.24033.1003", "2023-12-06", "Advanced Micro Devices, Inc.", "oem21.inf", whcp),
		signed(instNIC, "Intel(R) Ethernet Controller I225-V", "Net", "2.1.3.2", "2023-05-10", "Intel", "oem14.inf", whcp),
		signed(instWifi, "Qualcomm FastConnect 6900 Wi-Fi", "Net", "1.0.0.1", "2022-01-01", "Qualcomm", "oem12.inf", whcp),
		signed(instCOM, "Communications Port (COM1)", "Ports", "10.0.26100.1", "2006-06-21", "Microsoft", "msports.inf", msft),
		signed(instSensor, "Demo Lab Sensor", "USB", "3.1.4.0", "2023-03-03", "Fabrikam Labs", "oem77.inf", whcp),
		signed(instNV, "NVIDIA GeForce RTX 3060", "Display", "32.0.15.6094", "2025-01-20", "NVIDIA", "oem32.inf", whcp),
		signed(instMSNIC, "Intel(R) PRO/1000 MT Desktop Adapter", "Net", "10.0.26100.1", "2006-06-21", "Microsoft", "e1i65x64.inf", msft),
		signed(instChipset, "AMD PCI", "System", "1.0.0.90", "2025-09-09", "Advanced Micro Devices", "oem53.inf", whcp),
		signed(instBT, "Realtek Bluetooth Adapter", "Bluetooth", "1.8.1030.3010", "2024-06-11", "Realtek Semiconductor Corp.", "oem47.inf", whcp),
		signed(instAudio, "Realtek High Definition Audio", "MEDIA", "6.0.9600.1", "2024-03-12", "Realtek Semiconductor Corp.", "oem41.inf", whcp),
		signed(instACPI, "Motherboard resources", "System", "10.0.26100.1", "2006-06-21", "Microsoft", "machine.inf", msft),
		signed(instBLE, "Bluetooth LE HID", "Bluetooth", "10.0.26100.1", "2006-06-21", "Microsoft", "hidbthle.inf", msft),
		signed(instHID, "HID Keyboard Device", "HIDClass", "10.0.26100.1", "2006-06-21", "Microsoft", "input.inf", msft),
		signed(instBus, "Composite Bus Enumerator", "System", "10.0.26100.1", "2006-06-21", "Microsoft", "compositebus.inf", msft),
	}
	inv.WU = inventory.WUResult{Count: 2, ResultCode: 2, Updates: []inventory.WUUpdate{
		{
			UpdateID: "aaaa1111-1111-4111-8111-111111111111", Title: "Intel - Net - 2.1.4.0",
			DriverClass: "Net", DriverModel: "Intel(R) Ethernet Controller I225-V", DriverProvider: "Intel",
			DriverVerDate: "2024-07-18", DriverHardwareID: `pci\ven_8086&dev_15f3&subsys_12348086&rev_03`,
			MaxDownloadSize: 3145728, Description: "Intel net driver",
		},
		{
			UpdateID: "bbbb2222-2222-4222-8222-222222222222", Title: "Contoso - Bluetooth - 9.9.9.9",
			DriverClass: "OtherHardware", DriverModel: "Contoso Bluetooth Radio", DriverProvider: "Contoso",
			DriverVerDate: "2025-05-05", DriverHardwareID: `usb\vid_aaaa&pid_bbbb&mi_00`,
			MaxDownloadSize: 500000, Description: "Contoso Bluetooth driver",
		},
	}}

	fake := newFakeCatalog(t, map[string][]testutil.CatalogRow{
		`PCI\VEN_1002&DEV_747E`: {
			{GUID: "e1e1e1e1-1111-4111-8111-111111111111", Title: "Advanced Micro Devices, Inc. Display Driver Update (32.0.24027.1012)",
				Version: "32.0.24027.1012", Date: "4/25/2024",
				Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers", Class: "Drivers (Video)"},
			{GUID: "e1e1e1e1-2222-4222-8222-222222222222", Title: "Advanced Micro Devices, Inc. Display Driver Update (31.0.24033.1003)",
				Version: "31.0.24033.1003", Date: "12/6/2023",
				Products: "Windows 11 Client, version 22H2 and later, Servicing Drivers", Class: "Drivers (Video)"},
		},
		`USB\VID_1234&PID_5678`: {
			{GUID: "e3e3e3e3-1111-4111-8111-111111111111", Title: "Qualcomm Net Driver Update (2.0.0.0)",
				Version: "2.0.0.0", Date: "8/1/2024",
				Products: "Windows 11 Client, version 22H2 and later, Servicing Drivers", Class: "Drivers (Networking)"},
		},
		`USB\VID_2222&PID_3333`: {
			{GUID: "e4e4e4e4-1111-4111-8111-111111111111", Title: "Fabrikam Camera Driver Update (5.1.2.0)",
				Version: "5.1.2.0", Date: "2/2/2024",
				Products: "Windows 11 Client, version 22H2 and later, Servicing Drivers", Class: "Drivers (Other Hardware)"},
		},
		`PCI\VEN_10DE&DEV_2504`: {
			{GUID: "e5e5e5e5-1111-4111-8111-111111111111", Title: "NVIDIA Display Driver Update (32.0.15.4000)",
				Version: "32.0.15.4000", Date: "6/1/2024",
				Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers", Class: "Drivers (Video)"},
		},
		// Would be an update if the device were not a Microsoft-supplied driver:
		`PCI\VEN_8086&DEV_1250`: {
			{GUID: "e6e6e6e6-1111-4111-8111-111111111111", Title: "Contoso Net Driver Update (9.9.9.9)",
				Version: "9.9.9.9", Date: "1/1/2026",
				Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers"},
		},
		`HDAUDIO\FUNC_01&VEN_10EC&DEV_0B00`: {
			{GUID: "e7e7e7e7-1111-4111-8111-111111111111", Title: "Realtek Semiconductor Corp. MEDIA Driver Update (6.0.9600.1)",
				Version: "6.0.9600.1", Date: "3/12/2024",
				Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers", Class: "Drivers (Sound)"},
		},
	})
	stubSources(t, inv, nil, devices, packages, nil, nil, fake.baseURL())

	rep, err := Run(context.Background(), Options{CatalogCacheDir: t.TempDir()})
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}
	if rep.OS.Build != "26100" || rep.OS.DisplayVersion != "24H2" {
		t.Errorf("OS = %+v", rep.OS)
	}
	if rep.Machine.ComputerName != "DEMO-PC" || !strings.Contains(rep.Machine.MemorySummary, "32 GB") {
		t.Errorf("machine = %+v", rep.Machine)
	}

	// ---- headline statistics -----------------------------------------------
	want := model.Stats{Total: 11, Internal: 5, Rows: 12, OK: 5, Outdated: 4, Missing: 1, Problems: 4, NeedsAction: 7, Updates: 5, WUUpdates: 2, CatUpdates: 3}
	if rep.Stats != want {
		t.Errorf("stats = %+v\nwant    %+v", rep.Stats, want)
	}
	if len(rep.Notes) != 0 {
		t.Errorf("expected no scan notes, got %v", rep.Notes)
	}

	// ---- individual device expectations --------------------------------------
	gpu := findDevice(t, rep, "Radeon RX 7800 XT")
	if gpu.State != model.StateOutdated || gpu.Update == nil || gpu.Update.Version != "32.0.24027.1012" ||
		gpu.Update.Source != model.SourceCatalog || !gpu.Update.Installable || gpu.Update.UpdateID != "e1e1e1e1-1111-4111-8111-111111111111" {
		t.Errorf("GPU = %+v update=%+v", *gpu, gpu.Update)
	}
	if gpu.DriverVersion != "31.0.24033.1003" || gpu.DriverProvider != "Advanced Micro Devices, Inc." || gpu.DriverPackage == nil || gpu.DriverPackage.OriginalName != "amduw23g.inf" {
		t.Errorf("GPU installed driver info = %+v package=%+v", *gpu, gpu.DriverPackage)
	}

	nic := findDevice(t, rep, "Intel(R) Ethernet Controller I225-V")
	if nic.State != model.StateOutdated || nic.Update == nil || nic.Update.Source != model.SourceWindowsUpdate || nic.Update.Version != "2.1.4.0" {
		t.Errorf("NIC should use the matched Windows Update driver, got %+v update=%+v", *nic, nic.Update)
	}
	if fake.queried(`PCI\VEN_8086&DEV_15F3`) {
		t.Error("device with a matched Windows Update driver must not also be looked up in the catalog")
	}

	wifi := findDevice(t, rep, "Qualcomm FastConnect 6900 Wi-Fi")
	if wifi.State != model.StateOutdated || !wifi.HasProblem || wifi.ProblemCode != 31 || wifi.Update == nil || wifi.Update.Version != "2.0.0.0" || !wifi.Update.Installable {
		t.Errorf("Wi-Fi = %+v update=%+v", *wifi, wifi.Update)
	}
	if !strings.Contains(wifi.ProblemText, "Code 31") {
		t.Errorf("problem text = %q", wifi.ProblemText)
	}

	cam := findDevice(t, rep, "USB Video Device")
	if !cam.Missing || !cam.Outdated || cam.State != model.StateMissing || !cam.HasProblem || cam.ProblemCode != 28 || cam.Update == nil || cam.Update.Version != "5.1.2.0" {
		t.Errorf("camera = %+v update=%+v", *cam, cam.Update)
	}
	if cam.Update != nil && !strings.Contains(cam.Update.Reason, "No driver is installed") {
		t.Errorf("camera update reason = %q", cam.Update.Reason)
	}

	com := findDevice(t, rep, "Communications Port (COM1)")
	if !com.HasProblem || com.ProblemCode != 22 || com.State != model.StateProblem || com.Update != nil || com.Missing {
		t.Errorf("disabled COM port = %+v", *com)
	}
	if com.ProblemShort == "" || !strings.Contains(com.ProblemText, "Code 22") {
		t.Errorf("code 22 text = %q / %q", com.ProblemShort, com.ProblemText)
	}

	sensor := findDevice(t, rep, "Demo Lab Sensor")
	if !sensor.HasProblem || sensor.ProblemCode != 52 || sensor.State != model.StateProblem || sensor.Update != nil || !sensor.HasDriver {
		t.Errorf("unsigned sensor = %+v", *sensor)
	}

	nv := findDevice(t, rep, "NVIDIA GeForce RTX 3060")
	if nv.State != model.StateOK || nv.Update != nil {
		t.Errorf("up-to-date GPU = %+v update=%+v", *nv, nv.Update)
	}
	if !fake.queried(`PCI\VEN_10DE&DEV_2504`) {
		t.Error("third-party GPU should have been checked in the catalog")
	}

	msnic := findDevice(t, rep, "Intel(R) PRO/1000 MT Desktop Adapter")
	if msnic.State != model.StateOK || msnic.Update != nil {
		t.Errorf("Microsoft-provider NIC = %+v", *msnic)
	}
	if fake.queried(`PCI\VEN_8086&DEV_1250`) {
		t.Error("healthy devices on Microsoft inbox drivers must not be looked up in the catalog")
	}

	chipset := findDevice(t, rep, "AMD PCI")
	if chipset.Internal || chipset.State != model.StateOK {
		t.Errorf("third-party chipset should be visible and ok: %+v", *chipset)
	}

	audio := findDevice(t, rep, "Realtek High Definition Audio")
	if audio.State != model.StateOK || audio.Update != nil {
		t.Errorf("audio with equal catalog version must stay ok: %+v update=%+v", *audio, audio.Update)
	}

	// Hidden nodes stay in the report for JSON consumers but are Internal.
	for _, name := range []string{"Speakers (Realtek High Definition Audio)", "Motherboard resources", "Bluetooth LE HID", "HID Keyboard Device", "Composite Bus Enumerator"} {
		d := findDevice(t, rep, name)
		if !d.Internal {
			t.Errorf("%q should be Internal (hidden system node)", name)
		}
	}

	// The pending Windows Update driver with no matching device becomes a
	// synthetic "Windows Update" row.
	syn := findDevice(t, rep, "Contoso Bluetooth Radio")
	if !syn.Synthetic || syn.Class != "Windows Update" || syn.State != model.StateOutdated || syn.Update == nil ||
		syn.Update.Source != model.SourceWindowsUpdate || syn.Update.Version != "9.9.9.9" || !syn.Update.Installable {
		t.Errorf("synthetic WU row = %+v update=%+v", *syn, syn.Update)
	}

	// ---- catalog queries -----------------------------------------------------
	wantQueries := map[string]bool{
		strings.ToLower(`PCI\VEN_1002&DEV_747E`):             true,
		strings.ToLower(`USB\VID_1234&PID_5678`):             true,
		strings.ToLower(`USB\VID_2222&PID_3333`):             true,
		strings.ToLower(`USB\VID_3333&PID_4444`):             true,
		strings.ToLower(`PCI\VEN_10DE&DEV_2504`):             true,
		strings.ToLower(`PCI\VEN_1022&DEV_148A`):             true,
		strings.ToLower(`USB\VID_0BDA&PID_8771`):             true,
		strings.ToLower(`HDAUDIO\FUNC_01&VEN_10EC&DEV_0B00`): true,
	}
	gotQueries := fake.querySet()
	for q := range wantQueries {
		if !gotQueries[q] {
			t.Errorf("expected catalog query %q was not made", q)
		}
	}
	for q := range gotQueries {
		if !wantQueries[q] {
			t.Errorf("unexpected catalog query %q", q)
		}
	}

	// ---- ordering: actionable rows first --------------------------------------
	rank := func(d *model.Device) int {
		if d.Internal && !d.Synthetic {
			return 3
		}
		switch d.State {
		case model.StateMissing:
			return 0
		case model.StateOutdated:
			return 1
		case model.StateProblem:
			return 2
		}
		return 3
	}
	for i := 1; i < len(rep.Devices); i++ {
		if rank(&rep.Devices[i-1]) > rank(&rep.Devices[i]) {
			t.Errorf("devices not sorted by priority at %d: %q before %q", i, rep.Devices[i-1].Name, rep.Devices[i].Name)
		}
	}
	if rep.Devices[0].State != model.StateMissing {
		t.Errorf("first device should be the missing-driver device, got %q (%s)", rep.Devices[0].Name, rep.Devices[0].State)
	}
}

// ---- scenario 2: Windows 10 22H2 ------------------------------------------------

func TestPipelineWin10SkipsNewerWindowsRows(t *testing.T) {
	inv := baseInventory("Microsoft Windows 10 Pro", "10.0.19045", "19045", "22H2", "64 bits")
	inv.SignedDrivers = []inventory.SignedDriver{
		signed(`PCI\VEN_1002&DEV_15BF&SUBSYS_12341002&REV_C1\4&A1B2C3D4&0&0008`, "AMD Radeon(TM) Graphics", "Display",
			"31.0.12027.9001", "2022-01-01", "Advanced Micro Devices, Inc.", "oem11.inf", whcp),
		signed(`PCI\VEN_8086&DEV_9A60&SUBSYS_12348086&REV_01\4&A1B2C3D4&0&0009`, "Intel(R) UHD Graphics", "Display",
			"31.0.101.1994", "2023-02-01", "Intel Corporation", "oem12.inf", whcp),
		signed(`SCSI\DISK&VEN_NVME&PROD_DEMO_SSD_1TB\5&11223344&0&000000`, "Demo SSD 1TB", "DiskDrive",
			"10.0.19041.1", "2006-06-21", "Microsoft", "disk.inf", msft),
	}
	devices := testutil.DevicesCSV(
		devRow(`PCI\VEN_1002&DEV_15BF&SUBSYS_12341002&REV_C1\4&A1B2C3D4&0&0008`, "AMD Radeon(TM) Graphics", "Display", guidDisplay, "Advanced Micro Devices, Inc.", "Started", "", "", "oem11.inf"),
		devRow(`PCI\VEN_8086&DEV_9A60&SUBSYS_12348086&REV_01\4&A1B2C3D4&0&0009`, "Intel(R) UHD Graphics", "Display", guidDisplay, "Intel Corporation", "Started", "", "", "oem12.inf"),
		devRow(`SCSI\DISK&VEN_NVME&PROD_DEMO_SSD_1TB\5&11223344&0&000000`, "Demo SSD 1TB", "DiskDrive", guidDisk, "(Standard disk drives)", "Started", "", "", "disk.inf"),
		devRow(`SWD\MMDEVAPI\{0.0.1.00000000}.{22222222-3333-4444-5555-666666666666}`, "Headphones (Demo Audio)", "AudioEndpoint", guidAudEnd, "Microsoft", "Started", "", "", ""),
	)
	packages := testutil.PackagesCSV(
		pkgRow("oem11.inf", "amdgraphics.inf", "Advanced Micro Devices, Inc.", "Display", "1/1/2022 31.0.12027.9001", whcp),
		pkgRow("oem12.inf", "igdlh64.inf", "Intel Corporation", "Display", "2/1/2023 31.0.101.1994", whcp),
	)
	inv.WU = inventory.WUResult{Count: 0}
	fake := newFakeCatalog(t, map[string][]testutil.CatalogRow{
		`PCI\VEN_1002&DEV_15BF`: {
			// Newer, but only for Windows 11 24H2: must be ignored on Windows 10.
			{GUID: "f1f1f1f1-1111-4111-8111-111111111111", Title: "AMD Display Driver Update (32.0.11009.9003)",
				Version: "32.0.11009.9003", Date: "5/5/2024",
				Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers", Class: "Drivers (Video)"},
			// "Vibranium" is Windows 11 24H2+, even though the product string starts with Windows 10.
			{GUID: "f1f1f1f1-2222-4222-8222-222222222222", Title: "AMD Display Driver Update (31.0.12027.9999)",
				Version: "31.0.12027.9999", Date: "1/1/2024",
				Products: "Windows 10, Vibranium and later, Servicing Drivers", Class: "Drivers (Video)"},
			// Applies to Windows 10 1803+.
			{GUID: "f1f1f1f1-3333-4333-8333-333333333333", Title: "AMD Display Driver Update (31.0.12027.9003)",
				Version: "31.0.12027.9003", Date: "6/1/2023",
				Products: "Windows 10, version 1803 and Later Servicing Drivers, Windows 10, version 1803 and Later Upgrade & Servicing Drivers", Class: "Drivers (Video)"},
		},
		`PCI\VEN_8086&DEV_9A60`: {
			// Only a Windows 11 package exists: no update for this Windows 10 machine.
			{GUID: "f2f2f2f2-1111-4111-8111-111111111111", Title: "Intel Display Driver Update (31.0.101.5333)",
				Version: "31.0.101.5333", Date: "9/9/2024",
				Products: "Windows 11 Client, version 22H2 and later, Servicing Drivers", Class: "Drivers (Video)"},
		},
	})
	stubSources(t, inv, nil, devices, packages, nil, nil, fake.baseURL())

	rep, err := Run(context.Background(), Options{CatalogCacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	amd := findDevice(t, rep, "AMD Radeon(TM) Graphics")
	if amd.State != model.StateOutdated || amd.Update == nil || amd.Update.Version != "31.0.12027.9003" {
		t.Errorf("Windows 10 should pick the plain Windows 10 row 31.0.12027.9003, got %+v update=%+v", *amd, amd.Update)
	}
	intel := findDevice(t, rep, "Intel(R) UHD Graphics")
	if intel.State != model.StateOK || intel.Update != nil {
		t.Errorf("Windows 11-only driver must not be offered on Windows 10: %+v update=%+v", *intel, intel.Update)
	}
	if rep.Stats.Updates != 1 || rep.Stats.Total != 3 || rep.Stats.Internal != 1 || rep.Stats.Problems != 0 || rep.Stats.Missing != 0 {
		t.Errorf("stats = %+v", rep.Stats)
	}
}

// ---- scenario 3: everything is up to date -----------------------------------------

func TestPipelineAllHealthy(t *testing.T) {
	inv := baseInventory("Microsoft Windows 11 Pro", "10.0.22631", "22631", "23H2", "64 bits")
	inv.SignedDrivers = []inventory.SignedDriver{
		signed(`PCI\VEN_1002&DEV_744C&SUBSYS_12341002&REV_C8\4&11223344&0&0008`, "Radeon RX 7600", "Display",
			"31.0.24033.1003", "2023-12-06", "Advanced Micro Devices, Inc.", "oem11.inf", whcp),
		signed(`HDAUDIO\FUNC_01&VEN_10EC&DEV_0B00&SUBSYS_12341043&REV_1000\5&11223344&0&0001`, "Realtek High Definition Audio", "MEDIA",
			"6.0.9600.1", "2024-03-12", "Realtek Semiconductor Corp.", "oem12.inf", whcp),
	}
	devices := testutil.DevicesCSV(
		devRow(`PCI\VEN_1002&DEV_744C&SUBSYS_12341002&REV_C8\4&11223344&0&0008`, "Radeon RX 7600", "Display", guidDisplay, "Advanced Micro Devices, Inc.", "Started", "", "", "oem11.inf"),
		devRow(`HDAUDIO\FUNC_01&VEN_10EC&DEV_0B00&SUBSYS_12341043&REV_1000\5&11223344&0&0001`, "Realtek High Definition Audio", "MEDIA", guidMedia, "Realtek", "Started", "", "", "oem12.inf"),
		devRow(`SWD\MMDEVAPI\{0.0.0.00000000}.{33333333-4444-4555-8666-777777777777}`, "Speakers (Realtek High Definition Audio)", "AudioEndpoint", guidAudEnd, "Microsoft", "Started", "", "", ""),
	)
	packages := testutil.PackagesCSV(
		pkgRow("oem11.inf", "amduw23g.inf", "Advanced Micro Devices, Inc.", "Display", "12/6/2023 31.0.24033.1003", whcp),
		pkgRow("oem12.inf", "hdaudio.inf", "Realtek Semiconductor Corp.", "MEDIA", "3/12/2024 6.0.9600.1", whcp),
	)
	inv.WU = inventory.WUResult{Count: 0}
	fake := newFakeCatalog(t, map[string][]testutil.CatalogRow{
		`PCI\VEN_1002&DEV_744C`: {
			{GUID: "a1a1a1a1-1111-4111-8111-111111111111", Title: "AMD Display Driver Update (31.0.24033.1003)",
				Version: "31.0.24033.1003", Date: "12/6/2023",
				Products: "Windows 11 Client, version 22H2 and later, Servicing Drivers"},
		},
		`HDAUDIO\FUNC_01&VEN_10EC&DEV_0B00`: {
			{GUID: "a2a2a2a2-1111-4111-8111-111111111111", Title: "Realtek MEDIA Driver Update (6.0.9600.1)",
				Version: "6.0.9600.1", Date: "3/12/2024",
				Products: "Windows 11 Client, version 22H2 and later, Servicing Drivers"},
		},
	})
	stubSources(t, inv, nil, devices, packages, nil, nil, fake.baseURL())

	rep, err := Run(context.Background(), Options{CatalogCacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Stats.Updates != 0 || rep.Stats.NeedsAction != 0 || rep.Stats.Missing != 0 || rep.Stats.Problems != 0 || rep.Stats.OK != 2 || rep.Stats.Internal != 1 {
		t.Errorf("healthy machine stats = %+v", rep.Stats)
	}
	for i := range rep.Devices {
		d := &rep.Devices[i]
		if !d.Internal && d.State != model.StateOK {
			t.Errorf("device %q should be ok, got %s", d.Name, d.State)
		}
	}
	if len(rep.Notes) != 0 {
		t.Errorf("notes = %v", rep.Notes)
	}
}

// ---- scenario 4: the catalog is unreachable -----------------------------------------

func TestPipelineCatalogUnreachable(t *testing.T) {
	inv := baseInventory("Microsoft Windows 11 Pro", "10.0.26100", "26100", "24H2", "64 bits")
	inv.SignedDrivers = []inventory.SignedDriver{
		signed(`PCI\VEN_10DE&DEV_2504&SUBSYS_123410DE&REV_A1\4&3C4D5E6F&0&0019`, "NVIDIA GeForce RTX 3060", "Display",
			"32.0.15.6094", "2025-01-20", "NVIDIA", "oem32.inf", whcp),
		signed(`PCI\VEN_8086&DEV_15F3&SUBSYS_12348086&REV_03\4&2B3C4D5E&0&00E0`, "Intel(R) Ethernet Controller I225-V", "Net",
			"2.1.3.2", "2023-05-10", "Intel", "oem14.inf", whcp),
	}
	devices := testutil.DevicesCSV(
		devRow(`PCI\VEN_10DE&DEV_2504&SUBSYS_123410DE&REV_A1\4&3C4D5E6F&0&0019`, "NVIDIA GeForce RTX 3060", "Display", guidDisplay, "NVIDIA", "Started", "", "", "oem32.inf"),
		devRow(`PCI\VEN_8086&DEV_15F3&SUBSYS_12348086&REV_03\4&2B3C4D5E&0&00E0`, "Intel(R) Ethernet Controller I225-V", "Net", guidNet, "Intel", "Started", "", "", "oem14.inf"),
	)
	inv.WU = inventory.WUResult{Count: 1, Updates: []inventory.WUUpdate{{
		UpdateID: "aaaa1111-1111-4111-8111-111111111111", Title: "Intel - Net - 2.1.4.0", DriverClass: "Net",
		DriverModel: "Intel(R) Ethernet Controller I225-V", DriverProvider: "Intel", DriverVerDate: "2024-07-18",
		DriverHardwareID: `pci\ven_8086&dev_15f3&subsys_12348086&rev_03`, MaxDownloadSize: 1000,
	}}}
	fake := newFakeCatalog(t, nil)
	fake.fail = true
	stubSources(t, inv, nil, devices, testutil.PackagesCSV(), nil, nil, fake.baseURL())

	rep, err := Run(context.Background(), Options{CatalogCacheDir: t.TempDir()})
	if err != nil {
		t.Fatalf("scan must survive a catalog outage: %v", err)
	}
	if !hasNote(rep, "Microsoft Update Catalog: 1 of 1 lookups failed") {
		t.Errorf("missing catalog-failure note; notes=%v", rep.Notes)
	}
	gpu := findDevice(t, rep, "NVIDIA GeForce RTX 3060")
	if gpu.State != model.StateOK || gpu.Update != nil {
		t.Errorf("GPU should stay ok when the catalog fails: %+v", *gpu)
	}
	nic := findDevice(t, rep, "Intel(R) Ethernet Controller I225-V")
	if nic.State != model.StateOutdated || nic.Update == nil || nic.Update.Source != model.SourceWindowsUpdate {
		t.Errorf("Windows Update result should still be applied: %+v update=%+v", *nic, nic.Update)
	}
	if rep.Stats.Updates != 1 || rep.Stats.OK != 1 {
		t.Errorf("stats = %+v", rep.Stats)
	}
}

// ---- scenario 5: system inventory fails ------------------------------------------------

func TestPipelineInventoryFailureDegradesGracefully(t *testing.T) {
	devices := testutil.DevicesCSV(
		devRow(`PCI\VEN_10DE&DEV_2504&SUBSYS_123410DE&REV_A1\4&3C4D5E6F&0&0019`, "NVIDIA GeForce RTX 3060", "Display", guidDisplay, "NVIDIA", "Started", "", "", "oem32.inf"),
	)
	fake := newFakeCatalog(t, map[string][]testutil.CatalogRow{
		`PCI\VEN_10DE&DEV_2504`: {
			{GUID: "b1b1b1b1-1111-4111-8111-111111111111", Title: "NVIDIA Display Driver Update (32.0.15.7000)",
				Version: "32.0.15.7000", Date: "1/1/2026", Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers"},
		},
	})
	stubSources(t, nil, errors.New("powershell missing"), devices, testutil.PackagesCSV(), nil, nil, fake.baseURL())

	rep, err := Run(context.Background(), Options{CatalogCacheDir: t.TempDir()})
	if err != nil {
		t.Fatalf("scan should degrade but not fail: %v", err)
	}
	if !hasNote(rep, "System inventory failed: powershell missing") {
		t.Errorf("missing inventory-failure note; notes=%v", rep.Notes)
	}
	if !hasNote(rep, "Windows Update was not checked because the inventory failed") {
		t.Errorf("missing Windows Update skip note; notes=%v", rep.Notes)
	}
	if !hasNote(rep, "Windows version could not be determined") {
		t.Errorf("catalog should be skipped without a Windows version; notes=%v", rep.Notes)
	}
	if len(fake.querySet()) != 0 {
		t.Errorf("catalog should not be queried without OS info, got %v", fake.querySet())
	}
	if rep.Stats.Total != 1 || rep.Stats.Rows != 1 {
		t.Errorf("stats = %+v", rep.Stats)
	}
	d := findDevice(t, rep, "NVIDIA GeForce RTX 3060")
	if d.State != model.StateOK || d.Update != nil {
		t.Errorf("device = %+v", *d)
	}
}

// ---- scenario 6: WUA failure + --no-catalog -------------------------------------------------

func TestPipelineWindowsUpdateFailureAndSkipCatalog(t *testing.T) {
	inv := baseInventory("Microsoft Windows 11 Pro", "10.0.26100", "26100", "24H2", "64 bits")
	inv.WU = inventory.WUResult{Error: "0x8024402c"}
	devices := testutil.DevicesCSV(
		devRow(`PCI\VEN_1002&DEV_747E&SUBSYS_12341002&REV_C8\4&1A2B3C4D&0&0008`, "Radeon RX 7800 XT", "Display", guidDisplay, "Advanced Micro Devices, Inc.", "Started", "", "", "oem21.inf"),
	)
	fake := newFakeCatalog(t, map[string][]testutil.CatalogRow{
		`PCI\VEN_1002&DEV_747E`: {
			{GUID: "c1c1c1c1-1111-4111-8111-111111111111", Title: "AMD Display Driver Update (32.0.24027.1012)",
				Version: "32.0.24027.1012", Date: "4/25/2024", Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers"},
		},
	})
	stubSources(t, inv, nil, devices, testutil.PackagesCSV(), nil, nil, fake.baseURL())

	rep, err := Run(context.Background(), Options{CatalogCacheDir: t.TempDir(), SkipCatalog: true})
	if err != nil {
		t.Fatal(err)
	}
	if !hasNote(rep, "Windows Update search failed: 0x8024402c") {
		t.Errorf("missing WU failure note; notes=%v", rep.Notes)
	}
	if !hasNote(rep, "Catalog check was skipped") {
		t.Errorf("missing skip note; notes=%v", rep.Notes)
	}
	if len(fake.querySet()) != 0 {
		t.Errorf("catalog should not be queried with SkipCatalog, got %v", fake.querySet())
	}
	if rep.Stats.Updates != 0 || rep.Stats.Total != 1 {
		t.Errorf("stats = %+v", rep.Stats)
	}
}

// ---- scenario 7: package list failure never breaks the scan -----------------------------------

func TestPipelinePackageEnumerationFailure(t *testing.T) {
	inv := baseInventory("Microsoft Windows 11 Pro", "10.0.26100", "26100", "24H2", "64 bits")
	inv.WU = inventory.WUResult{Count: 0}
	devices := testutil.DevicesCSV(
		devRow(`PCI\VEN_10EC&DEV_8168&SUBSYS_12345678&REV_15\01000000684CE00000`, "Demo Ethernet Controller", "Net", guidNet, "Contoso", "Started", "", "", "oem11.inf"),
	)
	inv.SignedDrivers = []inventory.SignedDriver{
		signed(`PCI\VEN_10EC&DEV_8168&SUBSYS_12345678&REV_15\01000000684CE00000`, "Demo Ethernet Controller", "Net", "10.0.0.1", "2024-01-01", "Contoso", "oem11.inf", whcp),
	}
	fake := newFakeCatalog(t, map[string][]testutil.CatalogRow{})
	stubSources(t, inv, nil, devices, testutil.PackagesCSV(), nil, errors.New("pnputil enum-drivers failed"), fake.baseURL())

	rep, err := Run(context.Background(), Options{CatalogCacheDir: t.TempDir()})
	if err != nil {
		t.Fatalf("scan should not fail when the driver store cannot be listed: %v", err)
	}
	if !hasNote(rep, "Driver store could not be read") {
		t.Errorf("missing driver-store note; notes=%v", rep.Notes)
	}
	d := findDevice(t, rep, "Demo Ethernet Controller")
	if d.DriverVersion != "10.0.0.1" || d.DriverPackage != nil {
		t.Errorf("device = %+v", *d)
	}
}
