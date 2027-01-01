//go:build windows

package ui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// ---- Win32 constants --------------------------------------------------------

const (
	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000
	wsClipChildren     = 0x02000000
	wsClipSiblings     = 0x04000000

	swShow    = 5
	swHide    = 0
	swShowMin = 6

	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmSetFont       = 0x0030
	wmGetMinMaxInfo = 0x0024
	wmCommand       = 0x0111
	wmKeyDown       = 0x0100
	wmMouseMove     = 0x0200
	wmMouseLeave    = 0x02A3
	wmLButtonDown   = 0x0201
	wmRButtonDown   = 0x0204
	wmSetCursor     = 0x0020
	wmMouseWheel    = 0x020A
	wmDrawItem      = 0x002B
	wmPrint         = 0x0317
	wmPrintClient   = 0x0318
	wmNotify        = 0x004E
	wmEraseBkgnd    = 0x0014
	wmDpiChanged    = 0x02E0

	wmApp            = 0x8000
	wmAppProgress    = wmApp + 1
	wmAppScanDone    = wmApp + 2
	wmAppInstallDone = wmApp + 3

	bnClicked   = 0
	bsOwnerDraw = 0x0B

	cdsPostPaint    = 0x00000020
	cdsItemPrePaint = 0x00010000
	cdsSubItem      = 0x00020000

	cdrfDefault    = 0x0
	cdrfNewFont    = 0x2
	cdrfSkipDflt   = 0x4
	cdrfNotifyPost = 0x10
	cdrfNotifyItem = 0x20
	cdrfNotifySub  = 0x20 // CDRF_NOTIFYITEMDRAW and CDRF_NOTIFYSUBITEMDRAW share 0x20

	lisSelected = 0x0002
	lisFocused  = 0x0001

	lvsReport          = 0x0001
	lvsSingleSel       = 0x0004
	lvsShowSelAlways   = 0x0008
	lvsNoSortHeader    = 0x8000
	lvsExFullRowSelect = 0x00000020
	lvsExLabelTip      = 0x00004000
	lvsExDoubleBuffer  = 0x00010000

	lvmFirst                    = 0x1000
	lvmSetImageList             = lvmFirst + 3
	lvmDeleteAllItems           = lvmFirst + 9
	lvmGetNextItem              = lvmFirst + 12
	lvmEnsureVisible            = lvmFirst + 19
	lvmSetColumnWidth           = lvmFirst + 30
	lvmGetHeader                = lvmFirst + 31
	lvmSetItemState             = lvmFirst + 43
	lvmGetSelectedCount         = lvmFirst + 50
	lvmSetExtendedListViewStyle = lvmFirst + 54
	lvmSetBKColor               = lvmFirst + 1
	lvmSetTextColor             = lvmFirst + 36
	lvmSetTextBKColor           = lvmFirst + 38
	lvmInsertItemW              = lvmFirst + 77
	lvmInsertColumnW            = lvmFirst + 97
	lvmSetItemTextW             = lvmFirst + 116
	lvmGetItemCount             = lvmFirst + 4
	lvmGetItemRect              = lvmFirst + 14

	lvifText    = 0x0001
	lvifImage   = 0x0002
	lvcfFmt     = 0x0001
	lvcfWidth   = 0x0002
	lvcfText    = 0x0004
	lvcfSubItem = 0x0008
	lvcfImage   = 0x0010
	lvcfTextMax = 0x0080

	imageNone = -2

	lvsilSmall = 1
	ilcColor32 = 0x0020

	lvifWidth = 0x0002

	nimFirst       = 0
	nmFirst        = 0
	nmCustomDraw   = ^uint32(11) // NM_FIRST - 12
	nmDblClk       = ^uint32(2)  // NM_FIRST - 3
	lvnFirst       = ^uint32(99) // LVN_FIRST
	lvnItemChanged = lvnFirst - 1
	lvnKeyDown     = lvnFirst - 55

	idlArrow = 32512
	idlHand  = 32649

	spiGetWorkArea = 0x0030

	colorHighlight   = 13
	colorHighlightTx = 14

	dtLeft         = 0x00000000
	dtTop          = 0x00000000
	dtCenter       = 0x00000001
	dtRight        = 0x00000002
	dtVCenter      = 0x00000004
	dtBottom       = 0x00000008
	dtWordBreak    = 0x00000010
	dtSingleLine   = 0x00000020
	dtExpandTabs   = 0x00000040
	dtNoPrefix     = 0x00000800
	dtEndEllipsis  = 0x00008000
	dtCalcRect     = 0x00000400
	dtPathEllipsis = 0x00004000
	dtEditControl  = 0x00002000

	transparent = 1

	fwNormal   = 400
	fwSemibold = 600

	cleartypeQuality = 5
	defaultCharset   = 1

	tmeLeave = 0x00000002

	seeMaskAsync     = 0x00001000
	seeMaskNoClose   = 0x00000040
	swShowNoActivate = 4
	swShowNormal     = 1

	errorCancelled = 1223

	iccListViewClasses = 0x00000001
	iccWin32Common     = 0x00004000
	iccStandardClasses = 0x00008000

	mbOK       = 0x0
	mbIconErr  = 0x10
	mbIconInfo = 0x40
)

// ---- structs ---------------------------------------------------------------

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type DRAWITEMSTRUCT struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemAction uint32
	ItemState  uint32
	HwndItem   uintptr
	HDC        uintptr
	RcItem     rect
	ItemData   uintptr
}

type rect struct{ Left, Top, Right, Bottom int32 }
type point struct{ X, Y int32 }

type MINMAXINFO struct {
	PtReserved     point
	PtMaxSize      point
	PtMaxPosition  point
	PtMinTrackSize point
	PtMaxTrackSize point
}

type NMHDR struct {
	HwndFrom uintptr
	IdFrom   uintptr
	Code     uint32
	_        uint32
}

type NMCUSTOMDRAW struct {
	Hdr        NMHDR
	DrawStage  uint32
	_          uint32
	HDC        uintptr
	Rc         rect
	ItemSpec   uintptr
	ItemState  uint32
	_          uint32
	LItemParam uintptr
}

type NMLVCUSTOMDRAW struct {
	Nmcd      NMCUSTOMDRAW
	ClrText   uint32
	ClrTextBk uint32
	ISubItem  int32
	_         uint32
	// further fields exist but are unused
}

type NMLISTVIEW struct {
	Hdr       NMHDR
	IItem     int32
	ISubItem  int32
	UNewState uint32
	UOldState uint32
	UChanged  uint32
	PtAction  point
	_         uint32
	LParam    uintptr
}

type NMLVKEYDOWN struct {
	Hdr   NMHDR
	WVKey uint16
	Flags uint32
}

type LVCOLUMNW struct {
	Mask       uint32
	Fmt        int32
	Cx         int32
	_          int32
	PszText    *uint16
	CchTextMax int32
	ISubItem   int32
	IImage     int32
	IOrder     int32
	CxMin      int32
	CxDefault  int32
	CxIdeal    int32
	_          int32
}

type LVITEMW struct {
	Mask       uint32
	IItem      int32
	ISubItem   int32
	State      uint32
	StateMask  uint32
	_          uint32
	PszText    *uint16
	CchTextMax int32
	IImage     int32
	LParam     uintptr
	IIndent    int32
	IGroupId   int32
	CColumns   uint32
	_          uint32
	PuColumns  uintptr
	PiColFmt   uintptr
	IGroup     int32
	_          int32
}

type RECT = rect

type TRACKMOUSEEVENT struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

type SHELLEXECUTEINFOW struct {
	CbSize         uint32
	FMask          uint32
	Hwnd           uintptr
	LpVerb         *uint16
	LpFile         *uint16
	LpParameters   *uint16
	LpDirectory    *uint16
	NShow          int32
	HInstApp       uintptr
	LpIDList       uintptr
	LpClass        *uint16
	HkeyClass      uintptr
	DwHotKey       uint32
	HIconOrMonitor uintptr
	HProcess       uintptr
}

type INITCOMMONCONTROLSEX struct {
	DwSize uint32
	DwICC  uint32
}

type PAINTSTRUCT struct {
	HDC         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type MSG struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

const (
	psrccopy      = 0x00CC0020
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
	swpNoMove     = 0x0002
	swpNoSize     = 0x0001
	csHRedraw     = 0x0002
	csVRedraw     = 0x0001
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
	wmSetIcon     = 0x0080
	iconSmallSize = 0
	iconBigSize   = 1
)

type gdiplusStartupInput struct {
	GdiplusVersion           uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs   int32
}

// ---- DLL procs -------------------------------------------------------------

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	gdiplus  = windows.NewLazySystemDLL("gdiplus.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClassExW          = user32.NewProc("RegisterClassExW")
	pCreateWindowExW           = user32.NewProc("CreateWindowExW")
	pDefWindowProcW            = user32.NewProc("DefWindowProcW")
	pShowWindow                = user32.NewProc("ShowWindow")
	pUpdateWindow              = user32.NewProc("UpdateWindow")
	pGetMessageW               = user32.NewProc("GetMessageW")
	pTranslateMessage          = user32.NewProc("TranslateMessage")
	pDispatchMessageW          = user32.NewProc("DispatchMessageW")
	pIsDialogMessageW          = user32.NewProc("IsDialogMessageW")
	pPostMessageW              = user32.NewProc("PostMessageW")
	pPostQuitMessage           = user32.NewProc("PostQuitMessage")
	pSetWindowTextW            = user32.NewProc("SetWindowTextW")
	pGetWindowTextW            = user32.NewProc("GetWindowTextW")
	pSendMessageW              = user32.NewProc("SendMessageW")
	pMoveWindow                = user32.NewProc("MoveWindow")
	pEnableWindow              = user32.NewProc("EnableWindow")
	pInvalidateRect            = user32.NewProc("InvalidateRect")
	pGetClientRect             = user32.NewProc("GetClientRect")
	pGetWindowRect             = user32.NewProc("GetWindowRect")
	pBeginPaint                = user32.NewProc("BeginPaint")
	pEndPaint                  = user32.NewProc("EndPaint")
	pDrawTextW                 = user32.NewProc("DrawTextW")
	pCreateFontW               = gdi32.NewProc("CreateFontW")
	pLoadCursorW               = user32.NewProc("LoadCursorW")
	pLoadIconW                 = user32.NewProc("LoadIconW")
	pLoadImageW                = user32.NewProc("LoadImageW")
	pDrawIconEx                = user32.NewProc("DrawIconEx")
	pGetDpiForWindow           = user32.NewProc("GetDpiForWindow")
	pAdjustWindowRectExForDpi  = user32.NewProc("AdjustWindowRectExForDpi")
	pTrackMouseEvent           = user32.NewProc("TrackMouseEvent")
	pSetFocus                  = user32.NewProc("SetFocus")
	pGetFocus                  = user32.NewProc("GetFocus")
	pMessageBoxW               = user32.NewProc("MessageBoxW")
	pSystemParametersInfoW     = user32.NewProc("SystemParametersInfoW")
	pGetSystemMetrics          = user32.NewProc("GetSystemMetrics")
	pSetProcessDpiAwarenessCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetCursorPos              = user32.NewProc("GetCursorPos")
	pScreenToClient            = user32.NewProc("ScreenToClient")
	pSetCursor                 = user32.NewProc("SetCursor")
	pDestroyWindow             = user32.NewProc("DestroyWindow")
	pGetDC                     = user32.NewProc("GetDC")
	pReleaseDC                 = user32.NewProc("ReleaseDC")
	pFillRect                  = user32.NewProc("FillRect")
	pDrawFocusRect             = user32.NewProc("DrawFocusRect")
	pSetTimer                  = user32.NewProc("SetTimer")
	pKillTimer                 = user32.NewProc("KillTimer")

	pGetSysColor        = user32.NewProc("GetSysColor")
	pSetWindowPos       = user32.NewProc("SetWindowPos")
	pGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
	pAdjustWindowRectEx = user32.NewProc("AdjustWindowRectEx")
	pOpenClipboard      = user32.NewProc("OpenClipboard")
	pEmptyClipboard     = user32.NewProc("EmptyClipboard")
	pSetClipboardData   = user32.NewProc("SetClipboardData")
	pCloseClipboard     = user32.NewProc("CloseClipboard")
	pGlobalAlloc        = kernel32.NewProc("GlobalAlloc")
	pGlobalLock         = kernel32.NewProc("GlobalLock")
	pGlobalUnlock       = kernel32.NewProc("GlobalUnlock")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pCreatePen              = gdi32.NewProc("CreatePen")
	pPolyline               = gdi32.NewProc("Polyline")
	pPolygon                = gdi32.NewProc("Polygon")
	pGetStockObject         = gdi32.NewProc("GetStockObject")
	pRectangle              = gdi32.NewProc("Rectangle")
	pGetTextExtentPoint32W  = gdi32.NewProc("GetTextExtentPoint32W")
	pSetBkColor             = gdi32.NewProc("SetBkColor")
	pSaveDC                 = gdi32.NewProc("SaveDC")
	pRestoreDC              = gdi32.NewProc("RestoreDC")
	pSetViewportOrgEx       = gdi32.NewProc("SetViewportOrgEx")
	pIntersectClipRect      = gdi32.NewProc("IntersectClipRect")
	pCreateDIBSection       = gdi32.NewProc("CreateDIBSection")

	pClientToScreen   = user32.NewProc("ClientToScreen")
	pIsWindowVisible  = user32.NewProc("IsWindowVisible")
	pPrintWindow      = user32.NewProc("PrintWindow")
	pGetWindowLongPtr = user32.NewProc("GetWindowLongPtrW")

	pInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
	pImageListCreate      = comctl32.NewProc("ImageList_Create")
	pImageListDestroy     = comctl32.NewProc("ImageList_Destroy")

	pShellExecuteExW = shell32.NewProc("ShellExecuteExW")

	pDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

	pGdiplusStartup       = gdiplus.NewProc("GdiplusStartup")
	pGdipCreateFromHDC    = gdiplus.NewProc("GdipCreateFromHDC")
	pGdipDeleteGraphics   = gdiplus.NewProc("GdipDeleteGraphics")
	pGdipSetSmoothingMode = gdiplus.NewProc("GdipSetSmoothingMode")
	pGdipCreateSolidFill  = gdiplus.NewProc("GdipCreateSolidFill")
	pGdipDeleteBrush      = gdiplus.NewProc("GdipDeleteBrush")
	pGdipFillRectangleI   = gdiplus.NewProc("GdipFillRectangleI")
	pGdipFillEllipseI     = gdiplus.NewProc("GdipFillEllipseI")

	pWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	pCloseHandle         = kernel32.NewProc("CloseHandle")
	pGetLastError        = kernel32.NewProc("GetLastError")
	pGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
)

// ---- small helpers ----------------------------------------------------------

func rgb(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }

// argb converts a COLORREF into GDI+ ARGB with full opacity.
func argb(c uint32) uint32 {
	r := c & 0xFF
	g := (c >> 8) & 0xFF
	b := (c >> 16) & 0xFF
	return 0xFF000000 | r<<16 | g<<8 | b
}

func u16(s string) []uint16 {
	r, _ := windows.UTF16FromString(s)
	return r
}

func u16ptr(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func utf16Array(s string) []uint16 { return u16(s) }

func loword(v uintptr) int               { return int(v & 0xFFFF) }
func hiword(v uintptr) int               { return int((v >> 16) & 0xFFFF) }
func lparamPtr(l uintptr) unsafe.Pointer { return unsafe.Pointer(l) }

// gdiplusToken is returned by GdiplusStartup and never shut down (process exit).
var gdiplusToken uintptr
var gdiplusReady bool

func initGdiplus() {
	if gdiplusReady {
		return
	}
	var in gdiplusStartupInput
	in.GdiplusVersion = 1
	var tok uintptr
	status, _, _ := pGdiplusStartup.Call(uintptr(unsafe.Pointer(&tok)), uintptr(unsafe.Pointer(&in)), 0)
	if status == 0 {
		gdiplusToken = tok
		gdiplusReady = true
	}
}

// gfx wraps a GDI+ drawing context on an HDC and draws solid, antialiased
// rounded rectangles using only integer-argument GDI+ calls (float arguments
// cannot be passed through syscall.SyscallN on Windows).
type gfx struct {
	g uintptr
}

func newGfx(hdc uintptr) *gfx {
	initGdiplus()
	if !gdiplusReady {
		return nil
	}
	var g uintptr
	st, _, _ := pGdipCreateFromHDC.Call(hdc, uintptr(unsafe.Pointer(&g)))
	if st != 0 || g == 0 {
		return nil
	}
	pGdipSetSmoothingMode.Call(g, 4) // SmoothingModeAntiAlias
	return &gfx{g: g}
}

func (g *gfx) close() {
	if g != nil && g.g != 0 {
		pGdipDeleteGraphics.Call(g.g)
		g.g = 0
	}
}

func (g *gfx) brush(argbColor uint32) uintptr {
	var b uintptr
	st, _, _ := pGdipCreateSolidFill.Call(uintptr(argbColor), uintptr(unsafe.Pointer(&b)))
	if st != 0 {
		return 0
	}
	return b
}

func (g *gfx) fillRect(x, y, w, h int, c uint32) {
	if g == nil || w <= 0 || h <= 0 {
		return
	}
	b := g.brush(argb(c))
	if b == 0 {
		return
	}
	pGdipFillRectangleI.Call(g.g, b, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
	pGdipDeleteBrush.Call(b)
}

func (g *gfx) fillRound(x, y, w, h, r int, c uint32) {
	if g == nil || w <= 0 || h <= 0 {
		return
	}
	if r <= 0 {
		g.fillRect(x, y, w, h, c)
		return
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	b := g.brush(argb(c))
	if b == 0 {
		return
	}
	// Union of two rectangles and four corner circles equals a rounded rect.
	pGdipFillRectangleI.Call(g.g, b, uintptr(x+r), uintptr(y), uintptr(w-2*r), uintptr(h))
	pGdipFillRectangleI.Call(g.g, b, uintptr(x), uintptr(y+r), uintptr(r), uintptr(h-2*r))
	pGdipFillRectangleI.Call(g.g, b, uintptr(x+w-r), uintptr(y+r), uintptr(r), uintptr(h-2*r))
	pGdipFillEllipseI.Call(g.g, b, uintptr(x), uintptr(y), uintptr(2*r), uintptr(2*r))
	pGdipFillEllipseI.Call(g.g, b, uintptr(x+w-2*r), uintptr(y), uintptr(2*r), uintptr(2*r))
	pGdipFillEllipseI.Call(g.g, b, uintptr(x), uintptr(y+h-2*r), uintptr(2*r), uintptr(2*r))
	pGdipFillEllipseI.Call(g.g, b, uintptr(x+w-2*r), uintptr(y+h-2*r), uintptr(2*r), uintptr(2*r))
	pGdipDeleteBrush.Call(b)
}

// card draws a rounded panel with a 1px border.
func (g *gfx) card(x, y, w, h, r int, fill, border uint32) {
	g.fillRound(x, y, w, h, r, border)
	g.fillRound(x+1, y+1, w-2, h-2, r-1, fill)
}

func (g *gfx) circle(cx, cy, r int, c uint32) {
	if g == nil {
		return
	}
	b := g.brush(argb(c))
	if b == 0 {
		return
	}
	pGdipFillEllipseI.Call(g.g, b, uintptr(cx-r), uintptr(cy-r), uintptr(2*r), uintptr(2*r))
	pGdipDeleteBrush.Call(b)
}

// ---- GDI text helpers -------------------------------------------------------

// drawText draws text in rc with the given font and colour, returning the
// height used. flags must include DT_NOPREFIX (added automatically when
// missing is not needed; callers pass full flags).
func drawText(hdc, font uintptr, color uint32, text string, rc rect, flags uint32) int {
	if text == "" {
		return 0
	}
	if font != 0 {
		pSelectObject.Call(hdc, font)
	}
	pSetBkMode.Call(hdc, transparent)
	pSetTextColor.Call(hdc, uintptr(color))
	buf := u16(text)
	if len(buf) == 0 {
		return 0
	}
	r := rc
	ret, _, _ := pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)-1), uintptr(unsafe.Pointer(&r)), uintptr(flags|dtNoPrefix))
	return int(int32(ret))
}

// measureText returns the width/height of text when drawn in a box of the
// given width (-1 for unconstrained single line).
func measureText(hdc, font uintptr, text string, width int, flags uint32) (int, int) {
	if text == "" {
		return 0, 0
	}
	if font != 0 {
		pSelectObject.Call(hdc, font)
	}
	buf := u16(text)
	r := rect{0, 0, int32(width), 0}
	if width <= 0 {
		r.Right = 0
	}
	ret, _, _ := pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)-1), uintptr(unsafe.Pointer(&r)), uintptr(flags|dtCalcRect|dtNoPrefix))
	return int(r.Right - r.Left), int(int32(ret))
}

// textWidth measures a single line of text with the given font.
func textWidth(hdc, font uintptr, text string) int {
	if text == "" {
		return 0
	}
	if font != 0 {
		pSelectObject.Call(hdc, font)
	}
	buf := u16(text)
	var sz point
	// SIZE has the same layout as point (two LONGs).
	ret, _, _ := pGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)-1), uintptr(unsafe.Pointer(&sz)))
	if ret == 0 {
		return 0
	}
	return int(sz.X)
}

func fillRectColor(hdc uintptr, rc rect, color uint32) {
	br, _, _ := pCreateSolidBrush.Call(uintptr(color))
	if br == 0 {
		return
	}
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), br)
	pDeleteObject.Call(br)
}

func sysColor(idx int) uint32 {
	// GetSysColor is in user32.
	r, _, _ := pGetSysColor.Call(uintptr(idx))
	return uint32(r)
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

const (
	prfClient    = 0x04
	prfErase     = 0x08
	prfChildren  = 0x10
	prfNonClient = 0x02
)
