package vercmp

import (
	"reflect"
	"testing"
)

func TestParts(t *testing.T) {
	cases := []struct {
		in   string
		want []int
	}{
		{"1.2.3", []int{1, 2, 3}},
		{"v1.2.3", []int{1, 2, 3}},
		{"(1.2)", []int{1, 2}},
		{"32.0.16.2147a", []int{32, 0, 16, 2147}},
		{"1,2-3", []int{1, 2, 3}},
		{"1..2", []int{1, 2}},
		{"01.02", []int{1, 2}},
		{"", nil},
		{"   ", nil},
		{"abc", nil},
		{"1.abc", nil},
	}
	for _, c := range cases {
		if got := Parts(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Parts(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestCompareEdgeCases(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2", "1.2.0.0", 0},
		{"01.02", "1.2", 0},
		{"1.0", "1.0.0.1", -1},
		{"1.0.0.1", "1.0", 1},
		{"abc", "abc", 0},
		{"ABC", "abc", 0},
		{"abc", "abd", -1},
		{"1.0", "abc", -1},
		{"abc", "1.0", 1},
		{"", "", 0},
		{"2147a", "2147", 0},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestSchemeDiffersEdgeCases(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"10.79.50.1003", "1168.20.50.2024", true},
		{"1.2.3.4", "250.0.0.1", true},
		{"2.0", "300.0", true},
		{"3.4.0.1304", "3.7.2.1476", false},
		{"6.0.9600.1", "6.0.9827.1", false},
		{"5.0", "24.0", false},  // ordinary major bumps are not a scheme change
		{"0.5", "250.0", false}, // zero major cannot establish a scheme
		{"abc", "300.0", false}, // unparsable
		{"300.0", "abc", false},
		{"", "300.0", false},
	}
	for _, c := range cases {
		if got := SchemeDiffers(c.a, c.b); got != c.want {
			t.Errorf("SchemeDiffers(%q,%q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestParseDateFormatsAndValidation(t *testing.T) {
	valid := map[string]string{
		"2025-04-25":           "2025-04-25",
		"2025-04-25 00:00:00":  "2025-04-25",
		"2025-04-25T10:11:12Z": "2025-04-25",
		"4/25/2025":            "2025-04-25",
		"04/25/2025":           "2025-04-25",
		"25/04/2025":           "2025-04-25",
		"2025/04/25":           "2025-04-25",
		"20250425":             "2025-04-25",
		"10/2/2025":            "2025-10-02",
		" 2025-04-25 ":         "2025-04-25",
	}
	for in, want := range valid {
		tm, ok := ParseDate(in)
		if !ok {
			t.Errorf("ParseDate(%q) failed, want %s", in, want)
			continue
		}
		if got := tm.Format("2006-01-02"); got != want {
			t.Errorf("ParseDate(%q) = %s, want %s", in, got, want)
		}
		if got := FormatDate(in); got != want {
			t.Errorf("FormatDate(%q) = %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"", "   ", "not a date", "13/13/2025", "2025-13-40", "2025-02-30", "99"} {
		if tm, ok := ParseDate(in); ok {
			t.Errorf("ParseDate(%q) = %v, want failure", in, tm)
		}
	}
	if got := FormatDate("garbage"); got != "garbage" {
		t.Errorf("FormatDate(garbage) = %q, want unchanged", got)
	}
	if got := FormatDate("  2025-04-25  "); got != "2025-04-25" {
		t.Errorf("FormatDate trims = %q", got)
	}
}

func TestDaysNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2025-01-01", "2025-01-31", 30},
		{"2025-01-31", "2025-01-01", -30},
		{"2025-01-01", "2025-01-01", 0},
		{"2025-01-01", "not-a-date", 0},
		{"", "2025-01-01", 0},
		{"2024-02-28", "2024-03-01", 2}, // leap year
	}
	for _, c := range cases {
		if got := DaysNewer(c.a, c.b); got != c.want {
			t.Errorf("DaysNewer(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestIsNewerEdgeCases(t *testing.T) {
	if newer, why := IsNewer("1.2", "2024-01-01", "1.2.0.0", "2025-01-01"); newer || why != "" {
		t.Errorf("same version in different formatting: newer=%v why=%q", newer, why)
	}
	if newer, why := IsNewer("1.0.0.0", "2024-01-01", "", ""); newer || why != "" {
		t.Errorf("empty candidate: newer=%v why=%q", newer, why)
	}
	if newer, why := IsNewer("1.0.0.0", "2024-01-01", "", "2025-01-01"); newer {
		t.Errorf("date-only candidate must not be newer: %q", why)
	}
	// Boundary of the 30-day rule for a different numbering scheme.
	if newer, _ := IsNewer("1168.20.50.2024", "2025-01-01", "10.79.50.1003", "2025-01-31"); !newer {
		t.Error("exactly 30 days later with a different scheme should be newer")
	}
	if newer, _ := IsNewer("1168.20.50.2024", "2025-01-02", "10.79.50.1003", "2025-01-31"); newer {
		t.Error("29 days later with a different scheme must not be newer")
	}
	// Different scheme without an installed date cannot use the fallback.
	if newer, _ := IsNewer("1168.20.50.2024", "", "10.79.50.1003", "2025-10-02"); newer {
		t.Error("missing installed date must disable the date fallback")
	}
	// Same scheme and lower version is never newer, even much later.
	if newer, _ := IsNewer("6.0.9827.1", "2025-01-01", "6.0.9600.1", "2026-01-01"); newer {
		t.Error("same scheme lower version must not be newer")
	}
	newer, why := IsNewer("1.0.0.0", "2024-01-01", "1.1.0.0", "2024-02-01")
	if !newer || why == "" {
		t.Errorf("expected newer with a reason, got %v %q", newer, why)
	}
}
