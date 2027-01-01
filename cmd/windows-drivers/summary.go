package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/DaniFdz/windows-drivers/internal/model"
)

// PrintSummary renders a compact, human-readable report for the console.
func PrintSummary(w io.Writer, rep *model.Report) {
	fmt.Fprintf(w, "windows-drivers %s — scanned %s in %.1fs\n", rep.AppVersion, rep.ScannedAt.Local().Format("2006-01-02 15:04:05"), float64(rep.DurationMS)/1000)
	if rep.OS.Caption != "" {
		fmt.Fprintf(w, "%s · %s %s (build %s)\n", rep.Machine.ComputerName, rep.OS.Caption, rep.OS.DisplayVersion, rep.OS.Build)
	}
	var hw []string
	if rep.Machine.CPUName != "" {
		hw = append(hw, rep.Machine.CPUName)
	}
	if rep.Machine.MemorySummary != "" {
		hw = append(hw, rep.Machine.MemorySummary)
	}
	for _, g := range rep.Machine.GPUs {
		hw = append(hw, g.Name)
	}
	if len(hw) > 0 {
		fmt.Fprintln(w, strings.Join(hw, " · "))
	}
	fmt.Fprintf(w, "\n%d devices · %d update(s) available · %d missing driver(s) · %d device error(s)\n",
		rep.Stats.Total, rep.Stats.Updates, rep.Stats.Missing, rep.Stats.Problems)

	if rep.Stats.NeedsAction > 0 {
		fmt.Fprintf(w, "\nNEEDS ATTENTION (%d)\n", rep.Stats.NeedsAction)
		for i := range rep.Devices {
			d := &rep.Devices[i]
			if !d.Actionable() {
				continue
			}
			fmt.Fprintln(w, formatDeviceLine(d))
		}
	}
	if len(rep.Notes) > 0 {
		fmt.Fprintln(w, "\nNOTES")
		for _, n := range rep.Notes {
			fmt.Fprintln(w, "  -", n)
		}
	}
}

func formatDeviceLine(d *model.Device) string {
	label := deviceStateLabel(d)
	installed := "no driver"
	if d.HasDriver {
		installed = d.DriverVersion
		if d.DriverDate != "" {
			installed += " (" + d.DriverDate + ")"
		}
	}
	line := fmt.Sprintf("  [%-12s] %s (%s) — %s", label, d.Name, d.Class, installed)
	if d.Update != nil {
		line += fmt.Sprintf(" → %s %s (%s) [%s]", updateWord(d.Update), d.Update.Version, d.Update.Date, sourceLabel(d.Update.Source))
		if d.Update.Reason != "" && !strings.Contains(line, d.Update.Version) {
			line += " " + d.Update.Reason
		}
	}
	if d.HasProblem && d.ProblemText != "" && d.State != model.StateMissing {
		line += " · " + d.ProblemText
	}
	return line
}

func deviceStateLabel(d *model.Device) string {
	switch d.State {
	case model.StateMissing:
		return "MISSING"
	case model.StateOutdated:
		if d.HasProblem {
			return "OUTDATED!"
		}
		return "OUTDATED"
	case model.StateProblem:
		return "PROBLEM"
	}
	return "OK"
}

func updateWord(u *model.AvailableUpdate) string {
	if u.Source == model.SourceWindowsUpdate {
		return "Windows Update →"
	}
	return "Catalog →"
}

func sourceLabel(s string) string {
	switch s {
	case model.SourceWindowsUpdate:
		return "Windows Update"
	case model.SourceCatalog:
		return "Microsoft Update Catalog"
	}
	return s
}
