# windows-drivers

**A clean, ad-free driver updater for Windows.** One small `.exe` shows you every piece of hardware, which drivers are missing or outdated, and installs the updates you choose — using only official sources.

[![CI](https://github.com/DaniFdz/windows-drivers/actions/workflows/ci.yml/badge.svg)](https://github.com/DaniFdz/windows-drivers/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/DaniFdz/windows-drivers)](https://github.com/DaniFdz/windows-drivers/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

![windows-drivers — Drivers view](docs/screenshot.png)

## Download

Grab **`windows-drivers.exe`** from the [latest release](https://github.com/DaniFdz/windows-drivers/releases/latest). It is a single portable executable — no installer, no runtime, no dependencies. A `.sha256` file and CI build artifacts are published alongside it.

- Windows 10 or 11, 64-bit
- ~8 MB, no admin rights needed just to scan
- Double-click it and you're done

## What it does

- **Shows your hardware** — CPU, RAM, GPU, motherboard, BIOS, disks, and every device with the driver it is actually running (version, release date, provider, INF, signature).
- **Tells you what needs attention** at a glance: *"4 device drivers outdated · 1 device issue needs attention."*
- **Finds newer drivers from official sources only**
  - **Windows Update** — the driver updates Windows itself is offering for this PC.
  - **Microsoft Update Catalog** — searched by each device's hardware ID (e.g. `PCI\VEN_10EC&DEV_8168`), filtered to the Windows version you're running, compared with what's installed.
- **Installs updates for real** — **Update Now** installs every ticked update in one go, or click **Update** on a single row.
- **Fixes broken devices** — the **Fix** view (wrench in the rail) does real repairs for devices Windows reports as broken: reinstall a device so its driver binds from scratch, restart it, enable a disabled device, or restart Windows to finish a pending restart — with tailored advice when no automatic fix applies.
- **Looks like a modern app** — dark HeroUI-style interface following Driver Booster's layout: sidebar, headline with Update Now, selectable update cards, Up-to-date list, details view.
- **Never hides what it doesn't know** — a device that isn't in the catalog or has no newer driver simply says so; a pending restart is shown as such.

## Screenshots

All screenshots use the built-in demo data (`--mock`) — an invented machine and devices, not a real PC.

| Drivers view | Devices view |
| --- | --- |
| ![Drivers view](docs/screenshot.png) | ![Devices view](docs/devices.png) |

| Fix view | Update Now menu |
| --- | --- |
| ![Fix view](docs/fix.png) | ![Update Now menu](docs/menu.png) |

![About view](docs/about.png)

## Is it safe?

This is the part most driver utilities get wrong, so here is exactly what happens:

- **Only official sources.** Every driver comes from Windows Update or from Microsoft's Update Catalog (`catalog.s.download.windowsupdate.com`). No third-party driver packs, no shady mirrors, no bundled software, no ads, no telemetry, no background service.
- **Scanning is read-only** and needs no administrator rights.
- **Installing asks for elevation** with a normal UAC prompt, and first creates a **System Restore point**.
- Before a catalog package is installed, `windows-drivers`:
  1. verifies the download's **SHA-1 digest** from the catalog,
  2. extracts the CAB and checks the driver package's **Authenticode signature** (`.cat`),
  3. refuses to install unless the package's INF **actually lists the device's hardware ID**,
  4. installs it with Windows' own `pnputil /add-driver … /install`,
  5. re-checks the device and rescans — if a restart is required, it tells you plainly.
- **Open source** — the whole thing is in this repository (Go, MIT license).

## Using it

1. Double-click **`windows-drivers.exe`**. The first scan starts immediately and takes about 10–20 seconds.
2. The **Drivers** view opens on what matters: the headline, then **Outdated** cards with a checkbox, the device name, and **Current** vs **Available** driver versions and dates.
   Tick or untick the updates you want. The select-all checkbox in the header toggles everything.
3. Click **Update Now** to install all ticked updates (one UAC prompt, one restore point), or use the **Update** button on a single card.
   The chevron next to it opens a small menu: *Install this update* / *View device details*.
4. If Windows needs a restart to finish an install, the device appears under **Device issues** as *Restart required · Code 14*. Reboot when convenient — nothing is broken.
5. **Broken device?** Open the **Fix** view (the wrench in the rail). Each broken device comes with a plain-language explanation and a recommended repair. The split button runs it, and the chevron lists alternatives (*Restart device*, *Reinstall device*, *View device details*, *Copy hardware ID*). Confirmations are asked before a device is reinstalled or Windows is restarted.
6. Click a card to jump to the **Devices** view, where you can browse all hardware, filter by status, and see every detail: installed driver, signature, hardware ID, available update, and **Copy hardware ID** / repair buttons.
7. **Scan again** (or F5) rescans at any time. **About** (the ⓘ at the bottom of the rail) explains sources, data locations and command-line flags.

### What the states mean

| Status | Meaning |
| --- | --- |
| **Update available** | Windows Update or the Microsoft Update Catalog has a newer driver for this device. |
| **Device error (Code N)** | Windows reports a device problem (e.g. Code 31 = driver cannot load). |
| **Device error · Code 14** / *Restart required* | The driver is installed and will start after a restart. |
| **Missing driver** | No driver is installed for this device (Code 28). |
| **Up to date** | No problem and no newer official driver was found. |
| **No driver package** | A device children entry Windows runs without a driver and reports no problem. |

## Broken drivers: what the Fix view can do

The Fix view turns Windows error codes into a recommended repair. Everything runs through the same elevated helper (UAC), and the device is re-checked afterwards; the result shows in a toast and the view rescans.

![Fix view](docs/fix.png)

| What Windows reports | Suggested repair |
| --- | --- |
| **Restart required** (Code 14 / 45) | **Restart Windows…** — asks first; Windows restarts in 5 seconds to finish. |
| **Disabled** (Code 22) | **Enable device** — lets Windows load the installed driver again. |
| **No driver installed** (Code 28) | **Reinstall device** — removes the device and scans for hardware changes, so Windows tries every matching driver again (including one you just downloaded). |
| **Cannot start, driver cannot load, device stopped, corrupted driver** (Code 10, 31, 43, 39, 37, 18, 19, …) | **Reinstall device** — unbinds the device and binds the best matching driver from scratch. *Restart device* is in the chevron as a lighter first try. |
| **Signature not verified** (Code 52) | No automatic fix — the driver is blocked by signature/Secure Boot policy. The card explains that and points you to Windows Update or the manufacturer. |
| Other codes | **Reinstall device** is suggested with the Windows message; hardware faults may not be fixable in software. |

- **Reinstall device** = `pnputil /remove-device <id>` followed by `pnputil /scan-devices`, then the device is polled until it comes back. Driver packages stay in the driver store, so nothing is deleted.
- **Restart / Enable device** = `pnputil /restart-device` / `pnputil /enable-device`.
- Repair actions do not modify driver packages, so they don't need a System Restore point; driver installs still create one first.
- It cannot fix physically failing hardware, missing firmware/BIOS updates, or unsigned drivers — and it says so instead of pretending.

## How "outdated" is decided

- Installed driver version and date come from `Win32_PnPSignedDriver` and the Windows driver store (`pnputil`).
- Catalog results are filtered to the Windows version you are running ("Windows 11 Client, version 24H2 and later", "Windows 10, Vibranium and later", …).
- The newest applicable release is picked by numeric dot-version comparison.
- If a vendor publishes its catalog package under a different numbering scheme than the installed OEM package (for example `10.79.50.1003` vs `1168.20.50.2024`), it only counts as newer when its release date is also at least 30 days later — and the details panel says *"selected by release date (different version numbering scheme)"*.
- Catalog rows with a placeholder version (`n/a`) are ignored unless the version is in the title. The same version is never reported as an update.

## Good to know

- **Device coverage.** The catalog check works by hardware ID, so it covers devices Windows indexes that way (PCI, USB, HDAudio, ACPI chipsets, HID with vendor drivers). Some OEM firmware/BIOS updates, printer software or vendor control panels are not in the catalog — for those the app says no newer driver was found.
- **Hidden system nodes.** Windows has hundreds of virtual/software PnP nodes (audio endpoints, volumes, per-core processor nodes, Bluetooth protocol children). They are hidden from the lists; they remain in `--scan --json` output marked `"internal": true`.
- **Internet.** The catalog check needs the network; `--no-catalog` runs the scan without it.
- **When nothing is listed**, Windows Update and the Update Catalog have nothing newer for your hardware — you're up to date as far as official sources go.
- **Project status (1.1.0).** Developed and verified on a real Windows 11 machine: full scanning; a full catalog install end-to-end (restore point, digest, signature and hardware-ID checks); and the Fix view's repair engine through the elevated helper — *Enable device* on a disabled port, *Restart device*, *Reinstall device* (a clean success and, for a device whose driver genuinely fails to load, an honest "still reports problem code 31"), and *Restart Windows* (scheduled and the machine restarted). The Windows Update install action uses the same Windows Update Agent API as the verified search but has not been exercised on a live update in testing; the UAC prompt click path was exercised through an elevated helper rather than the prompt itself; a Code-28 missing-driver device was not present to test live. Treat 1.1.0 as early software and check the release notes.

## Command line

Same executable, useful for scripts and power users:

```
windows-drivers.exe                                   open the window
windows-drivers.exe --scan                            text report
windows-drivers.exe --scan --json --out report.json   machine-readable report
windows-drivers.exe --scan --no-catalog               skip the catalog check (faster, offline)
windows-drivers.exe --apply job.json --result r.json  elevated helper used by install buttons
windows-drivers.exe --version
```

`--apply` refuses to run without elevation and writes a JSON result describing the restore point and every action (this is what the window launches with UAC).

Developer/test flags: `--mock` (load the built-in **demo data** instead of scanning — used for the documentation screenshots; every machine, device and version in it is invented), `--ui-size 1220x860`, `--view drivers|devices|fix|about`, `--filter all|attention|updates|errors|ok`, `--select <text>`, `--snapshot <png>` (runs the window headlessly, saves a PNG after the first scan, exits).

## Build from source

Requires Go 1.24+ (nothing else — the icon and manifest are generated and embedded by the build script).

```sh
./build.sh        # tests + icon + resources + dist/windows-drivers.exe
```

What the script does:

1. `go test ./...`
2. renders `assets/icon.ico` with a tiny Go generator (`tools/genicon`)
3. embeds the manifest and icon into `cmd/windows-drivers/rsrc.syso` using [`rsrc`](https://github.com/akavel/rsrc)
4. cross-compiles `GOOS=windows GOARCH=amd64 CGO_ENABLED=0` with `-H windowsgui -s -w` into `dist/windows-drivers.exe`

You can also run the tests and build by hand:

```sh
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/windows-drivers.exe ./cmd/windows-drivers
```

### Under the hood

- **Go, pure Win32** — no cgo. The window, buttons, checkboxes, chips, vector glyphs, scrolling and hit-testing are custom-drawn with GDI/GDI+ in the HeroUI v3 dark palette (`internal/ui/theme_windows.go`), so the build is one ~8 MB executable with no runtime.
- **Native data sources** — `pnputil` for devices and the driver store, one PowerShell CIM query for the machine summary and signed drivers, the Windows Update Agent COM API for pending driver updates, and HTTPS requests to the Microsoft Update Catalog for catalog search/download links.
- **Safety checks live in the elevated helper** (`internal/apply`) — restore point, SHA-1 digest, Authenticode `.cat` check, INF hardware-ID check, `pnputil`, device re-check.
- **Project layout**

```
cmd/windows-drivers/    main: flags, summary, apply helper
internal/scan/          scan orchestration, classification, Windows Update matching
internal/inventory/     CIM summary, signed drivers, pending Windows Update drivers
internal/pnputil/       pnputil CSV parsing, console decoding, installs
internal/catalog/       Microsoft Update Catalog search/download-dialog parsing
internal/vercmp/        driver version/date comparison rules
internal/apply/         elevated helper (restore point, WUA install, catalog verify + install, device repairs)
internal/repair/        what to do about a broken device: recommendation + explanation per Windows error code
internal/ui/            native Win32 window: HeroUI theme, views, input, snapshot
internal/testutil/      synthetic catalog pages and pnputil CSV builders for tests
tools/genicon/          converts shapes into assets/icon.ico
testdata/               captured fixtures for parsers and catalog selection
docs/                   screenshots
```

### Tests

`go test ./...` runs on Linux, macOS and Windows with no Windows-only dependencies:

- **Unit tests** for every pure package: version/date comparison rules, catalog HTML and download-dialog parsing, applicability rules per Windows version, pnputil CSV parsing, problem-code recommendations, inventory parsing and memory summary, driver-store INF scanning, action construction, report statistics and ordering, and the demo data's invariants.
- **Synthetic hardware zoo** (`internal/scan/pipeline_test.go`): the scan sources (`readInventory`, `enumerateDevices`, `enumeratePackages`) and the catalog base URL are injectable, so the whole scan pipeline runs against invented machines and a fake local catalog server. Scenarios cover a Windows 11 24H2 machine with AMD, Intel, NVIDIA, Qualcomm and Realtek devices (problem codes 22, 28, 31 and 52, a missing driver, an outdated catalog driver, a Windows Update–matched driver, a pending Windows Update item with no device attached, hidden internal nodes and Microsoft inbox drivers that must be left alone), a Windows 10 22H2 machine that must ignore Windows 11-only and "Vibranium" catalog rows, an all-healthy machine, catalog outage, inventory failure, Windows Update failure with `--no-catalog`, and a driver-store enumeration failure.

### CI and releases

- Every push to `main` and every pull request runs **CI** (`.github/workflows/ci.yml`): `go vet`, `go test`, `./build.sh`, and uploads `windows-drivers.exe` + its SHA-256 as a build artifact.
- A second CI job, **windows-smoke**, runs the same tests on `windows-latest`, builds the executable there, performs a read-only real scan of the runner's own hardware (`--scan --json --no-catalog`) and checks the report (real OS build, devices listed, no inventory failure), then renders the four mock views offscreen and uploads the scan report and screenshots as the `windows-smoke` artifact.
- Pushing a tag like `v1.0.0` runs the **Release** workflow (`.github/workflows/release.yml`): builds with the tag as the app version and publishes a GitHub release with `windows-drivers.exe` and `windows-drivers.exe.sha256` attached.

## Contributing

Issues and pull requests are welcome. A few ground rules keep the tool trustworthy:

- Sources stay official (Windows Update + Microsoft Update Catalog). No third-party driver packs.
- Installing must keep the safety chain (restore point → digest → signature → hardware ID).
- Run `./build.sh` before opening a PR.

If you have a device whose driver situation would make a good test case (especially a missing-driver Code 28 device), open an issue with the `--scan --json` output.

## License

[MIT](LICENSE) © 2026 Daniel Fernández
