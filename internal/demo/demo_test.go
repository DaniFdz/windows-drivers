package demo

import (
	"strings"
	"testing"

	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/version"
)

func TestReportInvariants(t *testing.T) {
	rep := Report()
	if rep == nil {
		t.Fatal("Report() returned nil")
	}
	if rep.AppVersion != version.Version {
		t.Errorf("AppVersion = %q, want %q", rep.AppVersion, version.Version)
	}
	if rep.OS.BuildNumber() == 0 || rep.OS.Caption == "" || rep.OS.DisplayVersion == "" {
		t.Errorf("OS = %+v", rep.OS)
	}
	if rep.Machine.ComputerName == "" || rep.Machine.CPUName == "" || rep.Machine.MemorySummary == "" ||
		len(rep.Machine.GPUs) == 0 || rep.Machine.RAMBytes == 0 {
		t.Errorf("machine = %+v", rep.Machine)
	}

	seen := map[string]bool{}
	states := map[string]int{}
	codes := map[int]int{}
	hasSynthetic, hasInternal, hasWU, hasCatalog := false, false, false, false
	for i := range rep.Devices {
		d := &rep.Devices[i]
		if d.Name == "" || d.InstanceID == "" || d.Class == "" {
			t.Errorf("device %d is missing identity: %+v", i, *d)
		}
		if seen[d.InstanceID] {
			t.Errorf("duplicate InstanceID %q", d.InstanceID)
		}
		seen[d.InstanceID] = true
		if d.Synthetic {
			hasSynthetic = true
		}
		if d.Internal {
			hasInternal = true
		}
		if d.Internal && !d.Synthetic {
			// Hidden nodes are placeholders; they must never be actionable.
			if d.Actionable() || d.Update != nil {
				t.Errorf("internal node %q must not be actionable", d.Name)
			}
			continue
		}
		// State must agree with the flags the scan pipeline sets.
		wantState := model.StateOK
		switch {
		case d.Missing:
			wantState = model.StateMissing
		case d.Outdated:
			wantState = model.StateOutdated
		case d.HasProblem:
			wantState = model.StateProblem
		}
		if d.State != wantState {
			t.Errorf("%q state = %q, want %q (missing=%v outdated=%v problem=%v)",
				d.Name, d.State, wantState, d.Missing, d.Outdated, d.HasProblem)
		}
		if d.Outdated != (d.Update != nil) {
			t.Errorf("%q outdated=%v but update=%v", d.Name, d.Outdated, d.Update)
		}
		if d.Missing && !d.HasProblem {
			t.Errorf("%q is missing but HasProblem is false", d.Name)
		}
		if d.HasProblem {
			if d.ProblemCode == 0 || d.ProblemShort == "" || d.ProblemText == "" {
				t.Errorf("%q has a problem but incomplete problem text: code=%d short=%q text=%q",
					d.Name, d.ProblemCode, d.ProblemShort, d.ProblemText)
			}
			codes[d.ProblemCode]++
		} else if d.ProblemCode != 0 || d.ProblemText != "" {
			t.Errorf("%q has problem text without a problem: code=%d text=%q", d.Name, d.ProblemCode, d.ProblemText)
		}
		if d.Update != nil {
			u := d.Update
			if u.UpdateID == "" || u.Title == "" || u.Version == "" {
				t.Errorf("%q update is incomplete: %+v", d.Name, *u)
			}
			switch u.Source {
			case model.SourceCatalog:
				hasCatalog = true
				if u.URL == "" || u.Digest == "" || u.FileName == "" {
					t.Errorf("%q catalog update lacks download details: %+v", d.Name, *u)
				}
				if !u.Installable {
					t.Errorf("%q catalog update should be installable in the demo: %+v", d.Name, *u)
				}
			case model.SourceWindowsUpdate:
				hasWU = true
			default:
				t.Errorf("%q has unknown update source %q", d.Name, u.Source)
			}
		}
		states[d.State]++
	}
	for _, want := range []string{model.StateOK, model.StateOutdated, model.StateProblem, model.StateMissing} {
		if states[want] == 0 {
			t.Errorf("demo has no %q device", want)
		}
	}
	for _, code := range []int{28, 31} {
		if codes[code] == 0 {
			t.Errorf("demo has no Code %d device (codes: %v)", code, codes)
		}
	}
	if !hasSynthetic {
		t.Error("demo should include a pending Windows Update row (synthetic device)")
	}
	if !hasInternal {
		t.Error("demo should include hidden internal nodes")
	}
	if !hasWU || !hasCatalog {
		t.Errorf("demo should show both update sources (wu=%v catalog=%v)", hasWU, hasCatalog)
	}

	// Stats must match an independent recomputation from the device list.
	want := model.Stats{}
	for i := range rep.Devices {
		d := &rep.Devices[i]
		if d.Internal && !d.Synthetic {
			want.Internal++
			continue
		}
		want.Rows++
		if !d.Synthetic {
			want.Total++
		}
		if d.Missing {
			want.Missing++
		}
		if d.HasProblem {
			want.Problems++
		}
		switch d.State {
		case model.StateOK:
			want.OK++
		case model.StateOutdated:
			want.Outdated++
		}
		if d.Actionable() {
			want.NeedsAction++
		}
		if d.Update != nil {
			want.Updates++
			switch d.Update.Source {
			case model.SourceWindowsUpdate:
				want.WUUpdates++
			case model.SourceCatalog:
				want.CatUpdates++
			}
		}
	}
	if rep.Stats != want {
		t.Errorf("stats = %+v, recount = %+v", rep.Stats, want)
	}
	// Pinned headline numbers for the demo data (a quick guard against
	// accidental edits to the fixture that break the documentation shots).
	if rep.Stats.Total != 17 || rep.Stats.Rows != 18 || rep.Stats.Missing != 1 || rep.Stats.Problems != 2 ||
		rep.Stats.Outdated != 4 || rep.Stats.OK != 12 || rep.Stats.NeedsAction != 6 ||
		rep.Stats.Updates != 4 || rep.Stats.WUUpdates != 1 || rep.Stats.CatUpdates != 3 {
		t.Errorf("pinned demo stats changed: %+v", rep.Stats)
	}

	// The demo list must already be sorted: actionable first, then by class
	// and name (case-insensitive).
	rank := func(d *model.Device) int {
		switch {
		case d.Internal && !d.Synthetic:
			return 3
		case d.State == model.StateMissing:
			return 0
		case d.State == model.StateOutdated:
			return 1
		case d.State == model.StateProblem:
			return 2
		}
		return 3
	}
	for i := 1; i < len(rep.Devices); i++ {
		a, b := &rep.Devices[i-1], &rep.Devices[i]
		ra, rb := rank(a), rank(b)
		if ra > rb {
			t.Errorf("sort: %q (rank %d) before %q (rank %d)", a.Name, ra, b.Name, rb)
		}
		if ra == rb {
			ca, cb := strings.ToLower(a.Class), strings.ToLower(b.Class)
			na, nb := strings.ToLower(a.Name), strings.ToLower(b.Name)
			if ca > cb || (ca == cb && na > nb) {
				t.Errorf("sort: %q [%s] before %q [%s]", a.Name, a.Class, b.Name, b.Class)
			}
		}
	}
}
