//go:build windows

// Package ui is the native Win32 window for windows-drivers. The whole interface is
// custom drawn in the HeroUI (dark) visual language following the Driver
// Booster UX pattern: a left navigation rail, a headline with Update Now, a
// checkbox list of outdated drivers with Current/Available info and split
// Update buttons, a collapsed "Up to date" section, plus a Devices view with
// per-device details.
package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/DaniFdz/windows-drivers/internal/apply"
	"github.com/DaniFdz/windows-drivers/internal/demo"
	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/repair"
	"github.com/DaniFdz/windows-drivers/internal/scan"
	"github.com/DaniFdz/windows-drivers/internal/version"
)

// Options configures the window.
type Options struct {
	DataDir string
	Scan    scan.Options
	Width   int // logical client width, 0 = default
	Height  int // logical client height, 0 = default

	// Developer / test hooks (used by the headless snapshot mode and the
	// PrintWindow harness; invisible to normal use).
	SnapshotPath  string
	InitialView   string // "drivers" (default), "devices", "about"
	InitialFilter string // devices view filter: all, attention, updates, errors, ok
	InitialSelect string // select the first device whose name contains this text
	// Mock loads the built-in demo report instead of scanning (screenshots).
	Mock bool
}

type fonts struct {
	hero      uintptr // headline
	title     uintptr // page titles
	detail    uintptr // detail panel device name (17 px)
	section   uintptr // section headers
	item      uintptr // card titles
	body      uintptr
	bodySemi  uintptr
	small     uintptr
	smallSemi uintptr
	tiny      uintptr
	tinySemi  uintptr
	micro     uintptr // 10px labels, chips
	microSemi uintptr
	button    uintptr
	mono      uintptr
}

type viewID int

const (
	viewDrivers viewID = iota
	viewDevices
	viewFix
	viewAbout
)

type hitKind int

const (
	hitNone hitKind = iota
	hitSideDrivers
	hitSideDevices
	hitSideFix
	hitSideAbout
	hitScan
	hitUpdateNow
	hitUpdateNowMore
	hitRowCheck
	hitRowUpdate
	hitRowMore
	hitRowOpen
	hitSelectAll
	hitUpToDateToggle
	hitIssueOpen
	hitDeviceRow
	hitTab
	hitInstallDetail
	hitCopyDetail
	hitScrollTrack
	hitToastClose
	hitRepair
	hitRepairMore
	hitMenuInstall
	hitMenuDetails
	hitMenuSelectAll
	hitMenuClear
	hitMenuCopy
)

type hit struct {
	rc      rect
	kind    hitKind
	payload int
	data    string
}

type menuItem struct {
	label   string
	kind    hitKind
	payload int
	data    string
	enabled bool
}

type menuState struct {
	anchor rect
	rc     rect
	items  []menuItem
	rects  []rect
}

// scroll metrics and hit rectangles filled in by the last paint.
type frameState struct {
	updateNow     rect
	updateNowMain rect
	updateNowMore rect
	scrollTrack   rect
	scrollThumb   rect
	curContentH   int
	curViewH      int
}

type app struct {
	opts        Options
	hwnd        uintptr
	hInst       uintptr
	hIcon       uintptr
	hIconSm     uintptr
	dpi         int
	W, H        int
	wantW       int
	wantH       int
	fonts       fonts
	dpiReady    bool
	cursorArrow uintptr
	cursorHand  uintptr

	rep           *model.Report
	view          viewID
	devFilter     string
	selectedDev   int
	selected      map[string]bool // outdated rows checked for Update Now, by InstanceID
	upToDateOpen  bool
	drvScroll     int
	devScroll     int
	fixScroll     int
	frame         frameState
	hits          []hit
	hoverKind     hitKind
	hoverPayload  int
	menu          *menuState
	menuHover     int
	toastKind     int // 0 none, 1 success, 2 danger, 3 info
	toastText     string
	mouseTracking bool
	lastMouseX    int
	lastMouseY    int

	scanning    bool
	installing  bool
	statusMsg   string
	statusIsErr bool
	lastMessage string

	progMu       sync.Mutex
	progFrac     float64
	progText     string
	progActive   bool
	snapshotDone bool
	initialSel   bool

	mu             sync.Mutex
	pendingRep     *model.Report
	pendingErr     error
	pendingInst    *apply.Result
	pendingInstErr string
}

var theApp *app

func (a *app) s(v int) int {
	return int(math.Round(float64(v) * float64(a.dpi) / 96.0))
}

// Run creates the window, starts the initial scan and pumps messages until the
// window is closed.
func Run(opts Options) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	a := &app{opts: opts, selectedDev: -1, devFilter: "all", hoverKind: hitNone, menuHover: -1,
		dpi: 96, wantW: 1220, wantH: 860, selected: map[string]bool{}}
	if opts.Width > 0 {
		a.wantW = opts.Width
	}
	if opts.Height > 0 {
		a.wantH = opts.Height
	}
	switch strings.ToLower(opts.InitialView) {
	case "devices", "device":
		a.view = viewDevices
	case "fix", "repair":
		a.view = viewFix
	case "about", "info":
		a.view = viewAbout
	}
	if opts.InitialFilter != "" {
		a.devFilter = opts.InitialFilter
	}
	theApp = a

	// Per-monitor V2 DPI awareness (also declared in the manifest).
	pSetProcessDpiAwarenessCtx.Call(^uintptr(3))

	hInst, _, _ := pGetModuleHandleW.Call(0)
	a.hInst = hInst

	a.hIcon = a.loadIcon(32)
	a.hIconSm = a.loadIcon(16)
	cursor, _, _ := pLoadCursorW.Call(0, idlArrow)
	hand, _, _ := pLoadCursorW.Call(0, idlHand)
	a.cursorArrow = cursor
	a.cursorHand = hand

	className := u16ptr("WindowsDriversMainWindow")
	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     a.hInst,
		HIcon:         a.hIcon,
		HIconSm:       a.hIconSm,
		HCursor:       cursor,
		HbrBackground: 0,
		LpszClassName: className,
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	if d, _, _ := pGetDpiForSystem.Call(); d >= 96 {
		a.dpi = int(d)
	}
	a.createFonts()

	style := uintptr(wsOverlappedWindow | wsClipChildren)
	clientW, clientH := a.s(a.wantW), a.s(a.wantH)
	wr := rect{0, 0, int32(clientW), int32(clientH)}
	if r, _, _ := pAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&wr)), style, 0, 0, uintptr(a.dpi)); r == 0 {
		pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&wr)), style, 0, 0)
	}
	outerW, outerH := int(wr.Right-wr.Left), int(wr.Bottom-wr.Top)
	work := rect{}
	pSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0)
	workW, workH := int(work.Right-work.Left), int(work.Bottom-work.Top)
	if workW <= 0 || workH <= 0 {
		sw, _, _ := pGetSystemMetrics.Call(0)
		sh, _, _ := pGetSystemMetrics.Call(1)
		workW, workH = int(sw), int(sh)
	}
	x := int(work.Left) + (workW-outerW)/2
	y := int(work.Top) + (workH-outerH)/2
	if y < int(work.Top) {
		y = int(work.Top)
	}

	hwnd, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(u16ptr("windows-drivers"))), style,
		uintptr(x), uintptr(y), uintptr(outerW), uintptr(outerH), 0, 0, a.hInst, 0)
	if hwnd == 0 {
		return fmt.Errorf("could not create the windows-drivers window")
	}
	a.hwnd = hwnd
	pSendMessageW.Call(hwnd, wmSetIcon, iconBigSize, a.hIcon)
	pSendMessageW.Call(hwnd, wmSetIcon, iconSmallSize, a.hIconSm)

	// Dark title bar matching the HeroUI background, rounded corners.
	if dwmIsAvailable() {
		pref := int32(2)
		pDwmSetWindowAttribute.Call(hwnd, 33, uintptr(unsafe.Pointer(&pref)), 4)
		capCol := uint32(rgb(0x0C, 0x0C, 0x0E))
		pDwmSetWindowAttribute.Call(hwnd, 35, uintptr(unsafe.Pointer(&capCol)), 4)
		textCol := uint32(colForeground)
		pDwmSetWindowAttribute.Call(hwnd, 36, uintptr(unsafe.Pointer(&textCol)), 4)
		borderCol := uint32(colBorder)
		pDwmSetWindowAttribute.Call(hwnd, 34, uintptr(unsafe.Pointer(&borderCol)), 4)
		dark := int32(1)
		pDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
	}

	a.updateGeometry()
	pShowWindow.Call(hwnd, swShowNormal)
	pShowWindow.Call(hwnd, swShow)
	pUpdateWindow.Call(hwnd)

	if a.opts.Mock {
		// Documentation/demo mode: load the synthetic report instead of scanning.
		a.applyReport(demo.Report())
		a.refresh()
		if a.opts.SnapshotPath != "" {
			_ = a.takeSnapshot(a.opts.SnapshotPath)
			return nil
		}
	} else {
		a.startScan(false)
	}

	var msg MSG
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	a.deleteFonts()
	return nil
}

func dwmIsAvailable() bool {
	if err := dwmapi.Load(); err != nil {
		return false
	}
	return pDwmSetWindowAttribute.Find() == nil
}

func (a *app) loadIcon(size int) uintptr {
	sz := a.s(size)
	// rsrc embeds the manifest as resource 1 and the icon group as resource 2.
	for _, id := range []uintptr{2, 1} {
		if h, _, _ := pLoadImageW.Call(a.hInst, id, 1 /*IMAGE_ICON*/, uintptr(sz), uintptr(sz), 0); h != 0 {
			return h
		}
	}
	for _, id := range []uintptr{2, 1} {
		if h, _, _ := pLoadIconW.Call(a.hInst, id); h != 0 {
			return h
		}
	}
	h, _, _ := pLoadIconW.Call(0, 32512)
	return h
}

func (a *app) createFonts() {
	a.deleteFonts()
	mk := func(px, weight int, face string) uintptr {
		f, _, _ := pCreateFontW.Call(
			uintptr(-a.s(px)), 0, 0, 0, uintptr(weight),
			0, 0, 0, defaultCharset, 0, 0, cleartypeQuality, 0,
			uintptr(unsafe.Pointer(u16ptr(face))))
		return f
	}
	semi := "Segoe UI Semibold"
	a.fonts = fonts{
		hero:      mk(23, fwSemibold, semi),
		title:     mk(21, fwSemibold, semi),
		detail:    mk(17, fwSemibold, semi),
		section:   mk(15, fwSemibold, semi),
		item:      mk(14, fwSemibold, semi),
		body:      mk(13, fwNormal, "Segoe UI"),
		bodySemi:  mk(13, fwSemibold, semi),
		small:     mk(12, fwNormal, "Segoe UI"),
		smallSemi: mk(12, fwSemibold, semi),
		tiny:      mk(11, fwNormal, "Segoe UI"),
		tinySemi:  mk(11, fwSemibold, semi),
		micro:     mk(10, fwNormal, "Segoe UI"),
		microSemi: mk(10, fwSemibold, semi),
		button:    mk(13, fwSemibold, semi),
		mono:      mk(11, fwNormal, "Consolas"),
	}
	a.dpiReady = true
}

func (a *app) deleteFonts() {
	if !a.dpiReady {
		return
	}
	for _, f := range []uintptr{a.fonts.hero, a.fonts.title, a.fonts.detail, a.fonts.section, a.fonts.item, a.fonts.body, a.fonts.bodySemi,
		a.fonts.small, a.fonts.smallSemi, a.fonts.tiny, a.fonts.tinySemi, a.fonts.micro, a.fonts.microSemi, a.fonts.button, a.fonts.mono} {
		if f != 0 {
			pDeleteObject.Call(f)
		}
	}
	a.dpiReady = false
}

// ---- window procedure ---------------------------------------------------------

func wndProc(hwnd, msg, wParam, lparam uintptr) uintptr {
	a := theApp
	if a == nil {
		r, _, _ := pDefWindowProcW.Call(hwnd, msg, wParam, lparam)
		return r
	}
	switch msg {
	case wmSize:
		if wParam != 1 && a.hwnd != 0 {
			a.updateGeometry()
			a.refresh()
		}
		return 0

	case wmGetMinMaxInfo:
		mmi := (*MINMAXINFO)(unsafe.Pointer(lparam))
		mmi.PtMinTrackSize = point{int32(a.s(1120)), int32(a.s(720))}
		return 0

	case wmEraseBkgnd:
		return 1

	case wmPaint:
		var ps PAINTSTRUCT
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			a.paintToScreen(hdc)
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0

	case wmPrintClient:
		if wParam != 0 {
			a.paint(wParam)
		}
		return 1

	case wmPrint:
		if wParam != 0 {
			a.paint(wParam)
		}
		return 0

	case wmMouseMove:
		px, py := int(int16(lparam&0xFFFF)), int(int16((lparam>>16)&0xFFFF))
		a.onMouseMove(px, py, hwnd)
		return 0

	case wmMouseLeave:
		a.mouseTracking = false
		if a.hoverKind != hitNone || a.menuHover != -1 {
			a.hoverKind, a.hoverPayload = hitNone, 0
			a.menuHover = -1
			pSetCursor.Call(a.cursorArrow)
			a.invalidate()
		}
		return 0

	case wmSetCursor:
		if loword(lparam) == 1 && a.hwnd != 0 { // HTCLIENT
			if a.cursorIsHand() {
				pSetCursor.Call(a.cursorHand)
			} else {
				pSetCursor.Call(a.cursorArrow)
			}
			return 1
		}

	case wmLButtonDown:
		px, py := int(int16(lparam&0xFFFF)), int(int16((lparam>>16)&0xFFFF))
		a.onClick(px, py)
		return 0

	case wmRButtonDown:
		if a.menu != nil {
			a.menu = nil
			a.menuHover = -1
			a.refresh()
		}
		return 0

	case wmMouseWheel:
		if a.menu != nil {
			return 0
		}
		delta := int(int16((wParam >> 16) & 0xFFFF))
		a.scrollCurrent(-delta / 120 * a.s(66))
		a.refresh()
		return 0

	case wmKeyDown:
		a.onKey(int(wParam))
		return 0

	case wmDpiChanged:
		newDPI := int(hiword(wParam))
		if newDPI >= 96 && newDPI != a.dpi {
			a.dpi = newDPI
			a.createFonts()
			sugg := (*rect)(unsafe.Pointer(lparam))
			pSetWindowPos.Call(hwnd, 0, uintptr(sugg.Left), uintptr(sugg.Top), uintptr(sugg.Right-sugg.Left), uintptr(sugg.Bottom-sugg.Top), swpNoZOrder)
			a.updateGeometry()
			a.refresh()
		}
		return 0

	case wmAppProgress:
		a.progMu.Lock()
		active := a.progActive
		a.progMu.Unlock()
		if active {
			a.invalidate()
		}
		return 0

	case wmAppScanDone:
		a.finishScan()
		return 0

	case wmAppInstallDone:
		a.finishInstall()
		return 0

	case wmClose:
		pDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wParam, lparam)
	return r
}

func (a *app) updateGeometry() {
	cl := rect{}
	pGetClientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&cl)))
	a.W, a.H = int(cl.Right), int(cl.Bottom)
}

func (a *app) invalidate() {
	pInvalidateRect.Call(a.hwnd, 0, 0)
}

// refresh invalidates the window and paints it immediately, so freshly
// painted hit rectangles are available to the very next click/hover.
func (a *app) refresh() {
	if a.hwnd == 0 {
		return
	}
	pInvalidateRect.Call(a.hwnd, 0, 0)
	pUpdateWindow.Call(a.hwnd)
}

func pointIn(r rect, x, y int) bool {
	return x >= int(r.Left) && x < int(r.Right) && y >= int(r.Top) && y < int(r.Bottom)
}

// ---- hover / click / keys -----------------------------------------------------

func (a *app) hoverIs(k hitKind, payload ...int) bool {
	p := 0
	if len(payload) > 0 {
		p = payload[0]
	}
	return a.hoverKind == k && a.hoverPayload == p
}

func (a *app) pointHit(px, py int) (hit, bool) {
	for _, h := range a.hits {
		if pointIn(h.rc, px, py) {
			return h, true
		}
	}
	return hit{}, false
}

func (a *app) cursorIsHand() bool {
	if a.menu != nil {
		for i, r := range a.menu.rects {
			if pointIn(r, a.lastMouseX, a.lastMouseY) && i < len(a.menu.items) && a.menu.items[i].enabled {
				return true
			}
		}
		return false
	}
	_, ok := a.pointHit(a.lastMouseX, a.lastMouseY)
	return ok
}

func (a *app) onMouseMove(px, py int, hwnd uintptr) {
	a.lastMouseX, a.lastMouseY = px, py
	if !a.mouseTracking {
		var tme TRACKMOUSEEVENT
		tme.CbSize = uint32(unsafe.Sizeof(TRACKMOUSEEVENT{}))
		tme.DwFlags = tmeLeave
		tme.HwndTrack = hwnd
		pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		a.mouseTracking = true
	}
	changed := false
	if a.menu != nil {
		hover := -1
		for i, r := range a.menu.rects {
			if pointIn(r, px, py) {
				hover = i
				break
			}
		}
		if hover != a.menuHover {
			a.menuHover = hover
			changed = true
		}
	} else {
		if h, ok := a.pointHit(px, py); ok {
			if a.hoverKind != h.kind || a.hoverPayload != h.payload {
				a.hoverKind, a.hoverPayload = h.kind, h.payload
				changed = true
			}
		} else if a.hoverKind != hitNone {
			a.hoverKind, a.hoverPayload = hitNone, 0
			changed = true
		}
	}
	if a.cursorIsHand() {
		pSetCursor.Call(a.cursorHand)
	} else {
		pSetCursor.Call(a.cursorArrow)
	}
	if changed {
		a.invalidate()
	}
}

func (a *app) onClick(px, py int) {
	if a.menu != nil {
		m := a.menu
		a.menu = nil
		a.menuHover = -1
		for i, r := range m.rects {
			if pointIn(r, px, py) && i < len(m.items) {
				it := m.items[i]
				if it.enabled {
					a.execMenu(it)
				}
				break
			}
		}
		a.hoverKind, a.hoverPayload = hitNone, 0
		a.refresh()
		return
	}
	h, ok := a.pointHit(px, py)
	if !ok {
		return
	}
	switch h.kind {
	case hitSideDrivers:
		a.view = viewDrivers
	case hitSideDevices:
		a.view = viewDevices
	case hitSideFix:
		a.view = viewFix
	case hitSideAbout:
		a.view = viewAbout
	case hitScan:
		a.startScan(true)
		return
	case hitUpdateNow:
		a.installSelected()
	case hitUpdateNowMore:
		a.openUpdateNowMenu()
	case hitRowCheck:
		if a.rep != nil && h.payload >= 0 && h.payload < len(a.rep.Devices) {
			d := &a.rep.Devices[h.payload]
			if d.Update != nil && d.Update.Installable {
				a.selected[d.InstanceID] = !a.selected[d.InstanceID]
			}
		}
	case hitRowUpdate:
		a.installOne(h.payload)
	case hitRowMore:
		a.openRowMenu(h.payload, h.rc)
	case hitRowOpen, hitIssueOpen:
		a.gotoDevice(h.payload)
	case hitSelectAll:
		a.toggleSelectAll()
	case hitUpToDateToggle:
		a.upToDateOpen = !a.upToDateOpen
	case hitDeviceRow:
		if a.rep != nil && h.payload >= 0 && h.payload < len(a.rep.Devices) {
			a.selectedDev = h.payload
		}
	case hitTab:
		if h.payload >= 0 && h.payload < len(devFilters) {
			a.devFilter = devFilters[h.payload].id
			a.devScroll = 0
			a.ensureSelectionVisibleInFilter()
		}
	case hitInstallDetail:
		a.installOne(h.payload)
	case hitCopyDetail:
		a.copyDeviceID(h.payload)
	case hitScrollTrack:
		f := a.frame
		if py < int(f.scrollThumb.Top) {
			a.scrollCurrent(-a.pageStep())
		} else if py >= int(f.scrollThumb.Bottom) {
			a.scrollCurrent(a.pageStep())
		}
	case hitToastClose:
		a.toastKind = 0
		a.toastText = ""
	case hitRepair:
		a.startRepair(h.payload, h.data)
	case hitRepairMore:
		a.openRepairMenu(h.payload, h.rc)
	}
	a.hoverKind, a.hoverPayload = hitNone, 0
	a.refresh()
}

func (a *app) execMenu(it menuItem) {
	switch it.kind {
	case hitMenuInstall:
		if it.payload < 0 {
			a.installSelected()
		} else {
			a.installOne(it.payload)
		}
	case hitMenuDetails:
		a.gotoDevice(it.payload)
	case hitMenuSelectAll:
		a.setAllSelected(true)
	case hitMenuClear:
		a.setAllSelected(false)
	case hitRepair:
		a.startRepair(it.payload, it.data)
	case hitMenuCopy:
		a.copyDeviceID(it.payload)
	}
}

func (a *app) onKey(vk int) {
	switch vk {
	case 0x74: // F5
		a.startScan(true)
	case 0x0D: // Enter
		if a.view == viewDrivers {
			a.installSelected()
		} else if a.view == viewDevices && a.selectedDev >= 0 {
			a.installOne(a.selectedDev)
		}
	case 0x26: // Up
		if a.view == viewDevices {
			a.moveSelection(-1)
		} else {
			a.scrollCurrent(-a.s(56))
		}
	case 0x28: // Down
		if a.view == viewDevices {
			a.moveSelection(1)
		} else {
			a.scrollCurrent(a.s(56))
		}
	case 0x21: // Page Up
		a.scrollCurrent(-a.pageStep())
	case 0x22: // Page Down
		a.scrollCurrent(a.pageStep())
	case 0x1B: // Escape
		if a.menu != nil {
			a.menu = nil
			a.menuHover = -1
		}
	}
	a.refresh()
}

func (a *app) pageStep() int {
	if a.frame.curViewH > 0 {
		return a.frame.curViewH * 8 / 10
	}
	return a.s(320)
}

// ---- scrolling ----------------------------------------------------------------

func (a *app) scrollCurrent(delta int) {
	max := a.frame.curContentH - a.frame.curViewH
	if max < 0 {
		max = 0
	}
	switch a.view {
	case viewDrivers:
		a.drvScroll = clampInt(a.drvScroll+delta, 0, max)
	case viewDevices:
		a.devScroll = clampInt(a.devScroll+delta, 0, max)
	case viewFix:
		a.fixScroll = clampInt(a.fixScroll+delta, 0, max)
	}
}

func (a *app) moveSelection(step int) {
	if a.rep == nil {
		return
	}
	rows := a.devRows()
	if len(rows) == 0 {
		return
	}
	idx := -1
	for i, di := range rows {
		if di == a.selectedDev {
			idx = i
			break
		}
	}
	if idx < 0 {
		idx = 0
	} else {
		idx = clampInt(idx+step, 0, len(rows)-1)
	}
	a.selectedDev = rows[idx]
	// Keep the row in view.
	rowH := a.s(44)
	top := idx * rowH
	vh := a.devViewH()
	if top < a.devScroll {
		a.devScroll = top
	}
	if top+rowH > a.devScroll+vh {
		a.devScroll = top + rowH - vh
	}
	a.devScroll = clampInt(a.devScroll, 0, maxInt(0, len(rows)*rowH-vh))
}

func (a *app) devViewH() int {
	f := a.frame
	if f.curViewH > 0 && a.view == viewDevices {
		return f.curViewH
	}
	return a.s(400)
}

// ---- menus --------------------------------------------------------------------

func (a *app) openMenu(anchor rect, items []menuItem) {
	if len(items) == 0 {
		return
	}
	w := a.s(220)
	itemH := a.s(34)
	pad := a.s(6)
	h := len(items)*itemH + 2*pad
	x := int(anchor.Right) - w
	if x < a.s(8) {
		x = a.s(8)
	}
	if x+w > a.W-a.s(8) {
		x = a.W - a.s(8) - w
	}
	y := int(anchor.Bottom) + a.s(6)
	if y+h > a.H-a.s(8) {
		y = int(anchor.Top) - a.s(6) - h
	}
	if y < a.s(8) {
		y = a.s(8)
	}
	m := &menuState{anchor: anchor, rc: rect{int32(x), int32(y), int32(x + w), int32(y + h)}, items: items}
	m.rects = make([]rect, len(items))
	for i := range items {
		ty := y + pad + i*itemH
		m.rects[i] = rect{int32(x + pad), int32(ty), int32(x + w - pad), int32(ty + itemH)}
	}
	a.menu = m
	a.menuHover = -1
}

func (a *app) openUpdateNowMenu() {
	if a.rep == nil {
		return
	}
	n := len(a.selectedOutdated())
	anyInstallable := false
	for _, di := range a.outdatedDevs() {
		if a.rep.Devices[di].Update.Installable {
			anyInstallable = true
			break
		}
	}
	items := []menuItem{
		{label: fmt.Sprintf("Install selected (%d)", n), kind: hitMenuInstall, payload: -1, enabled: n > 0 && !a.installing && !a.scanning},
		{label: "Select all outdated", kind: hitMenuSelectAll, enabled: anyInstallable && n < a.installableOutdatedCount()},
		{label: "Clear selection", kind: hitMenuClear, enabled: n > 0},
	}
	a.openMenu(a.frame.updateNow, items)
}

func (a *app) openRowMenu(di int, anchor rect) {
	if a.rep == nil || di < 0 || di >= len(a.rep.Devices) {
		return
	}
	d := &a.rep.Devices[di]
	items := []menuItem{
		{label: "Install this update", kind: hitMenuInstall, payload: di, enabled: d.Update != nil && d.Update.Installable && !a.installing && !a.scanning},
		{label: "View device details", kind: hitMenuDetails, payload: di, enabled: true},
	}
	a.openMenu(anchor, items)
}

// ---- device lists / filters ---------------------------------------------------

var devFilters = []struct{ id, label string }{
	{"all", "All"},
	{"attention", "Needs attention"},
	{"updates", "Updates"},
	{"errors", "Errors"},
	{"ok", "Up to date"},
}

func (a *app) matchFilter(d *model.Device, id string) bool {
	if d.Internal && !d.Synthetic {
		return false
	}
	switch id {
	case "all":
		return true
	case "attention":
		return d.Actionable()
	case "updates":
		return d.Update != nil
	case "errors":
		return d.HasProblem || d.Missing
	case "ok":
		return d.State == model.StateOK
	}
	return true
}

// devRows returns device indices matching the current devices-view filter, in
// report order.
func (a *app) devRows() []int {
	if a.rep == nil {
		return nil
	}
	rows := make([]int, 0, 64)
	for i := range a.rep.Devices {
		if a.matchFilter(&a.rep.Devices[i], a.devFilter) {
			rows = append(rows, i)
		}
	}
	return rows
}

func (a *app) filterCount(id string) int {
	if a.rep == nil {
		return 0
	}
	n := 0
	for i := range a.rep.Devices {
		if a.matchFilter(&a.rep.Devices[i], id) {
			n++
		}
	}
	return n
}

// outdatedDevs: devices that have an installable/available update.
// issueDevs: devices with a problem and no update. uptodateDevs: the rest.
func (a *app) outdatedDevs() []int {
	if a.rep == nil {
		return nil
	}
	var out []int
	for i := range a.rep.Devices {
		d := &a.rep.Devices[i]
		if d.Internal && !d.Synthetic {
			continue
		}
		if d.Update != nil {
			out = append(out, i)
		}
	}
	return out
}

func (a *app) issueDevs() []int {
	if a.rep == nil {
		return nil
	}
	var out []int
	for i := range a.rep.Devices {
		d := &a.rep.Devices[i]
		if d.Internal && !d.Synthetic {
			continue
		}
		if d.Update == nil && (d.Missing || d.HasProblem) {
			out = append(out, i)
		}
	}
	return out
}

func (a *app) uptodateDevs() []int {
	if a.rep == nil {
		return nil
	}
	var out []int
	for i := range a.rep.Devices {
		d := &a.rep.Devices[i]
		if d.Internal && !d.Synthetic {
			continue
		}
		if d.Update == nil && !d.Missing && !d.HasProblem {
			out = append(out, i)
		}
	}
	return out
}

func (a *app) installableOutdatedCount() int {
	n := 0
	for _, di := range a.outdatedDevs() {
		if a.rep.Devices[di].Update.Installable {
			n++
		}
	}
	return n
}

// selectedOutdated returns the outdated device indices whose checkbox is on.
func (a *app) selectedOutdated() []int {
	if a.rep == nil {
		return nil
	}
	var out []int
	for _, di := range a.outdatedDevs() {
		d := &a.rep.Devices[di]
		if d.Update.Installable && a.selected[d.InstanceID] {
			out = append(out, di)
		}
	}
	return out
}

func (a *app) toggleSelectAll() {
	n := len(a.selectedOutdated())
	if n > 0 && n == a.installableOutdatedCount() {
		a.setAllSelected(false)
	} else {
		a.setAllSelected(true)
	}
}

func (a *app) setAllSelected(on bool) {
	if a.rep == nil {
		return
	}
	for _, di := range a.outdatedDevs() {
		d := &a.rep.Devices[di]
		if d.Update.Installable {
			a.selected[d.InstanceID] = on
		}
	}
}

func (a *app) gotoDevice(di int) {
	if a.rep == nil || di < 0 || di >= len(a.rep.Devices) {
		return
	}
	a.view = viewDevices
	a.selectedDev = di
	d := &a.rep.Devices[di]
	if !a.matchFilter(d, a.devFilter) {
		a.devFilter = "all"
	}
	a.ensureSelectionVisibleInFilter()
}

func (a *app) ensureSelectionVisibleInFilter() {
	if a.selectedDev < 0 {
		return
	}
	rows := a.devRows()
	idx := -1
	found := false
	for i, di := range rows {
		if di == a.selectedDev {
			idx, found = i, true
			break
		}
	}
	if !found {
		// Selection fell outside the filter: pick the first visible device.
		if len(rows) > 0 {
			a.selectedDev = rows[0]
			idx = 0
		} else {
			a.selectedDev = -1
			a.devScroll = 0
			return
		}
	}
	rowH := a.s(44)
	top := idx * rowH
	vh := a.s(380)
	if top < a.devScroll {
		a.devScroll = top
	}
	if top+rowH > a.devScroll+vh {
		a.devScroll = top + rowH - vh
	}
	a.devScroll = clampInt(a.devScroll, 0, maxInt(0, len(rows)*rowH-vh))
}

func (a *app) selectedDevice() *model.Device {
	if a.rep == nil || a.selectedDev < 0 || a.selectedDev >= len(a.rep.Devices) {
		return nil
	}
	return &a.rep.Devices[a.selectedDev]
}

// ---- toast / clipboard ----------------------------------------------------------

func (a *app) setToast(kind int, text string) {
	a.toastKind = kind
	a.toastText = text
}

func (a *app) copyDeviceID(di int) {
	if a.rep == nil || di < 0 || di >= len(a.rep.Devices) {
		return
	}
	d := &a.rep.Devices[di]
	text := d.HardwareID
	if text == "" {
		text = d.InstanceID
	}
	if d.Synthetic || text == "" {
		text = d.HardwareID
	}
	if text == "" {
		return
	}
	a.setClipboard(text)
	a.setToast(3, "Copied to clipboard: "+text)
}

func (a *app) setClipboard(text string) {
	r, _, _ := pOpenClipboard.Call(a.hwnd)
	if r == 0 {
		return
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	buf := u16(text)
	size := uintptr(len(buf) * 2)
	hmem, _, _ := pGlobalAlloc.Call(gmemMoveable, size)
	if hmem == 0 {
		return
	}
	ptr, _, _ := pGlobalLock.Call(hmem)
	if ptr == 0 {
		return
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(buf))
	copy(dst, buf)
	pGlobalUnlock.Call(hmem)
	pSetClipboardData.Call(cfUnicodeText, hmem)
}

// showMessage displays a modal message box (used for detailed failures).
func (a *app) showMessage(title, msg string, isErr bool) {
	flags := uintptr(mbOK | mbIconInfo)
	if isErr {
		flags = mbOK | mbIconErr
	}
	pMessageBoxW.Call(a.hwnd, uintptr(unsafe.Pointer(u16ptr(msg))), uintptr(unsafe.Pointer(u16ptr(title))), flags)
}

// ---- scan / install orchestration --------------------------------------------------

func (a *app) startScan(clearLast bool) {
	if a.scanning || a.installing {
		return
	}
	a.scanning = true
	if clearLast {
		a.lastMessage = ""
		a.toastKind, a.toastText = 0, ""
	}
	a.statusMsg = ""
	a.statusIsErr = false
	a.progMu.Lock()
	a.progActive = true
	a.progFrac = 0.02
	a.progText = "Reading hardware and drivers"
	a.progMu.Unlock()
	a.refresh()

	opts := a.opts.Scan
	opts.CatalogCacheDir = filepath.Join(a.opts.DataDir, "cache")
	opts.Progress = func(stage string, done, total int) {
		text := stage
		if total > 0 {
			text = fmt.Sprintf("%s (%d/%d)", stage, done, total)
		}
		a.progMu.Lock()
		a.progText = text
		a.progFrac = progressFraction(stage, done, total)
		a.progMu.Unlock()
		pPostMessageW.Call(a.hwnd, wmAppProgress, 0, 0)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		rep, err := scan.Run(ctx, opts)
		a.mu.Lock()
		a.pendingRep, a.pendingErr = rep, err
		a.mu.Unlock()
		pPostMessageW.Call(a.hwnd, wmAppScanDone, 0, 0)
	}()
}

func progressFraction(stage string, done, total int) float64 {
	f := 0.0
	if total > 0 {
		f = float64(done) / float64(total)
	}
	switch {
	case strings.Contains(stage, "Reading hardware"):
		return 0.05
	case strings.Contains(stage, "Checking Windows Update"):
		return 0.10 + 0.08*f
	case strings.Contains(stage, "Checking Microsoft Update Catalog"):
		return 0.20 + 0.62*f
	case strings.Contains(stage, "Resolving catalog downloads"):
		return 0.84 + 0.14*f
	}
	return 0.5
}

func (a *app) progressInfo() (float64, string, bool) {
	a.progMu.Lock()
	defer a.progMu.Unlock()
	return a.progFrac, a.progText, a.progActive
}

func (a *app) finishScan() {
	a.mu.Lock()
	rep, err := a.pendingRep, a.pendingErr
	a.pendingRep, a.pendingErr = nil, nil
	a.mu.Unlock()

	a.scanning = false
	a.progMu.Lock()
	a.progActive = false
	a.progFrac = 1
	a.progMu.Unlock()

	if err != nil {
		a.statusMsg = "Scan failed: " + err.Error()
		a.statusIsErr = true
	} else if rep != nil {
		a.applyReport(rep)
	}
	a.refresh()

	// Headless snapshot mode: capture the first finished scan and exit.
	if a.opts.SnapshotPath != "" && !a.snapshotDone && a.rep != nil && err == nil {
		a.snapshotDone = true
		_ = a.takeSnapshot(a.opts.SnapshotPath)
		pPostQuitMessage.Call(0)
	}
}

// applyReport installs a report as the window's data: resets scroll offsets
// and the Update Now selection, keeps the previously selected device when it
// still exists, and applies the initial-select test hook.
func (a *app) applyReport(rep *model.Report) {
	if rep == nil {
		return
	}
	prevSelID := ""
	if d := a.selectedDevice(); d != nil {
		prevSelID = d.InstanceID
	}
	a.rep = rep
	a.drvScroll, a.devScroll, a.fixScroll = 0, 0, 0
	a.selected = map[string]bool{}
	for _, di := range a.outdatedDevs() {
		d := &a.rep.Devices[di]
		if d.Update.Installable {
			a.selected[d.InstanceID] = true
		}
	}
	a.selectedDev = -1
	if prevSelID != "" {
		for i := range a.rep.Devices {
			if a.rep.Devices[i].InstanceID == prevSelID {
				a.selectedDev = i
				break
			}
		}
	}
	if a.selectedDev < 0 {
		for i := range a.rep.Devices {
			if a.rep.Devices[i].Actionable() && !a.rep.Devices[i].Internal {
				a.selectedDev = i
				break
			}
		}
	}
	if a.selectedDev < 0 {
		for i := range a.rep.Devices {
			if !a.rep.Devices[i].Internal {
				a.selectedDev = i
				break
			}
		}
	}
	if a.opts.InitialSelect != "" && !a.initialSel {
		a.initialSel = true
		a.selectByName(a.opts.InitialSelect)
	}
	if a.selectedDev >= 0 {
		a.ensureSelectionVisibleInFilter()
	}
}

func (a *app) selectByName(sub string) {
	if a.rep == nil {
		return
	}
	sub = strings.ToLower(sub)
	for i := range a.rep.Devices {
		if strings.Contains(strings.ToLower(a.rep.Devices[i].Name), sub) && !a.rep.Devices[i].Internal {
			a.selectedDev = i
			break
		}
	}
	if a.selectedDev >= 0 {
		a.ensureSelectionVisibleInFilter()
	}
}

// installSelected queues every checked outdated driver in one elevated job.
func (a *app) installSelected() {
	if a.installing || a.scanning || a.rep == nil {
		return
	}
	var acts []apply.Action
	for _, di := range a.selectedOutdated() {
		act, err := apply.ActionFromDevice(&a.rep.Devices[di])
		if err == nil {
			acts = append(acts, act)
		}
	}
	if len(acts) == 0 {
		return
	}
	a.startApply(acts, "update")
}

// installOne queues a single device update.
func (a *app) installOne(di int) {
	if a.installing || a.scanning || a.rep == nil || di < 0 || di >= len(a.rep.Devices) {
		return
	}
	act, err := apply.ActionFromDevice(&a.rep.Devices[di])
	if err != nil {
		a.setToast(2, "Cannot install: "+err.Error())
		a.refresh()
		return
	}
	a.startApply([]apply.Action{act}, "update")
}

func (a *app) startApply(acts []apply.Action, what string) {
	job := apply.Job{Actions: acts}
	dir := filepath.Join(a.opts.DataDir, "jobs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.setToast(2, "Could not create the job directory: "+err.Error())
		a.refresh()
		return
	}
	ts := time.Now().Format("20060102-150405.000")
	jobPath := filepath.Join(dir, "job-"+ts+".json")
	resultPath := filepath.Join(dir, "result-"+ts+".json")
	jb, _ := json.MarshalIndent(job, "", "  ")
	if err := os.WriteFile(jobPath, jb, 0o600); err != nil {
		a.setToast(2, "Could not write the job file: "+err.Error())
		a.refresh()
		return
	}
	exe, err := os.Executable()
	if err != nil {
		a.setToast(2, "Could not locate windows-drivers.exe: "+err.Error())
		a.refresh()
		return
	}
	params := fmt.Sprintf("--apply \"%s\" --result \"%s\"", jobPath, resultPath)
	sei := SHELLEXECUTEINFOW{
		CbSize:       uint32(unsafe.Sizeof(SHELLEXECUTEINFOW{})),
		FMask:        0x00000040, // SEE_MASK_NOCLOSEPROCESS
		Hwnd:         a.hwnd,
		LpVerb:       u16ptr("runas"),
		LpFile:       u16ptr(exe),
		LpParameters: u16ptr(params),
		LpDirectory:  u16ptr(filepath.Dir(exe)),
		NShow:        swHide,
	}
	ok, _, errno := pShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if ok == 0 {
		if errno == syscall.Errno(errorCancelled) {
			a.statusMsg = "Elevation was cancelled — nothing was changed."
			a.statusIsErr = false
		} else {
			a.statusMsg = "Could not start the elevated installer: " + errno.Error()
			a.statusIsErr = true
		}
		a.refresh()
		return
	}
	a.installing = true
	n := len(acts)
	word := what
	if n != 1 {
		word = what + "s"
	}
	a.statusMsg = fmt.Sprintf("Waiting for elevation — confirm the UAC prompt (%d %s)…", n, word)
	a.statusIsErr = false
	a.refresh()

	hProc := sei.HProcess
	go func() {
		if hProc != 0 {
			pWaitForSingleObject.Call(hProc, 20*60*1000)
			pCloseHandle.Call(hProc)
		}
		var res *apply.Result
		var readErr string
		if b, err := os.ReadFile(resultPath); err != nil {
			readErr = "The elevated installer did not return a result."
		} else {
			var r apply.Result
			if json.Unmarshal(b, &r) == nil {
				res = &r
			} else {
				readErr = "Could not read the installer result."
			}
		}
		a.mu.Lock()
		a.pendingInst, a.pendingInstErr = res, readErr
		a.mu.Unlock()
		pPostMessageW.Call(a.hwnd, wmAppInstallDone, 0, 0)
	}()
}

func (a *app) finishInstall() {
	a.mu.Lock()
	res, readErr := a.pendingInst, a.pendingInstErr
	a.pendingInst, a.pendingInstErr = nil, ""
	a.mu.Unlock()

	a.installing = false
	a.statusMsg = ""
	if res == nil {
		msg := readErr
		if msg == "" {
			msg = "The elevated installer did not return a result."
		}
		a.setToast(2, msg)
		a.showMessage("Install failed", msg, true)
		a.refresh()
		return
	}
	var okMsgs, failMsgs []string
	restarting := false
	anyInstall := false
	for _, ar := range res.Actions {
		if ar.Kind == repair.KindRestartWindows {
			restarting = true
		}
		if ar.Kind == apply.KindWUInstall || ar.Kind == apply.KindCatalogInstall {
			anyInstall = true
		}
		if ar.OK {
			okMsgs = append(okMsgs, ar.Message)
		} else {
			title := ar.Title
			if title == "" {
				title = "Device"
			}
			failMsgs = append(failMsgs, title+": "+ar.Message)
		}
	}
	if len(failMsgs) > 0 {
		msg := strings.Join(failMsgs, "\n\n")
		if res.RestorePoint.Message != "" {
			msg += "\n\nRestore point: " + res.RestorePoint.Message
			if res.RestorePoint.LatestTime != "" {
				msg += " (" + res.RestorePoint.LatestTime + ")"
			}
		}
		if res.LogPath != "" {
			msg += "\n\nLog: " + res.LogPath
		}
		short := failMsgs[0]
		if r := []rune(short); len(r) > 120 {
			short = string(r[:120]) + "…"
		}
		if len(okMsgs) > 0 {
			short = fmt.Sprintf("%d of %d actions succeeded. %s", len(okMsgs), len(res.Actions), short)
		}
		a.lastMessage = short
		a.setToast(2, short)
		title := "Repair failed"
		if anyInstall {
			title = "Driver update failed"
		}
		a.showMessage(title, msg, true)
		a.refresh()
		return
	}
	msg := "Done."
	if len(okMsgs) > 0 {
		msg = strings.Join(okMsgs, " ")
	}
	if restarting {
		msg = "Windows will restart in 5 seconds to finish."
		a.lastMessage = msg
		a.setToast(1, msg)
		a.statusMsg = ""
		a.refresh()
		return
	}
	if res.RebootRequired && !strings.Contains(strings.ToLower(msg), "restart") {
		msg += " A restart is required to finish."
	}
	a.lastMessage = msg
	a.setToast(1, msg)
	// Rescan so the lists reflect the new device and driver state.
	a.startScan(false)
}

// confirm shows a Yes/No question box; defaultYes selects the default button.
func (a *app) confirm(title, text string, defaultYes bool) bool {
	flags := uintptr(0x4 | 0x20) // MB_YESNO | MB_ICONQUESTION
	if !defaultYes {
		flags |= 0x100 // MB_DEFBUTTON2
	}
	r, _, _ := pMessageBoxW.Call(a.hwnd, uintptr(unsafe.Pointer(u16ptr(text))), uintptr(unsafe.Pointer(u16ptr(title))), flags)
	return r == 6 // IDYES
}

// startRepair runs one repair action for a device through the elevated helper.
func (a *app) startRepair(devIdx int, kind string) {
	if a.installing || a.scanning || a.rep == nil || devIdx < 0 || devIdx >= len(a.rep.Devices) || kind == "" {
		return
	}
	d := &a.rep.Devices[devIdx]
	switch kind {
	case repair.KindRestartWindows:
		if !a.confirm("Restart Windows?",
			fmt.Sprintf("Windows will restart in 5 seconds to finish setting up %s.\n\nSave your work before continuing.", d.Name), false) {
			return
		}
	case repair.KindReinstallDevice:
		if !a.confirm("Reinstall device?",
			fmt.Sprintf("Windows will remove \"%s\" and scan for hardware changes so its driver binds from scratch.\n\nInstalled driver packages stay in the driver store; no restore point is needed for this repair.", d.Name), true) {
			return
		}
	}
	a.startApply([]apply.Action{{Kind: kind, InstanceID: d.InstanceID, Title: d.Name}}, "repair")
}

// openRepairMenu opens the chevron menu of a Fix card.
func (a *app) openRepairMenu(di int, anchor rect) {
	if a.rep == nil || di < 0 || di >= len(a.rep.Devices) {
		return
	}
	d := &a.rep.Devices[di]
	rec := repair.Recommend(d)
	var items []menuItem
	for _, alt := range rec.Alts {
		items = append(items, menuItem{label: alt.Label, kind: hitRepair, payload: di, data: alt.Kind, enabled: true})
	}
	items = append(items,
		menuItem{label: "View device details", kind: hitMenuDetails, payload: di, enabled: true},
		menuItem{label: "Copy hardware ID", kind: hitMenuCopy, payload: di, enabled: true},
	)
	a.openMenu(anchor, items)
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func appVersion() string { return version.Version }
