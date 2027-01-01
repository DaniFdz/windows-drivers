package pnputil

import (
	"errors"
	"strings"
	"testing"
)

func TestParseDevicesBOMQuotingAndAliases(t *testing.T) {
	csv := "\xEF\xBB\xBF" +
		"Instance ID,Device Description,Class Name,Class GUID,Manufacturer Name,Status,Problem Code,Problem Status,Driver Name,Extension Driver Names\r\n" +
		`"ACPI\PNP0501\0","Communications Port (COM1)",Ports,"{4d36e978-e325-11ce-bfc1-08002be10318}","(Standard port types)",Disabled,,,,` + "\r\n" +
		`"USB\VID_1111&PID_2222\1","Demo, ""Quoted"" Device",USB,"{36fc9e60-c465-11cf-8056-444553540000}",Contoso,Problem,31,3221225985,oem9.inf,"ext1.inf;ext2.inf"` + "\r\n" +
		`,,Net,,,Started,,,,` + "\r\n" + // empty instance: skipped
		`"PCI\VEN_AAAA&DEV_BBBB\2",Short Row` + "\r\n" // missing trailing columns
	rows, err := ParseDevices([]byte(csv))
	if err != nil {
		t.Fatalf("ParseDevices: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3: %+v", len(rows), rows)
	}
	com := rows[0]
	if com.InstanceID != `ACPI\PNP0501\0` || com.Status != "Disabled" || com.ProblemCode != 0 || com.DriverName != "" || com.Description != "Communications Port (COM1)" {
		t.Errorf("disabled row = %+v", com)
	}
	usb := rows[1]
	if usb.Description != `Demo, "Quoted" Device` || usb.ProblemCode != 31 || usb.ProblemStatus != 3221225985 || usb.DriverName != "oem9.inf" {
		t.Errorf("quoted row = %+v", usb)
	}
	if usb.ExtensionNames != "ext1.inf;ext2.inf" {
		t.Errorf("extension names = %q", usb.ExtensionNames)
	}
	short := rows[2]
	if short.InstanceID != `PCI\VEN_AAAA&DEV_BBBB\2` || short.Description != "Short Row" || short.ClassName != "" || short.Status != "" || short.ProblemCode != 0 {
		t.Errorf("short row = %+v", short)
	}
}

func TestParseDevicesErrors(t *testing.T) {
	if _, err := ParseDevices(nil); err == nil || !strings.Contains(err.Error(), "empty CSV") {
		t.Errorf("empty input err = %v", err)
	}
	if _, err := ParseDevices([]byte("Foo,Bar\n1,2\n")); err == nil || !strings.Contains(err.Error(), "unexpected header") {
		t.Errorf("bad header err = %v", err)
	}
}

func TestParsePackagesBOMAndAliases(t *testing.T) {
	csv := "\xEF\xBB\xBF" +
		"Driver Name,Original Name,Provider Name,Class Name,Driver Version,Signer Name\r\n" +
		`oem21.inf,amduw23g.inf,Advanced Micro Devices,Display,"08/21/2025 25.30.0.1",Microsoft Windows Hardware Compatibility Publisher` + "\r\n" +
		`oem22.inf,net.inf,Contoso,Net,"2025-08-21 25.30.0.2",Contoso` + "\r\n" +
		`oem23.inf,old.inf,Contoso,Net,"5/3/2024",Contoso` + "\r\n" +
		`,,skip me,,,,` + "\r\n"
	rows, err := ParsePackages([]byte(csv))
	if err != nil {
		t.Fatalf("ParsePackages: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3: %+v", len(rows), rows)
	}
	if rows[0].DriverName != "oem21.inf" || rows[0].OriginalName != "amduw23g.inf" || rows[0].Date != "2025-08-21" ||
		rows[0].Version != "25.30.0.1" || rows[0].ClassName != "Display" || rows[0].Provider != "Advanced Micro Devices" {
		t.Errorf("row 0 = %+v", rows[0])
	}
	if rows[1].Date != "2025-08-21" || rows[1].Version != "25.30.0.2" {
		t.Errorf("ISO date row = %+v", rows[1])
	}
	if rows[2].Date != "2024-05-03" || rows[2].Version != "" {
		t.Errorf("date-only row = %+v", rows[2])
	}
	if _, err := ParsePackages([]byte("OnlyOne\nvalue\n")); err == nil {
		t.Errorf("expected an error for a missing DriverVersion column")
	}
	if _, err := ParsePackages(nil); err == nil {
		t.Errorf("expected an error for empty input")
	}
}

func TestSplitDriverVersionDateEdgeCases(t *testing.T) {
	cases := []struct {
		in   string
		date string
		ver  string
	}{
		{"08/21/2025 25.30.0.1", "2025-08-21", "25.30.0.1"},
		{"2025-08-21 25.30.0.1", "2025-08-21", "25.30.0.1"},
		{"2025-08-21", "2025-08-21", ""},
		{"08/21/2025", "2025-08-21", ""},
		{"25.30.0.1", "", "25.30.0.1"},
		{"garbage 1.2", "", "garbage 1.2"},
		{"", "", ""},
	}
	for _, c := range cases {
		date, ver := SplitDriverVersionDate(c.in)
		if date != c.date || ver != c.ver {
			t.Errorf("SplitDriverVersionDate(%q) = %q,%q want %q,%q", c.in, date, ver, c.date, c.ver)
		}
	}
}

func TestPackagesToModel(t *testing.T) {
	rows := []PackageRow{{
		DriverName: "oem21.inf", OriginalName: "amduw23g.inf", Provider: "AMD", ClassName: "Display",
		ClassGUID: "{guid}", Version: "25.30.0.1", Date: "2025-08-21", Signer: "WHCP", Attributes: "CatalogAttributes",
	}}
	out := PackagesToModel(rows)
	if len(out) != 1 {
		t.Fatalf("out = %+v", out)
	}
	p := out[0]
	if p.DriverName != "oem21.inf" || p.OriginalName != "amduw23g.inf" || p.Provider != "AMD" || p.ClassName != "Display" ||
		p.ClassGUID != "{guid}" || p.Version != "25.30.0.1" || p.Date != "2025-08-21" || p.Signer != "WHCP" ||
		p.Attributes != "CatalogAttributes" || !p.InStore {
		t.Errorf("package = %+v", p)
	}
	if got := PackagesToModel(nil); got == nil || len(got) != 0 {
		t.Errorf("PackagesToModel(nil) = %#v, want empty non-nil slice", got)
	}
}

func TestExitCodeAndASCIIConsole(t *testing.T) {
	if got := ExitCode(errors.New("plain error")); got != -1 {
		t.Errorf("ExitCode(plain) = %d, want -1", got)
	}
	if got := ExitCode(nil); got != -1 {
		t.Errorf("ExitCode(nil) = %d, want -1", got)
	}
	if got := decodeConsole([]byte("Device Description\r\n")); got != "Device Description\r\n" {
		t.Errorf("decodeConsole ASCII = %q", got)
	}
}
