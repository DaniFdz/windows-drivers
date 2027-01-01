package scan

import (
	"testing"

	"github.com/DaniFdz/windows-drivers/internal/model"
)

func TestIsSystemNode(t *testing.T) {
	cases := []struct {
		name string
		d    model.Device
		want bool
	}{
		{"audio endpoint", model.Device{Class: "AudioEndpoint", InstanceID: `SWD\MMDEVAPI\{x}`, DriverProvider: "Microsoft"}, true},
		{"processor node", model.Device{Class: "Processor", InstanceID: `ACPI\GENUINEINTEL_-_INTEL64_FAMILY_6\0`, DriverProvider: "Microsoft"}, true},
		{"MS system PCI", model.Device{Class: "System", InstanceID: `PCI\VEN_8086&DEV_1234\3&1`, DriverProvider: "Microsoft"}, true},
		{"third-party chipset", model.Device{Class: "System", InstanceID: `PCI\VEN_1022&DEV_1234\3&1`, DriverProvider: "Advanced Micro Devices"}, false},
		{"MS root", model.Device{Class: "System", InstanceID: `ROOT\COMPOSITEBUS\0000`, DriverProvider: "Microsoft"}, true},
		{"third-party root", model.Device{Class: "System", InstanceID: `ROOT\DEMO\0000`, DriverProvider: "Contoso"}, false},
		{"swd net", model.Device{Class: "Net", InstanceID: `SWD\NET\{x}`, DriverProvider: "Contoso"}, true},
		{"BT adapter", model.Device{Class: "Bluetooth", InstanceID: `USB\VID_1234&PID_5678&MI_00\7&1`, DriverProvider: "Fabrikam"}, false},
		{"BT LE child", model.Device{Class: "Bluetooth", InstanceID: `BTHLEDEVICE\{00001812}\9&1`, DriverProvider: "Microsoft"}, true},
		{"HID child MS", model.Device{Class: "HIDClass", InstanceID: `HID\VID_1234&PID_5678&MI_00\8&1`, DriverProvider: "Microsoft"}, true},
		{"USB input", model.Device{Class: "HIDClass", InstanceID: `USB\VID_1234&PID_5678&MI_00\7&1`, DriverProvider: "Microsoft"}, false},
		{"wifi direct virtual", model.Device{Class: "Net", InstanceID: `{5D624F94-8850-40C3-A3FA-A4FD2080BAF3}\VWIFIMP_WFD\7&1`, DriverProvider: "Microsoft"}, true},
		{"unknown no driver", model.Device{Class: "Unknown", InstanceID: `BTHENUM\{9B26D8C0}\x`, DriverProvider: ""}, true},
		{"outdated SWD stays visible", model.Device{Class: "Net", InstanceID: `SWD\NET\{x}`, DriverProvider: "Microsoft", Outdated: true, State: model.StateOutdated}, false},
		{"missing unknown stays visible", model.Device{Class: "Unknown", InstanceID: `USB\VID_1234&PID_5678\1`, Missing: true, HasProblem: true, ProblemCode: 28, State: model.StateMissing}, false},
		{"synthetic", model.Device{Synthetic: true, State: model.StateOutdated}, false},
	}
	for _, c := range cases {
		if got := IsSystemNode(&c.d); got != c.want {
			t.Errorf("%s: IsSystemNode=%v want %v", c.name, got, c.want)
		}
	}
}

func TestDeriveCatalogQuery(t *testing.T) {
	cases := []struct{ inst, want string }{
		{`PCI\VEN_10EE&DEV_1001&SUBSYS_12345678&REV_01\4&11223344&0&0019`, `PCI\VEN_10EE&DEV_1001`},
		{`USB\VID_1234&PID_5678&MI_00\7&11223344&0&0000`, `USB\VID_1234&PID_5678`},
		{`HDAUDIO\FUNC_01&VEN_1234&DEV_5678&SUBSYS_12345678&REV_1000\5&11223344&0&0001`, `HDAUDIO\FUNC_01&VEN_1234&DEV_5678`},
		{`ACPI\DEMO0001\0`, `ACPI\DEMO0001`},
		{`ACPI\PNP0C02\0`, ``},
		{`HID\VID_1234&PID_5678&MI_00\8&11223344&0&0000`, `HID\VID_1234&PID_5678`},
		{`SWD\MMDEVAPI\{0.0.0.00000000}.{11111111-2222-3333-4444-555555555555}`, ``},
		{`BTHLEDEVICE\{00001812-0000-1000-8000-00805F9B34FB}_DEV_VID&001234_PID&5678\9&1&0&0029`, ``},
		{`STORAGE\VOLUME\{11111111-2222-3333-4444-555555555555}#0000000000000001`, ``},
		{`SCSI\DISK&VEN_NVME&PROD_DEMO_SSD_1TB\7&11223344&0&000000`, ``},
	}
	for _, c := range cases {
		if got := DeriveCatalogQuery(c.inst); got != c.want {
			t.Errorf("DeriveCatalogQuery(%q) = %q, want %q", c.inst, got, c.want)
		}
	}
}

func TestHWIDMatches(t *testing.T) {
	yes := []struct{ driver, inst string }{
		{`usb\vid_1234&pid_5678&mi_01`, `USB\VID_1234&PID_5678&MI_01\7&1234567&0&0001`},
		{`USB\VID_1234&PID_5678&MI_00`, `USB\VID_1234&PID_5678&MI_00\7&1234567&0&0000`},
		{`USB\VID_1234&PID_5678`, `USB\VID_1234&PID_5678&MI_00\7&1234567&0&0000`},
		{`PCI\VEN_10EC&DEV_8168`, `PCI\VEN_10EC&DEV_8168&SUBSYS_12345678&REV_15\01000000684CE00000`},
		{`usb\vid_1234&pid_5678&mi_01, usb\vid_1234&pid_5678`, `USB\VID_1234&PID_5678&MI_01\7&1234567&0&0001`},
	}
	for _, c := range yes {
		if !HWIDMatches(c.driver, c.inst) {
			t.Errorf("expected %q to match %q", c.driver, c.inst)
		}
	}
	no := []struct{ driver, inst string }{
		{`usb\vid_1234&pid_5678&mi_02`, `USB\VID_1234&PID_5678&MI_01\7&1234567&0&0001`},
		{`USB\VID_1234&PID_5678&MI_01`, `USB\VID_1234&PID_5678&MI_00\7&1234567&0&0000`},
		{`PCI\VEN_10EC&DEV_8169`, `PCI\VEN_10EC&DEV_8168&SUBSYS_12345678&REV_15\01000000684CE00000`},
		{``, `USB\VID_1234&PID_5678&MI_00\7&1234567&0&0000`},
	}
	for _, c := range no {
		if HWIDMatches(c.driver, c.inst) {
			t.Errorf("did not expect %q to match %q", c.driver, c.inst)
		}
	}
}

func TestVersionFromTitle(t *testing.T) {
	cases := []struct{ title, want string }{
		{"Contoso USBDevice Driver Update (552.0.0.0)", "552.0.0.0"},
		{"Contoso Display Driver Update (1.2.3.4)", "1.2.3.4"},
		{"Fabrikam - Net - 2.10.720.2022", "2.10.720.2022"},
		{"Some update without version", ""},
	}
	for _, c := range cases {
		if got := VersionFromTitle(c.title); got != c.want {
			t.Errorf("VersionFromTitle(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

func TestProblemForCode(t *testing.T) {
	short, long := ProblemForCode(31)
	if short != "Driver cannot load" || long == "" {
		t.Errorf("code 31: %q %q", short, long)
	}
	if s, l := ProblemForCode(0); s != "" || l != "" {
		t.Errorf("code 0 should be empty, got %q %q", s, l)
	}
	if s, _ := ProblemForCode(28); s != "No driver" {
		t.Errorf("code 28: %q", s)
	}
}

func TestNormalizeProblemCode(t *testing.T) {
	if got := NormalizeProblemCode("Disabled", 0); got != 22 {
		t.Errorf("Disabled with empty code = %d, want 22", got)
	}
	if got := NormalizeProblemCode("Disabled", 10); got != 10 {
		t.Errorf("explicit code must win, got %d", got)
	}
	if got := NormalizeProblemCode("Started", 0); got != 0 {
		t.Errorf("healthy device = %d, want 0", got)
	}
	if got := NormalizeProblemCode("Problem", 31); got != 31 {
		t.Errorf("problem code preserved, got %d", got)
	}
}
