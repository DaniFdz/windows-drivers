package model

import "testing"

func TestOSInfoBuildNumber(t *testing.T) {
	cases := []struct {
		os   OSInfo
		want int
	}{
		{OSInfo{Build: "26100"}, 26100},
		{OSInfo{Build: " 22631 ", Version: "10.0.22631"}, 22631},
		{OSInfo{Version: "10.0.19045"}, 19045},      // no explicit build: fall back to version
		{OSInfo{Version: "10.0.26100.1742"}, 26100}, // ignore the revision (UBR) part
		{OSInfo{Version: "22631.4169"}, 22631},      // build.revision
		{OSInfo{Version: "junk"}, 0},
		{OSInfo{Build: "not-a-number"}, 0},
		{OSInfo{}, 0},
	}
	for _, c := range cases {
		if got := c.os.BuildNumber(); got != c.want {
			t.Errorf("BuildNumber(%+v) = %d, want %d", c.os, got, c.want)
		}
	}
}

func TestOSInfoWindows11AndMarketingVersion(t *testing.T) {
	cases := []struct {
		os    OSInfo
		build int
		win11 bool
		mkt   int
	}{
		{OSInfo{Build: "26100", DisplayVersion: "24H2"}, 26100, true, 242},
		{OSInfo{Build: "22631", DisplayVersion: "23H2"}, 22631, true, 232},
		{OSInfo{Build: "22621", DisplayVersion: "22H2"}, 22621, true, 222},
		{OSInfo{Build: "19045", DisplayVersion: "22H2"}, 19045, false, 222},
		{OSInfo{Build: "22000"}, 22000, true, 211},
		{OSInfo{Build: "22621"}, 22621, true, 221},
		{OSInfo{Build: "26100"}, 26100, true, 240},
		{OSInfo{Build: "26200"}, 26200, true, 250},
		{OSInfo{Build: "26300"}, 26300, true, 262},
		{OSInfo{Build: "26300", DisplayVersion: "garbage"}, 26300, true, 262}, // fall back to build
		{OSInfo{Build: "17763", DisplayVersion: "1809"}, 17763, false, 0},
		{OSInfo{Version: "10.0.26100.1742"}, 26100, true, 240}, // build from version string
	}
	for _, c := range cases {
		if got := c.os.BuildNumber(); got != c.build {
			t.Errorf("%+v BuildNumber = %d, want %d", c.os, got, c.build)
		}
		if got := c.os.IsWindows11(); got != c.win11 {
			t.Errorf("%+v IsWindows11 = %v, want %v", c.os, got, c.win11)
		}
		if got := c.os.MarketingVersion(); got != c.mkt {
			t.Errorf("%+v MarketingVersion = %d, want %d", c.os, got, c.mkt)
		}
	}
}

func TestOSInfoArchitecture(t *testing.T) {
	cases := []struct {
		arch string
		is64 bool
		code string
	}{
		{"64-bit", true, "x64"},
		{"32-bit", false, "x86"},
		{"", false, "x86"},
		{"ARM 64-bit", true, "arm64"},
		{"ARM", false, "arm64"},
	}
	for _, c := range cases {
		o := OSInfo{Arch: c.arch}
		if got := o.Is64Bit(); got != c.is64 {
			t.Errorf("Is64Bit(%q) = %v, want %v", c.arch, got, c.is64)
		}
		if got := o.ArchCode(); got != c.code {
			t.Errorf("ArchCode(%q) = %q, want %q", c.arch, got, c.code)
		}
	}
}

func TestDeviceActionable(t *testing.T) {
	cases := []struct {
		d    Device
		want bool
	}{
		{Device{State: StateOK}, false},
		{Device{State: StateMissing, Missing: true}, true},
		{Device{State: StateOutdated, Outdated: true}, true},
		{Device{State: StateProblem, HasProblem: true}, true},
		{Device{State: StateOK, Internal: true}, false},
	}
	for _, c := range cases {
		if got := c.d.Actionable(); got != c.want {
			t.Errorf("Actionable(%+v) = %v, want %v", c.d, got, c.want)
		}
	}
}

func TestCountActionsExcludesInternalNodes(t *testing.T) {
	r := &Report{Devices: []Device{
		{InstanceID: "ok", Name: "ok", State: StateOK},
		{InstanceID: "outdated-cat", State: StateOutdated, Outdated: true, Update: &AvailableUpdate{Source: SourceCatalog}},
		{InstanceID: "outdated-wu", State: StateOutdated, Outdated: true, Update: &AvailableUpdate{Source: SourceWindowsUpdate}},
		{InstanceID: "missing", State: StateMissing, Missing: true, HasProblem: true},
		{InstanceID: "problem", State: StateProblem, HasProblem: true},
		{InstanceID: "hidden", State: StateOK, Internal: true},
		{InstanceID: "hidden-broken", State: StateProblem, Internal: true, HasProblem: true, Outdated: true},
		{InstanceID: "wu-row", State: StateOutdated, Outdated: true, Synthetic: true, Update: &AvailableUpdate{Source: SourceWindowsUpdate}},
	}}
	r.CountActions()
	want := Stats{
		Total: 5, Internal: 2, Rows: 6,
		OK: 1, Outdated: 3, Missing: 1, Problems: 2, NeedsAction: 5,
		Updates: 3, WUUpdates: 2, CatUpdates: 1,
	}
	if r.Stats != want {
		t.Errorf("stats = %+v\nwant    %+v", r.Stats, want)
	}
}

func TestSortDevicesPriorityClassAndStability(t *testing.T) {
	in := []Device{
		{InstanceID: "p1", Name: "Zeta", Class: "Net", State: StateOK},
		{InstanceID: "p2", Name: "Hidden", Class: "System", State: StateOK, Internal: true},
		{InstanceID: "p3", Name: "Beta", Class: "Net", State: StateProblem, HasProblem: true},
		{InstanceID: "p4", Name: "Gamma", Class: "Display", State: StateOutdated, Outdated: true},
		{InstanceID: "p5", Name: "alpha", Class: "display", State: StateOutdated, Outdated: true},
		{InstanceID: "p6", Name: "Webcam", Class: "Camera", State: StateMissing, Missing: true},
		{InstanceID: "p7", Name: "Audio", Class: "MEDIA", State: StateMissing, Missing: true},
		{InstanceID: "p8", Name: "alpha", Class: "Net", State: StateOK},
		{InstanceID: "p9", Name: "Delta", Class: "NET", State: StateOutdated, Outdated: true},
		{InstanceID: "p10", Name: "ZZZ", Class: "Windows Update", State: StateOutdated, Synthetic: true, Outdated: true},
		{InstanceID: "p11", Name: "Same", Class: "Audio", State: StateOK},
		{InstanceID: "p12", Name: "same", Class: "audio", State: StateOK},
	}
	r := &Report{Devices: append([]Device(nil), in...)}
	r.SortDevices()
	// missing (class order), outdated (class, name), problem, then OK/internal
	// (class, name) with equal keys kept in input order.
	wantOrder := []string{"p6", "p7", "p5", "p4", "p9", "p10", "p3", "p11", "p12", "p8", "p1", "p2"}
	for i, want := range wantOrder {
		if got := r.Devices[i].InstanceID; got != want {
			gotOrder := make([]string, len(r.Devices))
			for j := range r.Devices {
				gotOrder[j] = r.Devices[j].InstanceID
			}
			t.Fatalf("order = %v, want %v", gotOrder, wantOrder)
		}
	}
	// Also verify a second sort is a no-op (stable).
	before := append([]Device(nil), r.Devices...)
	r.SortDevices()
	for i := range before {
		if before[i].InstanceID != r.Devices[i].InstanceID {
			t.Fatalf("second sort changed order at %d", i)
		}
	}
}
