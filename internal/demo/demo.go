// Package demo provides a synthetic scan report for documentation screenshots
// and UI tests. Every machine, device, version and identifier in it is
// invented; no real computer's data is used.
package demo

import (
	"fmt"
	"time"

	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/version"
)

// Report returns the demo report. The scenario: four available driver updates
// (three from the Microsoft Update Catalog and one pending Windows Update
// driver), two devices needing attention (Code 31 and a missing driver) and a
// healthy up-to-date remainder.
func Report() *model.Report {
	rep := &model.Report{
		AppVersion: version.Version,
		ScannedAt:  time.Date(2026, 1, 15, 10, 24, 0, 0, time.Local),
		DurationMS: 12400,
	}
	rep.OS = model.OSInfo{
		Caption: "Microsoft Windows 11 Pro", Version: "10.0.26100", Build: "26100",
		DisplayVersion: "24H2", Arch: "64 bits", UBR: 3915,
	}
	rep.Machine = model.Machine{
		ComputerName: "DESKTOP-DEMO", Manufacturer: "Contoso", Model: "Demo Workstation",
		CPUName: "Intel Core i7-12700K", Cores: 12, LogicalCPUs: 20,
		RAMBytes: 32 << 30, MemorySummary: "32 GB DDR5-4800 (2 × 16 GB)",
		BoardManufacturer: "Contoso", BoardProduct: "B660 Demo Board",
		BIOSVersion: "2401", BIOSDate: "2025-03-11",
		GPUs: []model.GPUInfo{{Name: "NVIDIA GeForce RTX 3060", DriverVersion: "32.0.15.6094", DriverDate: "2025-01-20", Vendor: "NVIDIA"}},
	}

	const whcp = "Microsoft Windows Hardware Compatibility Publisher"
	const msSigner = "Microsoft Windows"

	devices := []model.Device{
		// ---- Outdated (Microsoft Update Catalog) --------------------------
		{
			InstanceID: `HDAUDIO\FUNC_01&VEN_10EC&DEV_0B00&SUBSYS_104389AF&REV_1000\5&1B2C3D4E&0&0001`,
			Name:       "Realtek High Definition Audio", Class: "MEDIA", ClassGUID: "{4d36e96c-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "Realtek", Status: "Started",
			DriverInf: "oem41.inf", DriverVersion: "6.0.9600.1", DriverDate: "2024-03-12",
			DriverProvider: "Realtek Semiconductor Corp.", DriverSigner: whcp, Signed: true, HasDriver: true,
			HardwareID:   `HDAUDIO\FUNC_01&VEN_10EC&DEV_0B00&SUBSYS_104389AF&REV_1000`,
			CatalogQuery: `HDAUDIO\FUNC_01&VEN_10EC&DEV_0B00`,
			DriverPackage: &model.DriverPackage{
				DriverName: "oem41.inf", OriginalName: "hdaudio.inf", Provider: "Realtek Semiconductor Corp.",
				ClassName: "MEDIA", Version: "6.0.9600.1", Date: "2024-03-12", Signer: whcp, InStore: true,
			},
			Update: &model.AvailableUpdate{
				Source: model.SourceCatalog, UpdateID: "0a1b2c3d-1111-4222-8333-444455556666",
				Title:   "Realtek Semiconductor Corp. MEDIA Driver Update (6.0.9827.1)",
				Version: "6.0.9827.1", Date: "2025-08-21", Classification: "Drivers (Sound)",
				SizeBytes: 13421772, Installable: true, Candidates: 9,
				Description: "Microsoft Update Catalog release 6.0.9827.1 published 2025-08-21.",
				Reason:      "Installed 6.0.9600.1 (2024-03-12) → available 6.0.9827.1 (2025-08-21)",
			},
		},
		{
			InstanceID: `PCI\VEN_10EC&DEV_8168&SUBSYS_86751043&REV_15\01000000684CE00000`,
			Name:       "Realtek PCIe GbE Family Controller", Class: "NET", ClassGUID: "{4d36e972-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "Realtek", Status: "Started",
			DriverInf: "oem55.inf", DriverVersion: "1168.20.50.2024", DriverDate: "2024-11-05",
			DriverProvider: "Realtek", DriverSigner: whcp, Signed: true, HasDriver: true,
			HardwareID:   `PCI\VEN_10EC&DEV_8168&SUBSYS_86751043&REV_15`,
			CatalogQuery: `PCI\VEN_10EC&DEV_8168`,
			DriverPackage: &model.DriverPackage{
				DriverName: "oem55.inf", OriginalName: "rt640x64.inf", Provider: "Realtek",
				ClassName: "Net", Version: "1168.20.50.2024", Date: "2024-11-05", Signer: whcp, InStore: true,
			},
			Update: &model.AvailableUpdate{
				Source: model.SourceCatalog, UpdateID: "0b1b2c3d-2222-4333-8444-555566667777",
				Title: "Realtek Driver Update (10.79.50.1003)", Version: "10.79.50.1003", Date: "2025-10-02",
				Classification: "Drivers (Networking)", SizeBytes: 598115, Installable: true, Candidates: 7,
				Description: "Microsoft Update Catalog release 10.79.50.1003 published 2025-10-02.",
				Reason:      "Installed 1168.20.50.2024 (2024-11-05) → available 10.79.50.1003 (2025-10-02) · selected by release date (different version numbering scheme)",
			},
		},
		{
			InstanceID: `PCI\VEN_8086&DEV_A0F0&SUBSYS_00748086&REV_20\3&11583659&0&A0`,
			Name:       "Intel(R) Wi-Fi 6 AX201 160MHz", Class: "NET", ClassGUID: "{4d36e972-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "Intel Corporation", Status: "Started",
			DriverInf: "oem12.inf", DriverVersion: "22.240.0.6", DriverDate: "2023-11-02",
			DriverProvider: "Intel Corporation", DriverSigner: whcp, Signed: true, HasDriver: true,
			HardwareID:   `PCI\VEN_8086&DEV_A0F0&SUBSYS_00748086&REV_20`,
			CatalogQuery: `PCI\VEN_8086&DEV_A0F0`,
			DriverPackage: &model.DriverPackage{
				DriverName: "oem12.inf", OriginalName: "netwtw08.inf", Provider: "Intel Corporation",
				ClassName: "Net", Version: "22.240.0.6", Date: "2023-11-02", Signer: whcp, InStore: true,
			},
			Update: &model.AvailableUpdate{
				Source: model.SourceCatalog, UpdateID: "0c1b2c3d-3333-4444-8555-666677778888",
				Title: "Intel Corporation Net Driver Update (23.90.0.4)", Version: "23.90.0.4", Date: "2025-09-12",
				Classification: "Drivers (Networking)", SizeBytes: 32505856, Installable: true, Candidates: 12,
				Description: "Microsoft Update Catalog release 23.90.0.4 published 2025-09-12.",
				Reason:      "Installed 22.240.0.6 (2023-11-02) → available 23.90.0.4 (2025-09-12)",
			},
		},
		// ---- Outdated (pending Windows Update driver, device not present) ---
		{
			InstanceID: "wu:1c2d3e4f-5555-4666-8777-888899990000",
			Name:       "Intel(R) Wireless Bluetooth(R)", Class: "Windows Update",
			Manufacturer: "Intel Corporation", DriverProvider: "Intel Corporation",
			HardwareID: `USB\VID_8087&PID_0026&MI_00`, Synthetic: true,
			Update: &model.AvailableUpdate{
				Source: model.SourceWindowsUpdate, UpdateID: "1c2d3e4f-5555-4666-8777-888899990000",
				Title: "Intel Corporation - Bluetooth - 23.60.1.3", Provider: "Intel Corporation",
				Version: "23.60.1.3", Date: "2025-06-18", Classification: "OtherHardware",
				SizeBytes: 1596000, Installable: true, HardwareID: `USB\VID_8087&PID_0026&MI_00`,
				Description: "Intel Corporation Bluetooth driver update released in June 2025.",
			},
			Notes: []string{"Pending Windows Update driver. No matching device is connected right now; installing it makes it available when the device is attached."},
		},

		// ---- Device issues ---------------------------------------------------
		{
			InstanceID: `PCI\VEN_8086&DEV_24FD&SUBSYS_00108086&REV_78\4&2C3D4E5F&0&00E0`,
			Name:       "Intel(R) Wireless-AC 8265", Class: "NET", ClassGUID: "{4d36e972-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "Intel Corporation", Status: "Problem",
			ProblemCode: 31, ProblemShort: "Driver cannot load",
			ProblemText: "This device is not working properly because Windows cannot load the drivers required for this device. (Code 31)",
			DriverInf:   "oem18.inf", DriverVersion: "20.70.20.1", DriverDate: "2021-05-14",
			DriverProvider: "Intel Corporation", DriverSigner: whcp, Signed: true, HasDriver: true,
			HardwareID: `PCI\VEN_8086&DEV_24FD&SUBSYS_00108086&REV_78`, CatalogQuery: `PCI\VEN_8086&DEV_24FD`,
			DriverPackage: &model.DriverPackage{
				DriverName: "oem18.inf", OriginalName: "netwtw06.inf", Provider: "Intel Corporation",
				ClassName: "Net", Version: "20.70.20.1", Date: "2021-05-14", Signer: whcp, InStore: true,
			},
		},
		{
			InstanceID: `USB\VID_0C45&PID_6366\5&3A4B5C6D&0&2`,
			Name:       "USB 2.0 HD UVC WebCam", Class: "Camera", ClassGUID: "{ca3d4e2c-6a1b-4f3e-9a2b-1c2d3e4f5a6b}",
			Manufacturer: "Generic", Status: "Problem",
			ProblemCode: 28, ProblemShort: "No driver",
			ProblemText:  "The drivers for this device are not installed. (Code 28)",
			CatalogQuery: `USB\VID_0C45&PID_6366`,
		},

		// ---- Up to date --------------------------------------------------------
		{
			InstanceID: `PCI\VEN_10DE&DEV_2504&SUBSYS_88D61043&REV_A1\4&1A2B3C4D&0&0019`,
			Name:       "NVIDIA GeForce RTX 3060", Class: "DISPLAY", ClassGUID: "{4d36e968-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "NVIDIA", Status: "Started",
			DriverInf: "oem32.inf", DriverVersion: "32.0.15.6094", DriverDate: "2025-01-20",
			DriverProvider: "NVIDIA", DriverSigner: whcp, Signed: true, HasDriver: true,
			HardwareID: `PCI\VEN_10DE&DEV_2504&SUBSYS_88D61043&REV_A1`, CatalogQuery: `PCI\VEN_10DE&DEV_2504`,
			DriverPackage: &model.DriverPackage{DriverName: "oem32.inf", OriginalName: "nv_dispi.inf", Provider: "NVIDIA", Version: "32.0.15.6094", Date: "2025-01-20", Signer: whcp, InStore: true},
		},
		{
			InstanceID: `SCSI\DISK&VEN_NVME&PROD_SAMSUNG_980_PRO_1TB\5&2B3C4D5E&0&000000`,
			Name:       "Samsung SSD 980 PRO 1TB", Class: "DiskDrive", ClassGUID: "{4d36e967-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "(Standard disk drives)", Status: "Started",
			DriverInf: "disk.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `SCSI\DISK&VEN_NVME&PROD_SAMSUNG_980_PRO_1TB`, Notes: nil,
		},
		{
			InstanceID: `SCSI\DISK&VEN_ATA&PROD_SAMSUNG_SSD_870_EVO\5&2B3C4D5E&0&010000`,
			Name:       "Samsung SSD 870 EVO 1TB", Class: "DiskDrive", ClassGUID: "{4d36e967-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "(Standard disk drives)", Status: "Started",
			DriverInf: "disk.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `SCSI\DISK&VEN_ATA&PROD_SAMSUNG_SSD_870_EVO`,
		},
		{
			InstanceID: `PCI\VEN_144D&DEV_A80A&SUBSYS_A801144D&REV_00\4&3C4D5E6F&0&00E0`,
			Name:       "Standard NVM Express Controller", Class: "SCSIAdapter", ClassGUID: "{4d36e97b-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "Microsoft", Status: "Started",
			DriverInf: "stornvme.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `PCI\VEN_144D&DEV_A80A&SUBSYS_A801144D&REV_00`,
		},
		{
			InstanceID: `PCI\VEN_1022&DEV_7901&SUBSYS_86751043&REV_51\4&3C4D5E6F&0&00A9`,
			Name:       "Standard SATA AHCI Controller", Class: "HDC", ClassGUID: "{4d36e96a-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "Microsoft", Status: "Started",
			DriverInf: "mshdc.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `PCI\VEN_1022&DEV_7901&SUBSYS_86751043&REV_51`,
		},
		{
			InstanceID: `USB\ROOT_HUB30\4&1F2E3D4C&0&0`,
			Name:       "USB Root Hub (USB 3.0)", Class: "USB", ClassGUID: "{36fc9e60-c465-11cf-8056-444553540000}",
			Manufacturer: "Microsoft", Status: "Started",
			DriverInf: "usbhub3.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `USB\ROOT_HUB30`,
		},
		{
			InstanceID: `USB\VID_046D&PID_C52B\5&2A3B4C5D&0&4`,
			Name:       "USB Composite Device", Class: "USB", ClassGUID: "{36fc9e60-c465-11cf-8056-444553540000}",
			Manufacturer: "(Standard USB Host Controller)", Status: "Started",
			DriverInf: "usb.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `USB\VID_046D&PID_C52B`,
		},
		{
			InstanceID: `USB\VID_046D&PID_C52B&MI_00\6&1A2B3C4D&0&0000`,
			Name:       "USB Input Device", Class: "HIDClass", ClassGUID: "{745a17a0-74d3-11d0-b6fe-00a0c90f57da}",
			Manufacturer: "Microsoft", Status: "Started",
			DriverInf: "input.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `USB\VID_046D&PID_C52B&MI_00`,
		},
		{
			InstanceID: `DISPLAY\GSM5B7F\5&3C4D5E6F&0&UID4352`,
			Name:       "Generic PnP Monitor", Class: "Monitor", ClassGUID: "{4d36e96e-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "(Standard monitor types)", Status: "Started",
			DriverInf: "monitor.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `DISPLAY\GSM5B7F`,
		},
		{
			InstanceID: `USB\VID_0BDA&PID_8771\5&4D5E6F70&0&3`,
			Name:       "Realtek Bluetooth Adapter", Class: "Bluetooth", ClassGUID: "{e0cbf06c-cd8b-4647-bb8a-263b43f0f974}",
			Manufacturer: "Realtek", Status: "Started",
			DriverInf: "oem47.inf", DriverVersion: "1.8.1030.3010", DriverDate: "2024-06-11",
			DriverProvider: "Realtek Semiconductor Corp.", DriverSigner: whcp, Signed: true, HasDriver: true,
			HardwareID: `USB\VID_0BDA&PID_8771`, CatalogQuery: `USB\VID_0BDA&PID_8771`,
			DriverPackage: &model.DriverPackage{DriverName: "oem47.inf", OriginalName: "rtkbtfilter.inf", Provider: "Realtek Semiconductor Corp.", Version: "1.8.1030.3010", Date: "2024-06-11", Signer: whcp, InStore: true},
		},
		{
			InstanceID: `ACPI\MSFT0101\1`,
			Name:       "Trusted Platform Module 2.0", Class: "SecurityDevices", ClassGUID: "{d94ee5d8-d189-4994-83d2-f68d7d41b0e6}",
			Manufacturer: "Microsoft", Status: "Started",
			DriverInf: "tpm.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `ACPI\MSFT0101`,
		},
		{
			InstanceID: `PCI\VEN_1022&DEV_1487&SUBSYS_86751043&REV_00\4&3C4D5E6F&0&0441`,
			Name:       "High Definition Audio Controller", Class: "System", ClassGUID: "{4d36e97d-e325-11ce-bfc1-08002be10318}",
			Manufacturer: "Microsoft", Status: "Started",
			DriverInf: "hdaudbus.inf", DriverVersion: "10.0.26100.1", DriverDate: "2006-06-21",
			DriverProvider: "Microsoft", DriverSigner: msSigner, Signed: true, HasDriver: true,
			HardwareID: `PCI\VEN_1022&DEV_1487&SUBSYS_86751043&REV_00`,
		},
	}
	rep.Devices = devices

	// Hidden system/software nodes, so the "N system nodes hidden" counts match
	// a realistic machine. They are never shown in the lists.
	for i := 0; i < 142; i++ {
		rep.Devices = append(rep.Devices, model.Device{
			InstanceID: fmt.Sprintf("SWD\\DEMO\\%04d", i), Name: "System node", Class: "System",
			Status: "Started", Internal: true, State: model.StateOK,
		})
	}

	// Demo catalog updates carry placeholder download details on the reserved
	// .invalid TLD: the install path stays exercisable from the mock UI but can
	// never contact a real host.
	for i := range rep.Devices {
		u := rep.Devices[i].Update
		if u != nil && u.Source == model.SourceCatalog {
			u.URL = "https://downloads.example.invalid/windows-drivers-demo/" + u.UpdateID + ".cab"
			u.Digest = "AAAAAAAAAAAAAAAAAAAAAAAAAAA="
			u.FileName = u.UpdateID + ".cab"
		}
	}
	finalize(rep)
	return rep
}

// finalize computes device states and statistics the same way the scanner's
// report assembly does.
func finalize(rep *model.Report) {
	for i := range rep.Devices {
		d := &rep.Devices[i]
		if d.Internal && !d.Synthetic {
			continue
		}
		d.HasProblem = d.ProblemCode > 0
		d.Missing = d.ProblemCode == 28 || (d.HasProblem && !d.HasDriver)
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
	}
	rep.SortDevices()
	rep.CountActions()
}
