package pnputil

import (
	"os"
	"strings"
	"testing"
)

func TestParseDevices(t *testing.T) {
	b, err := os.ReadFile("../../testdata/devices.csv")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseDevices(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 6 {
		t.Fatalf("want 6 devices, got %d", len(rows))
	}
	var wireless, bt, cam *DeviceRow
	for i := range rows {
		switch rows[i].Description {
		case "Demo Wireless Adapter":
			wireless = &rows[i]
		case "Demo Bluetooth Radio":
			bt = &rows[i]
		case "Demo Camera":
			cam = &rows[i]
		}
	}
	if wireless == nil {
		t.Fatal("Demo Wireless Adapter not found")
	}
	if wireless.ProblemCode != 31 || wireless.Status != "Problem" || wireless.ClassName != "Net" || wireless.DriverName != "oem12.inf" {
		t.Errorf("unexpected wireless row: %+v", *wireless)
	}
	if bt == nil || bt.ClassName != "Bluetooth" || bt.DriverName != "oem13.inf" {
		t.Errorf("unexpected bluetooth row: %+v", bt)
	}
	if cam == nil || cam.ProblemCode != 28 || cam.DriverName != "" {
		t.Errorf("unexpected camera row: %+v", cam)
	}
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.Status]++
	}
	if counts["Started"] != 2 || counts["Problem"] != 2 || counts["Stopped"] != 1 || counts["Disabled"] != 1 {
		t.Errorf("status counts = %v", counts)
	}
}

func TestParsePackages(t *testing.T) {
	b, err := os.ReadFile("../../testdata/drivers.csv")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParsePackages(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("want 3 packages, got %d", len(rows))
	}
	var eth *PackageRow
	for i := range rows {
		if rows[i].DriverName == "oem11.inf" {
			eth = &rows[i]
		}
	}
	if eth == nil {
		t.Fatal("oem11.inf not found")
	}
	if eth.Version != "1168.20.50.2024" || eth.Date != "2025-04-23" {
		t.Errorf("oem11 = %+v", *eth)
	}
	if !strings.EqualFold(eth.Provider, "Contoso") || !strings.EqualFold(eth.OriginalName, "demoeth.inf") {
		t.Errorf("oem11 provider/original = %q / %q", eth.Provider, eth.OriginalName)
	}
	for _, r := range rows {
		if r.Version == "" {
			t.Errorf("package without version: %+v", r)
		}
		if len(r.Date) != 10 {
			t.Errorf("package date not normalized: %q (%s)", r.Date, r.DriverName)
		}
	}
}

func TestSplitDriverVersionDate(t *testing.T) {
	cases := []struct{ in, date, ver string }{
		{"08/21/2025 25.30.0.1", "2025-08-21", "25.30.0.1"},
		{"06/04/2026 5.46.0.0", "2026-06-04", "5.46.0.0"},
		{"2026-01-02 1.2.3.4", "2026-01-02", "1.2.3.4"},
		{"", "", ""},
		{"1.2.3.4", "", "1.2.3.4"},
	}
	for _, c := range cases {
		d, v := SplitDriverVersionDate(c.in)
		if d != c.date || v != c.ver {
			t.Errorf("SplitDriverVersionDate(%q)=(%q,%q) want (%q,%q)", c.in, d, v, c.date, c.ver)
		}
	}
}
