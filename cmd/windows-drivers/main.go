// windows-drivers — a native Windows driver checker. No arguments opens the GUI;
// --scan and --apply expose the same engine on the command line.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DaniFdz/windows-drivers/internal/apply"
	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/scan"
	"github.com/DaniFdz/windows-drivers/internal/ui"
	"github.com/DaniFdz/windows-drivers/internal/version"
)

func main() {
	os.Exit(run())
}

func run() int {
	fs := flag.NewFlagSet("windows-drivers", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var (
		showVersion  bool
		scanMode     bool
		asJSON       bool
		outPath      string
		noCatalog    bool
		showProgress bool
		applyJob     string
		resultPath   string
		uiSize       string
		snapshot     string
		initView     string
		initFilter   string
		initSelect   string
		mockDemo     bool
	)
	fs.BoolVar(&showVersion, "version", false, "print the version and exit")
	fs.BoolVar(&scanMode, "scan", false, "run a driver scan and print a report")
	fs.BoolVar(&asJSON, "json", false, "with --scan: print the report as JSON")
	fs.StringVar(&outPath, "out", "", "with --scan: write the report JSON to this file")
	fs.BoolVar(&noCatalog, "no-catalog", false, "with --scan: skip the Microsoft Update Catalog check")
	fs.BoolVar(&showProgress, "progress", false, "with --scan: print progress to stderr")
	fs.StringVar(&applyJob, "apply", "", "apply a driver job file (must be elevated)")
	fs.StringVar(&resultPath, "result", "", "with --apply: write the result JSON here")
	fs.StringVar(&uiSize, "ui-size", "", "window client size in logical pixels, e.g. 1220x860")
	fs.StringVar(&snapshot, "snapshot", "", "run the window, save a PNG of it after the first scan and exit")
	fs.StringVar(&initView, "view", "", "initial view (drivers, devices, about)")
	fs.StringVar(&initFilter, "filter", "", "initial filter after the first scan (all, attention, updates, errors, ok)")
	fs.StringVar(&initSelect, "select", "", "select the first device whose name contains this text after the first scan")
	fs.BoolVar(&mockDemo, "mock", false, "show the built-in demo data instead of scanning (documentation screenshots)")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "windows-drivers %s\n\n", version.Version)
		fmt.Fprintf(os.Stderr, "Usage:\n  windows-drivers.exe                 open the window\n  windows-drivers.exe --scan [--json] [--out report.json] [--no-catalog]\n  windows-drivers.exe --apply job.json --result result.json\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		return 2
	}
	if showVersion {
		fmt.Println(version.Version)
		return 0
	}

	// Elevated helper mode: perform a driver job and write the result.
	if applyJob != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		res, err := apply.Run(ctx, applyJob, resultPath)
		if err != nil {
			if resultPath == "" {
				b, _ := json.MarshalIndent(res, "", "  ")
				fmt.Println(string(b))
			}
			fmt.Fprintln(os.Stderr, "apply:", err)
			return 1
		}
		if resultPath == "" {
			b, _ := json.MarshalIndent(res, "", "  ")
			fmt.Println(string(b))
		}
		return 0
	}

	if scanMode {
		opts := scan.Options{
			SkipCatalog:     noCatalog,
			CatalogCacheDir: filepath.Join(apply.DataDir(), "cache"),
		}
		if showProgress {
			opts.Progress = func(stage string, done, total int) {
				if total > 0 {
					fmt.Fprintf(os.Stderr, "  %s (%d/%d)\n", stage, done, total)
				} else {
					fmt.Fprintf(os.Stderr, "  %s\n", stage)
				}
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		rep, err := scan.Run(ctx, opts)
		if err != nil {
			fmt.Fprintln(os.Stderr, "scan failed:", err)
			return 1
		}
		if outPath != "" {
			if err := WriteReport(outPath, rep); err != nil {
				fmt.Fprintln(os.Stderr, "write report:", err)
				return 1
			}
		}
		if asJSON {
			b, _ := json.MarshalIndent(rep, "", "  ")
			fmt.Println(string(b))
		} else if outPath == "" || !asJSON {
			PrintSummary(os.Stdout, rep)
		}
		return 0
	}

	// Default: GUI.
	opts := ui.Options{
		DataDir: apply.DataDir(),
		Scan: scan.Options{
			CatalogCacheDir: filepath.Join(apply.DataDir(), "cache"),
		},
	}
	if uiSize != "" {
		var w, h int
		if n, err := fmt.Sscanf(strings.ToLower(uiSize), "%dx%d", &w, &h); err == nil && n == 2 && w >= 1000 && h >= 660 {
			opts.Width, opts.Height = w, h
		}
	}
	opts.SnapshotPath = snapshot
	opts.InitialView, opts.InitialFilter, opts.InitialSelect = initView, initFilter, initSelect
	opts.Mock = mockDemo
	if err := ui.Run(opts); err != nil {
		fmt.Fprintln(os.Stderr, "windows-drivers:", err)
		return 1
	}
	return 0
}

// WriteReport saves the report JSON atomically.
func WriteReport(path string, rep *model.Report) error {
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
