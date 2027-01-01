package repair

import (
	"fmt"
	"strings"
	"testing"

	"github.com/DaniFdz/windows-drivers/internal/model"
)

func TestRecommendNilAndHealthy(t *testing.T) {
	if got := Recommend(nil); got.Kind != "" || got.Label != "" || got.What != "" || len(got.Alts) != 0 {
		t.Errorf("Recommend(nil) = %+v, want zero value", got)
	}
	healthy := &model.Device{Name: "Demo NIC", HasProblem: false, Missing: false, ProblemShort: ""}
	got := Recommend(healthy)
	if got.Kind != "" || got.Label != "Open details" || len(got.Alts) != 0 || got.What != "" {
		t.Errorf("healthy device recommendation = %+v", got)
	}
}

func TestRecommendCodes(t *testing.T) {
	cases := []struct {
		name     string
		dev      model.Device
		kind     string
		label    string
		whatHas  []string
		altKinds []string
	}{
		{
			name: "code 14 restart required",
			dev:  model.Device{HasProblem: true, ProblemCode: 14, ProblemShort: "Restart required", HasDriver: true},
			kind: KindRestartWindows, label: "Restart Windows…",
			whatHas:  []string{"after a restart"},
			altKinds: []string{KindRestartDevice, KindReinstallDevice},
		},
		{
			name: "code 45 restart required",
			dev:  model.Device{HasProblem: true, ProblemCode: 45, ProblemShort: "Restart required", HasDriver: true},
			kind: KindRestartWindows, label: "Restart Windows…",
			whatHas:  []string{"after a restart"},
			altKinds: []string{KindRestartDevice, KindReinstallDevice},
		},
		{
			name: "code 22 disabled",
			dev:  model.Device{HasProblem: true, ProblemCode: 22, ProblemShort: "Device disabled", HasDriver: true},
			kind: KindEnableDevice, label: "Enable device",
			whatHas:  []string{"disabled", "Enabling"},
			altKinds: []string{KindRestartDevice, KindReinstallDevice},
		},
		{
			name: "code 52 signature",
			dev:  model.Device{HasProblem: true, ProblemCode: 52, ProblemShort: "Signature not verified", HasDriver: true},
			kind: "", label: "",
			whatHas:  []string{"digital signature", "Secure Boot"},
			altKinds: []string{KindReinstallDevice},
		},
		{
			name: "code 28 no driver",
			dev:  model.Device{HasProblem: true, Missing: true, ProblemCode: 28, ProblemShort: "No driver", HasDriver: false},
			kind: KindReinstallDevice, label: "Reinstall device",
			whatHas:  []string{"No driver is installed", "scan for hardware changes"},
			altKinds: []string{KindRestartDevice},
		},
		{
			name: "missing without a code",
			dev:  model.Device{HasProblem: true, Missing: true, ProblemCode: 0, ProblemShort: "No driver", HasDriver: false},
			kind: KindReinstallDevice, label: "Reinstall device",
			whatHas:  []string{"No driver is installed"},
			altKinds: []string{KindRestartDevice},
		},
		{
			name: "code 31 generic rebind",
			dev:  model.Device{HasProblem: true, ProblemCode: 31, ProblemShort: "Driver cannot load", HasDriver: true},
			kind: KindReinstallDevice, label: "Reinstall device",
			whatHas:  []string{"Code 31", "Driver cannot load", "binds from scratch"},
			altKinds: []string{KindRestartDevice},
		},
		{
			name: "code 10 generic rebind",
			dev:  model.Device{HasProblem: true, ProblemCode: 10, ProblemShort: "Cannot start", HasDriver: true},
			kind: KindReinstallDevice, label: "Reinstall device",
			whatHas:  []string{"Code 10", "Cannot start"},
			altKinds: []string{KindRestartDevice},
		},
		{
			name: "code 43 generic rebind",
			dev:  model.Device{HasProblem: true, ProblemCode: 43, ProblemShort: "Device stopped", HasDriver: true},
			kind: KindReinstallDevice, label: "Reinstall device",
			whatHas:  []string{"Code 43", "Device stopped"},
			altKinds: []string{KindRestartDevice},
		},
		{
			name: "unknown code with empty short label",
			dev:  model.Device{HasProblem: true, ProblemCode: 999, ProblemShort: ""},
			kind: KindReinstallDevice, label: "Reinstall device",
			whatHas:  []string{"Code 999", "device error"},
			altKinds: []string{KindRestartDevice},
		},
	}
	for _, c := range cases {
		got := Recommend(&c.dev)
		if got.Kind != c.kind || got.Label != c.label {
			t.Errorf("%s: kind=%q label=%q, want %q / %q", c.name, got.Kind, got.Label, c.kind, c.label)
		}
		for _, sub := range c.whatHas {
			if !strings.Contains(got.What, sub) {
				t.Errorf("%s: What = %q, missing %q", c.name, got.What, sub)
			}
		}
		if len(got.Alts) != len(c.altKinds) {
			t.Errorf("%s: alts = %+v, want kinds %v", c.name, got.Alts, c.altKinds)
			continue
		}
		for i, alt := range got.Alts {
			if alt.Kind != c.altKinds[i] {
				t.Errorf("%s: alt[%d] kind = %q, want %q", c.name, i, alt.Kind, c.altKinds[i])
			}
			if alt.Label == "" || !IsRepairKind(alt.Kind) {
				t.Errorf("%s: alt[%d] = %+v is not a valid, labelled repair action", c.name, i, alt)
			}
		}
		if got.Kind != "" && !IsRepairKind(got.Kind) {
			t.Errorf("%s: recommended kind %q is not a repair kind", c.name, got.Kind)
		}
		if got.Kind == "" && got.What == "" {
			t.Errorf("%s: a recommendation without an automatic action must still explain what is wrong", c.name)
		}
	}
}

func TestRecommendCoversEveryProblemCode(t *testing.T) {
	// Every code with a Device Manager description should produce a usable
	// recommendation: either an automatic repair or an explanation.
	for code := 1; code <= 60; code++ {
		short, long := modelProblem(code)
		if short == "" {
			continue
		}
		d := &model.Device{HasProblem: true, ProblemCode: code, ProblemShort: short, ProblemText: long, HasDriver: true}
		rec := Recommend(d)
		if rec.Kind == "" && rec.What == "" {
			t.Errorf("code %d (%s): empty recommendation", code, short)
		}
		if rec.Kind != "" && !IsRepairKind(rec.Kind) {
			t.Errorf("code %d: invalid kind %q", code, rec.Kind)
		}
		if rec.Kind != "" && rec.Label == "" {
			t.Errorf("code %d: kind %q has no label", code, rec.Kind)
		}
	}
}

// modelProblem mirrors scan.ProblemForCode for the codes repair cares about
// without importing scan (which would create a cycle in the test's intent).
func modelProblem(code int) (short, long string) {
	switch code {
	case 1, 3, 10, 12, 14, 16, 18, 19, 21, 22, 24, 28, 31, 32, 37, 39, 43, 45, 52:
		return fmt.Sprintf("code-%d", code), fmt.Sprintf("Description (Code %d)", code)
	}
	return "", ""
}
