package inventory

import (
	"strings"
	"testing"
)

const sampleJSON = `{"Os":{"Caption":"Microsoft Windows 11 Pro","Version":"10.0.26100","Build":"26100","Arch":"64-bit","DisplayVersion":" 24H2 ","ProductName":"Windows 11 Pro","UBR":1742},"Computer":{"Name":"TEST-PC","Manufacturer":" Contoso ","Model":"Demo Box ","TotalPhysicalMemory":34359738368},"Cpu":{"Name":" Demo CPU ","Manufacturer":"Contoso","Cores":8,"Logical":16},"Board":{"Manufacturer":"Contoso","Product":" Demo Board ","Version":"1.0"},"Bios":{"Manufacturer":"Contoso","Version":" 1.2 ","ReleaseDate":"2025-03-11"},"Memory":[{"Capacity":17179869184,"Speed":4800,"Manufacturer":"Contoso","PartNumber":"CMK32GX5M2B5600C36","Slot":"DIMM_A1","Type":34},{"Capacity":17179869184,"Speed":4800,"Manufacturer":"Contoso","PartNumber":"CMK32GX5M2B5600C36","Slot":"DIMM_B1","Type":34}],"Gpus":[{"Name":" Demo GPU ","DriverVersion":"32.0.15.6094","DriverDate":"20250120","PnpId":"PCI\\VEN_10DE&DEV_2504","Vendor":"NVIDIA ","Ram":8589934592}],"Disks":[{"Model":"Demo SSD ","Size":1024209543168,"Interface":"NVMe","Media":"SSD","PnpId":"SCSI\\DISK&VEN_NVME"}],"SignedDrivers":[{"DeviceName":"Demo GPU","DeviceClass":"DISPLAY","DeviceID":"PCI\\VEN_10DE&DEV_2504\\123","DriverVersion":"32.0.15.6094","DriverDate":"2025-01-20","Provider":"NVIDIA","InfName":"oem1.inf","IsSigned":true,"Signer":"Microsoft Windows Hardware Compatibility Publisher"}],"WU":{"Count":1,"ResultCode":2,"Updates":[{"UpdateID":"u-1","Title":"Demo - Net - 1.0","DriverClass":"Net","DriverManufacturer":"Contoso","DriverModel":"Demo NIC","DriverProvider":"Contoso","DriverVerDate":"2025-01-02","DriverHardwareID":"pci\\ven_1234&dev_5678","MaxDownloadSize":1024,"MinDownloadSize":0,"IsDownloaded":false,"RebootRequired":false,"Description":"demo"}],"Error":""}}`

func TestParseHandlesBOMAndNoise(t *testing.T) {
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte("WARNING: a harmless warning\r\n"+sampleJSON+"\r\nExit code: 0\r\n")...)
	d, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if d.Os.Build != "26100" || d.Os.UBR != 1742 || strings.TrimSpace(d.Os.DisplayVersion) != "24H2" {
		t.Errorf("Os = %+v", d.Os)
	}
	if d.Computer.Name != "TEST-PC" || d.Computer.TotalPhysicalMemory != 32<<30 {
		t.Errorf("Computer = %+v", d.Computer)
	}
	if len(d.Memory) != 2 || d.Memory[0].Type != 34 || d.Memory[0].Speed != 4800 {
		t.Errorf("Memory = %+v", d.Memory)
	}
	if len(d.Gpus) != 1 || d.Gpus[0].PnpId != `PCI\VEN_10DE&DEV_2504` || d.Gpus[0].Ram != 8<<30 {
		t.Errorf("Gpus = %+v", d.Gpus)
	}
	if len(d.Disks) != 1 || d.Disks[0].Interface != "NVMe" {
		t.Errorf("Disks = %+v", d.Disks)
	}
	if len(d.SignedDrivers) != 1 {
		t.Fatalf("SignedDrivers = %+v", d.SignedDrivers)
	}
	sd := d.SignedDrivers[0]
	if sd.DeviceID != `PCI\VEN_10DE&DEV_2504\123` || sd.DriverVersion != "32.0.15.6094" || !sd.IsSigned || sd.InfName != "oem1.inf" {
		t.Errorf("SignedDriver = %+v", sd)
	}
	if d.WU.Count != 1 || d.WU.ResultCode != 2 || d.WU.Error != "" || len(d.WU.Updates) != 1 {
		t.Errorf("WU = %+v", d.WU)
	}
	u := d.WU.Updates[0]
	if u.UpdateID != "u-1" || u.DriverHardwareID != `pci\ven_1234&dev_5678` || u.MaxDownloadSize != 1024 {
		t.Errorf("WU update = %+v", u)
	}
}

func TestParseErrorsAndEmpty(t *testing.T) {
	if _, err := Parse([]byte("not json at all")); err == nil {
		t.Error("expected an error for non-JSON output")
	}
	if _, err := Parse([]byte(`{"Os":`)); err == nil {
		t.Error("expected an error for truncated JSON")
	}
	d, err := Parse([]byte("{}"))
	if err != nil || d == nil {
		t.Fatalf("empty object: d=%v err=%v", d, err)
	}
	if d.Computer.Name != "" || len(d.SignedDrivers) != 0 || d.WU.Count != 0 {
		t.Errorf("zero object parsed to %+v", d)
	}
	// Surrounding whitespace and braces only.
	if _, err := Parse([]byte("  \r\n { } \r\n")); err != nil {
		t.Errorf("whitespace-padded object: %v", err)
	}
}

func TestToModelMapping(t *testing.T) {
	d, err := Parse([]byte(sampleJSON))
	if err != nil {
		t.Fatal(err)
	}
	os, m := d.ToModel()
	if os.Caption != "Microsoft Windows 11 Pro" || os.Build != "26100" || os.DisplayVersion != "24H2" || os.Arch != "64-bit" || os.UBR != 1742 {
		t.Errorf("OS = %+v", os)
	}
	if !os.IsWindows11() || os.BuildNumber() != 26100 || os.ArchCode() != "x64" {
		t.Errorf("OS derived values wrong: %+v", os)
	}
	if m.ComputerName != "TEST-PC" || m.Manufacturer != "Contoso" || m.Model != "Demo Box" {
		t.Errorf("machine identity = %+v", m)
	}
	if m.CPUName != "Demo CPU" || m.Cores != 8 || m.LogicalCPUs != 16 {
		t.Errorf("CPU = %+v", m)
	}
	if m.RAMBytes != 32<<30 || m.MemorySummary != "32 GB DDR5-4800 (2 × 16 GB)" {
		t.Errorf("RAM = %d %q", m.RAMBytes, m.MemorySummary)
	}
	if m.BoardManufacturer != "Contoso" || m.BoardProduct != "Demo Board" || m.BIOSVersion != "1.2" || m.BIOSDate != "2025-03-11" {
		t.Errorf("board/bios = %+v", m)
	}
	if len(m.GPUs) != 1 || m.GPUs[0].Name != "Demo GPU" || m.GPUs[0].DriverVersion != "32.0.15.6094" || m.GPUs[0].PNPDeviceID != `PCI\VEN_10DE&DEV_2504` || m.GPUs[0].Vendor != "NVIDIA" || m.GPUs[0].VRAMBytes != 8<<30 {
		t.Errorf("GPUs = %+v", m.GPUs)
	}
	if len(m.Disks) != 1 || m.Disks[0].Model != "Demo SSD" || m.Disks[0].Interface != "NVMe" || m.Disks[0].MediaType != "SSD" || m.Disks[0].SizeBytes != 1024209543168 {
		t.Errorf("Disks = %+v", m.Disks)
	}
}

func TestMemorySummary(t *testing.T) {
	cases := []struct {
		mods  []MemoryModule
		total uint64
		want  string
	}{
		{nil, 0, ""},
		{nil, 8 << 30, "8 GB"},
		{[]MemoryModule{{Capacity: 16 << 30, Speed: 4800, Type: 34}, {Capacity: 16 << 30, Speed: 4800, Type: 34}}, 32 << 30, "32 GB DDR5-4800 (2 × 16 GB)"},
		{[]MemoryModule{{Capacity: 8 << 30, Speed: 3200, Type: 26}}, 8 << 30, "8 GB DDR4-3200 (1 × 8 GB)"},
		{[]MemoryModule{{Capacity: 16 << 30, Type: 99}}, 16 << 30, "16 GB (1 × 16 GB)"},
		{[]MemoryModule{{Capacity: 8 << 30, Speed: 800, Type: 22}, {Capacity: 8 << 30, Speed: 800, Type: 22}}, 16 << 30, "16 GB DDR2 FB-DIMM-800 (2 × 8 GB)"},
		{[]MemoryModule{{Capacity: 16 << 30, Speed: 8533, Type: 36}, {Capacity: 16 << 30, Speed: 8533, Type: 36}}, 32 << 30, "32 GB LPDDR5X-8533 (2 × 16 GB)"},
		{[]MemoryModule{{Capacity: 4 << 30, Type: 20}}, 4 << 30, "4 GB DDR (1 × 4 GB)"},
		{[]MemoryModule{{Capacity: 4 << 30, Speed: 6400, Type: 35}}, 4 << 30, "4 GB LPDDR5-6400 (1 × 4 GB)"},
		{[]MemoryModule{{Capacity: 2 << 30, Speed: 1600, Type: 24}}, 2 << 30, "2 GB DDR3-1600 (1 × 2 GB)"},
		{[]MemoryModule{{Capacity: 2 << 30, Speed: 1866, Type: 30}}, 2 << 30, "2 GB LPDDR4-1866 (1 × 2 GB)"},
	}
	for _, c := range cases {
		if got := MemorySummary(c.mods, c.total); got != c.want {
			t.Errorf("MemorySummary(%+v, %d) = %q, want %q", c.mods, c.total, got, c.want)
		}
	}
}
