package vercmp

import "testing"

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.1146.2.576", "1.927.0.202", 1},
		{"32.0.15.6094", "32.0.15.4000", 1},
		{"32.0.15.6094", "32.0.15.6094", 0},
		{"10.74.1128.2024", "10.79.50.1003", -1},
		{"1168.20.50.2024", "10.79.50.1003", 1},
		{"1.2", "1.2.0.0", 0},
		{"", "1.0", -1},
		{"v1.2.3", "1.2.3", 0},
		{"10.0.26100.10248", "10.0.26100.9974", 1},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestSchemeDiffers(t *testing.T) {
	if !SchemeDiffers("10.79.50.1003", "1168.20.50.2024") {
		t.Error("expected 10.x and 1168.x schemes to differ")
	}
	if SchemeDiffers("3.4.0.1304", "3.7.2.1476") {
		t.Error("expected 3.4 and 3.7 to share a scheme")
	}
	if SchemeDiffers("6.0.9600.1", "6.0.9827.1") {
		t.Error("expected 6.0.x versions to share a scheme")
	}
}

func TestParseDate(t *testing.T) {
	for _, s := range []string{"2025-04-25", "4/25/2025", "25/04/2025", "2025-04-25 00:00:00"} {
		got := FormatDate(s)
		if got != "2025-04-25" {
			t.Errorf("FormatDate(%q)=%q want 2025-04-25", s, got)
		}
	}
	// US-formatted catalog dates: 10/2/2025 is 2 October 2025.
	if got := FormatDate("10/2/2025"); got != "2025-10-02" {
		t.Errorf("FormatDate(10/2/2025)=%q", got)
	}
	if got := FormatDate("2/11/2026"); got != "2026-02-11" {
		t.Errorf("FormatDate(2/11/2026)=%q", got)
	}
}

func TestIsNewer(t *testing.T) {
	if newer, why := IsNewer("1.2.3.4", "2023-01-10", "1.3.0.0", "2024-06-01"); !newer {
		t.Errorf("expected 1.3.0.0 to be newer: %q", why)
	}
	if newer, _ := IsNewer("32.0.15.6094", "2025-01-20", "32.0.15.4000", "2025-06-01"); newer {
		t.Error("32.0.15.4000 must not be newer than 32.0.15.6094")
	}
	if newer, _ := IsNewer("2.0.0.0", "2025-01-01", "2.0.0.0", "2025-03-01"); newer {
		t.Error("same version must not be reported as newer, even with a later date")
	}
	// Different numbering scheme, catalog release much later → newer by date.
	newer, why := IsNewer("1168.20.50.2024", "2024-11-05", "10.79.50.1003", "2025-10-02")
	if !newer {
		t.Errorf("expected date-based update for the different scheme: %s", why)
	}
	// Different scheme but only a few days later → not newer.
	if newer, _ := IsNewer("1168.20.50.2024", "2025-09-25", "10.79.50.1003", "2025-10-02"); newer {
		t.Error("date fallback must require at least 30 days")
	}
	if newer, _ := IsNewer("", "", "1.0.0.0", "2024-01-01"); !newer {
		t.Error("no installed driver: any candidate is newer")
	}
	// A placeholder version ("n/a") can never be shown to be newer.
	if newer, _ := IsNewer("1.0.0.16", "2026-07-07", "n/a", "2024-07-31"); newer {
		t.Error("an unparsable candidate version must not be reported as newer")
	}
	if newer, _ := IsNewer("", "", "n/a", "2024-07-31"); newer {
		t.Error("an unparsable candidate version must not be newer even without an installed driver")
	}
}
