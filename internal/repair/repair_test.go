package repair

import (
	"strings"
	"testing"

	"github.com/DaniFdz/windows-drivers/internal/model"
)

func TestRecommendByCode(t *testing.T) {
	cases := []struct {
		name string
		d    model.Device
		want string
	}{
		{"restart pending", model.Device{HasProblem: true, ProblemCode: 14, State: model.StateProblem}, KindRestartWindows},
		{"restart pending 45", model.Device{HasProblem: true, ProblemCode: 45}, KindRestartWindows},
		{"disabled", model.Device{HasProblem: true, ProblemCode: 22}, KindEnableDevice},
		{"failed add", model.Device{HasProblem: true, ProblemCode: 31}, KindReinstallDevice},
		{"cannot start", model.Device{HasProblem: true, ProblemCode: 10}, KindReinstallDevice},
		{"stopped", model.Device{HasProblem: true, ProblemCode: 43}, KindReinstallDevice},
		{"corrupt", model.Device{HasProblem: true, ProblemCode: 39}, KindReinstallDevice},
		{"missing 28", model.Device{HasProblem: true, ProblemCode: 28, Missing: true}, KindReinstallDevice},
		{"missing flag", model.Device{Missing: true, State: model.StateMissing}, KindReinstallDevice},
		{"unsigned", model.Device{HasProblem: true, ProblemCode: 52}, ""},
		{"healthy", model.Device{State: model.StateOK}, ""},
	}
	for _, c := range cases {
		rec := Recommend(&c.d)
		if rec.Kind != c.want {
			t.Errorf("%s: Kind=%q want %q (what=%q)", c.name, rec.Kind, c.want, rec.What)
		}
		if c.d.HasProblem && rec.What == "" {
			t.Errorf("%s: missing explanation", c.name)
		}
	}
}

func TestRecommendDetails(t *testing.T) {
	rec := Recommend(&model.Device{HasProblem: true, ProblemCode: 31, ProblemShort: "Driver cannot load"})
	if rec.Label == "" || !strings.Contains(rec.What, "Code 31") || !strings.Contains(rec.What, "driver binds from scratch") {
		t.Errorf("code 31 recommendation not descriptive: %+v", rec)
	}
	hasRestart := false
	for _, a := range rec.Alts {
		if a.Kind == KindRestartDevice {
			hasRestart = true
		}
	}
	if !hasRestart {
		t.Error("reinstall recommendation should offer Restart device as an alternative")
	}
	unsigned := Recommend(&model.Device{HasProblem: true, ProblemCode: 52})
	if unsigned.Kind != "" || !strings.Contains(strings.ToLower(unsigned.What), "signature") {
		t.Errorf("code 52 must give guidance without an automatic fix: %+v", unsigned)
	}
	restart := Recommend(&model.Device{HasProblem: true, ProblemCode: 14})
	if restart.Kind != KindRestartWindows || !strings.Contains(strings.ToLower(restart.What), "restart") {
		t.Errorf("code 14 recommendation wrong: %+v", restart)
	}
}

func TestIsRepairKind(t *testing.T) {
	for _, k := range []string{KindRestartDevice, KindEnableDevice, KindReinstallDevice, KindRestartWindows} {
		if !IsRepairKind(k) {
			t.Errorf("%s should be a repair kind", k)
		}
	}
	if IsRepairKind("catalog-install") || IsRepairKind("") {
		t.Error("install kinds are not repairs")
	}
}
