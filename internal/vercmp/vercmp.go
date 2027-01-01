// Package vercmp compares driver versions and dates the way a driver updater
// needs to: numeric, dot-separated parts, with a guarded release-date fallback
// for vendors that publish under a different versioning scheme in the
// Microsoft Update Catalog than the package installed from the OEM.
package vercmp

import (
	"strconv"
	"strings"
	"time"
)

// Parts splits a driver version such as "32.0.16.2147" or "1.1146.2.576" into
// its numeric components. Missing parts are zero. A leading non-numeric token
// makes the whole version unparsable and yields nil.
func Parts(v string) []int {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	// Strip common decorations ("v", parentheses).
	v = strings.TrimLeft(v, "vV ")
	v = strings.Trim(v, "() ")
	if v == "" {
		return nil
	}
	fields := strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == ',' || r == '-' })
	out := make([]int, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		// Keep the leading digits; a version part such as "2147a" counts as 2147.
		end := 0
		for end < len(f) && f[end] >= '0' && f[end] <= '9' {
			end++
		}
		if end == 0 {
			return nil
		}
		n, err := strconv.Atoi(f[:end])
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Parsable reports whether a version string has numeric dot-separated parts.
func Parsable(v string) bool { return Parts(v) != nil }

// Compare returns -1 if a < b, 0 if equal and 1 if a > b. Non-parsable
// versions compare equal only when the strings are identical.
func Compare(a, b string) int {
	pa, pb := Parts(a), Parts(b)
	if pa == nil || pb == nil {
		if strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) {
			return 0
		}
		if strings.TrimSpace(a) < strings.TrimSpace(b) {
			return -1
		}
		return 1
	}
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

// SchemeDiffers reports whether two versions look like they come from different
// numbering schemes (for example Realtek's "10.79.50.1003" catalog packages vs
// an OEM "1168.25.50.2025"). Only the first component is checked, with a wide
// margin so ordinary major bumps (6.x → 7.x) are not mistaken for a change of
// scheme.
func SchemeDiffers(a, b string) bool {
	pa, pb := Parts(a), Parts(b)
	if pa == nil || pb == nil {
		return false
	}
	hi, lo := pa[0], pb[0]
	if hi < lo {
		hi, lo = lo, hi
	}
	if lo == 0 {
		return false
	}
	return hi >= 4*lo && hi >= 100
}

// ParseDate accepts the date formats the catalog and Windows use:
// "2006-01-02", "1/2/2006" (US, catalog), "2/1/2006" fallback when the first
// number cannot be a month, and "20060102".
func ParseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	// Drop a trailing time part ("2025-04-25 00:00:00").
	if i := strings.IndexAny(s, " T"); i > 0 {
		if len(s) > 10 && strings.Contains(s[:i], "-") && len(s[:i]) == 10 {
			s = s[:i]
		}
	}
	for _, layout := range []string{"2006-01-02", "1/2/2006", "2006/01/02", "20060102", "01/02/2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	// Day-first ("25/04/2025") when month-first failed.
	for _, layout := range []string{"2/1/2006", "02/01/2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// FormatDate renders a date in the canonical YYYY-MM-DD form.
func FormatDate(s string) string {
	if t, ok := ParseDate(s); ok {
		return t.Format("2006-01-02")
	}
	return strings.TrimSpace(s)
}

// DaysNewer returns how many days later b is than a (negative if earlier).
// Unknown dates count as zero difference.
func DaysNewer(a, b string) int {
	ta, oka := ParseDate(a)
	tb, okb := ParseDate(b)
	if !oka || !okb {
		return 0
	}
	return int(tb.Sub(ta).Hours() / 24)
}

// IsNewer reports whether the candidate driver supersedes the installed one,
// and why. An empty installed version means no driver is installed, so any
// applicable candidate is newer.
//
// The rules:
//   - same or newer numeric version → newer (unless identical)
//   - numerically lower candidate: only newer when it comes from a different
//     numbering scheme AND is at least 30 days later by release date. This
//     catches catalog packages published under a vendor's other version series
//     without turning every OEM build number into a false positive.
func IsNewer(installedVersion, installedDate, candidateVersion, candidateDate string) (bool, string) {
	if strings.TrimSpace(candidateVersion) == "" && strings.TrimSpace(candidateDate) == "" {
		return false, ""
	}
	// A candidate without a numeric version (for example the catalog's "n/a"
	// placeholder) cannot be shown to be newer.
	if !Parsable(candidateVersion) {
		return false, ""
	}
	installedVersion = strings.TrimSpace(installedVersion)
	if installedVersion == "" {
		return true, "No driver is installed"
	}
	c := Compare(candidateVersion, installedVersion)
	switch {
	case c > 0:
		return true, "Driver version " + candidateVersion + " is newer than the installed " + installedVersion
	case c == 0:
		return false, ""
	}
	if SchemeDiffers(candidateVersion, installedVersion) && DaysNewer(installedDate, candidateDate) >= 30 {
		return true, "The catalog release " + candidateVersion + " (" + FormatDate(candidateDate) +
			") is newer than the installed " + installedVersion + " (" + FormatDate(installedDate) +
			") and uses a different version numbering scheme"
	}
	return false, ""
}
