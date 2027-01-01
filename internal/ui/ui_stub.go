//go:build !windows

// Package ui contains the native Windows GUI. Non-Windows builds get this
// stub so the scanner and its tests can be built anywhere.
package ui

import (
	"errors"

	"github.com/DaniFdz/windows-drivers/internal/scan"
)

type Options struct {
	DataDir       string
	Scan          scan.Options
	Width         int
	Height        int
	SnapshotPath  string
	InitialView   string
	InitialFilter string
	InitialSelect string
	Mock          bool
}

func Run(opts Options) error {
	return errors.New("the windows-drivers window is only available in the Windows build")
}
