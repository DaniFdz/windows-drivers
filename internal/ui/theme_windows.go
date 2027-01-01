//go:build windows

package ui

import (
	"math"
	"strings"
	"unsafe"
)

// HeroUI v3 dark-theme tokens, converted from the published oklch values to
// sRGB. Soft variants are mixed over the surface colour, like color-mix() does.
var (
	colBg            = rgb(0x06, 0x06, 0x07) // --background
	colSide          = rgb(0x0C, 0x0C, 0x0E) // sidebar, between background and secondary
	colSurface       = rgb(0x18, 0x18, 0x1B) // --surface
	colSurfaceHover  = rgb(0x23, 0x23, 0x25) // --surface-secondary
	colSurfaceHigh   = rgb(0x26, 0x27, 0x28) // --surface-tertiary
	colOverlay       = rgb(0x21, 0x21, 0x25) // floating menus
	colDefault       = rgb(0x27, 0x27, 0x2A) // --default
	colDefaultHover  = rgb(0x32, 0x32, 0x36)
	colDefaultPress  = rgb(0x1E, 0x1E, 0x21)
	colForeground    = rgb(0xFC, 0xFC, 0xFC)
	colMuted         = rgb(0x9F, 0x9F, 0xA9)
	colFaint         = rgb(0x70, 0x70, 0x79)
	colBorder        = rgb(0x28, 0x28, 0x2C)
	colSeparator     = rgb(0x21, 0x21, 0x24)
	colSegment       = rgb(0x46, 0x46, 0x4C)
	colRing          = rgb(0x33, 0x33, 0x37) // surface ring: foreground 14% over surface
	colRingHover     = rgb(0x45, 0x45, 0x4B)
	colAccent        = rgb(0x04, 0x85, 0xF7)
	colAccentHover   = rgb(0x2D, 0x97, 0xF8)
	colAccentPress   = rgb(0x03, 0x6F, 0xCE)
	colAccentSoft    = rgb(0x0D, 0x24, 0x3D)
	colAccentSoftHi  = rgb(0x12, 0x30, 0x50)
	colAccentSoftFg  = rgb(0x5F, 0xB4, 0xFF)
	colSuccess       = rgb(0x17, 0xC9, 0x64)
	colSuccessSoft   = rgb(0x12, 0x2C, 0x20)
	colSuccessSoftFg = rgb(0x3B, 0xDD, 0x85)
	colWarning       = rgb(0xF7, 0xB7, 0x50)
	colWarningSoft   = rgb(0x30, 0x27, 0x19)
	colDanger        = rgb(0xDB, 0x3B, 0x3E)
	colDangerHover   = rgb(0xE2, 0x5B, 0x5E)
	colDangerPress   = rgb(0xB7, 0x2F, 0x32)
	colDangerSoft    = rgb(0x33, 0x18, 0x1B)
	colDangerSoftFg  = rgb(0xF0, 0x6C, 0x6F)
	colScrollThumb   = rgb(0x36, 0x36, 0x3B)
	colScrollThumbHi = rgb(0x4C, 0x4C, 0x54)
	colToastInfo     = rgb(0x0D, 0x24, 0x3D)
)

// blend mixes fg into bg (sRGB) by t in [0,1]; both are COLORREF values.
func blend(bg, fg uint32, t float64) uint32 {
	if t <= 0 {
		return bg
	}
	if t >= 1 {
		return fg
	}
	mix := func(a, b uint32) uint32 {
		return uint32(math.Round(float64(a)*(1-t) + float64(b)*t))
	}
	return rgb(mix(bg&0xFF, fg&0xFF), mix((bg>>8)&0xFF, (fg>>8)&0xFF), mix((bg>>16)&0xFF, (fg>>16)&0xFF))
}

// lighten moves a colour toward white.
func lighten(c uint32, t float64) uint32 { return blend(c, colForeground, t) }

// ---- glyphs ----------------------------------------------------------------

type glyphKind int

const (
	glyphTarget glyphKind = iota
	glyphChip
	glyphInfo
	glyphSpeaker
	glyphGlobe
	glyphBluetooth
	glyphMonitor
	glyphDrive
	glyphKeyboard
	glyphLock
	glyphDownload
	glyphCheck
	glyphAlert
	glyphShield
	glyphUSB
	glyphWrench
)

// glyph renders a small line/solid icon centred at (cx, cy) inside a box of
// "size" pixels (designed for 22 px, scaled proportionally).
func (a *app) glyph(hdc uintptr, kind glyphKind, cx, cy, size int, color, bg uint32) {
	if size <= 0 {
		return
	}
	q := float64(size) / 22.0
	r := func(v float64) int { return int(math.Round(v * q)) }
	x := func(v float64) int { return cx + r(v) }
	y := func(v float64) int { return cy + r(v) }

	// GDI+ shapes first...
	g := newGfx(hdc)
	switch kind {
	case glyphTarget:
		g.ring(cx, cy, r(9), r(7), color, bg)
		g.circle(cx, cy, r(2.4), color)
		g.circle(x(-9), cy, r(1.3), color)
		g.circle(x(9), cy, r(1.3), color)
		g.circle(cx, y(-9), r(1.3), color)
		g.circle(cx, y(9), r(1.3), color)
	case glyphChip:
		g.ringRect(x(-7), y(-7), r(14), r(14), r(3), r(2), color, bg)
		for _, off := range []float64{-4, 0, 4} {
			g.fillRect(x(-10), y(off)-r(1), r(3), r(2), color)
			g.fillRect(x(7), y(off)-r(1), r(3), r(2), color)
			g.fillRect(x(off)-r(1), y(-10), r(2), r(3), color)
			g.fillRect(x(off)-r(1), y(7), r(2), r(3), color)
		}
	case glyphInfo:
		g.ring(cx, cy, r(9), r(7), color, bg)
		g.circle(cx, y(-3.5), r(1.4), color)
		g.fillRound(x(-1), y(-0.5), r(2), r(6), r(1), color)
	case glyphSpeaker:
		g.fillRound(x(-10), y(-3), r(5), r(6), r(1.5), color)
		g.fillRect(x(0), y(-7), r(2), r(14), color)
		// cone into a single polygon drawn after (GDI)
	case glyphGlobe:
		g.ring(cx, cy, r(9), r(7), color, bg)
		g.fillRect(x(-7), y(-1), r(14), r(2), color)
		g.fillRect(x(-1), y(-9), r(2), r(18), color)
	case glyphBluetooth:
		// GDI strokes below
	case glyphMonitor:
		g.ringRect(x(-10), y(-8), r(20), r(13), r(3), r(2), color, bg)
		g.fillRect(x(-2), y(5), r(4), r(3), color)
		g.fillRound(x(-6), y(8), r(12), r(2), r(1), color)
	case glyphDrive:
		g.ringRect(x(-9), y(-5), r(18), r(10), r(3), r(2), color, bg)
		g.circle(x(5), cy, r(1.4), color)
	case glyphKeyboard:
		g.ringRect(x(-10), y(-6), r(20), r(12), r(3), r(2), color, bg)
		for _, px := range []float64{-6, -2, 2, 6} {
			g.circle(x(px), y(-2), r(0.9), color)
		}
		g.fillRect(x(-5), y(2), r(10), r(1.6), color)
	case glyphLock:
		g.ring(cx, cy-5, r(5.5), r(3.6), color, bg)
		g.fillRound(x(-7), y(-1), r(14), r(10), r(2.5), color)
	case glyphDownload:
		g.fillRect(x(-1), y(-9), r(2), r(8), color)
		g.fillRound(x(-6), y(4), r(12), r(2), r(1), color)
	case glyphCheck:
		g.ring(cx, cy, r(9), r(7), color, bg)
	case glyphAlert:
		g.ring(cx, cy, r(9), r(7), color, bg)
		g.circle(cx, y(-3.5), r(1.4), color)
		g.fillRound(x(-1), y(-0.5), r(2), r(5.5), r(1), color)
	case glyphShield:
		g.ringRect(x(-9), y(-9), r(18), r(18), r(5), r(2), color, bg)
	case glyphUSB:
		g.circle(cx, y(8), r(2.2), color)
		g.fillRect(cx-r(1), y(-3), r(2), r(11), color)
		g.fillRect(x(-6), y(2), r(6), r(1.6), color)
		g.circle(x(-7), y(2), r(2), color)
		g.fillRect(x(0), y(-2), r(6), r(1.6), color)
		g.fillRect(x(5), y(-5), r(2), r(4), color)
	case glyphWrench:
		// Open-end wrench: ring head with the jaw cut open, diagonal handle.
		hx, hy := x(3), y(-4)
		g.ring(hx, hy, r(5.6), r(2.7), color, bg)
		g.fillRound(hx+r(1), hy-r(11), r(7), r(9), r(1), bg)
		h1x, h1y := hx-r(2), hy+r(2)
		h2x, h2y := x(-8), y(8)
		for i := 0; i <= 9; i++ {
			t := float64(i) / 9.0
			px := float64(h1x) + (float64(h2x)-float64(h1x))*t
			py := float64(h1y) + (float64(h2y)-float64(h1y))*t
			g.circle(int(math.Round(px)), int(math.Round(py)), r(2), color)
		}
	}
	g.close()

	// ...then GDI polygons/strokes.
	switch kind {
	case glyphSpeaker:
		poly := []point{{int32(x(0)), int32(y(-9))}, {int32(x(6)), int32(y(-5))}, {int32(x(6)), int32(y(5))}, {int32(x(0)), int32(y(9))}}
		fillPoly(hdc, color, poly)
		strokePoly(hdc, color, maxInt(r(1.6), 1), []point{{int32(x(8)), int32(y(-3))}, {int32(x(10)), int32(y(-1))}, {int32(x(10)), int32(y(1))}, {int32(x(8)), int32(y(3))}})
	case glyphBluetooth:
		w := maxInt(r(2), 1)
		strokePoly(hdc, color, w, []point{{int32(cx), int32(y(-9))}, {int32(cx), int32(y(9))}})
		strokePoly(hdc, color, w, []point{{int32(x(-5)), int32(y(-4))}, {int32(x(4)), int32(y(-9))}, {int32(x(4)), int32(y(9))}, {int32(x(-5)), int32(y(4))}})
	case glyphDownload:
		fillPoly(hdc, color, []point{{int32(x(-4)), int32(y(-2))}, {int32(x(4)), int32(y(-2))}, {int32(cx), int32(y(3))}})
	case glyphCheck:
		strokePoly(hdc, color, maxInt(r(2.4), 2), []point{{int32(x(-4)), int32(cy)}, {int32(x(-1)), int32(y(4))}, {int32(x(5)), int32(y(-4))}})
	case glyphLock:
		// body already drawn; nothing else
	case glyphUSB:
		fillPoly(hdc, color, []point{{int32(x(-3)), int32(y(-5))}, {int32(x(3)), int32(y(-5))}, {int32(cx), int32(y(-10))}})
	}
}

func strokePoly(hdc uintptr, color uint32, width int, pts []point) {
	if len(pts) < 2 {
		return
	}
	pen, _, _ := pCreatePen.Call(0 /*PS_SOLID*/, uintptr(width), uintptr(color))
	if pen == 0 {
		return
	}
	old, _, _ := pSelectObject.Call(hdc, pen)
	pPolyline.Call(hdc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	pSelectObject.Call(hdc, old)
	pDeleteObject.Call(pen)
}

func fillPoly(hdc uintptr, color uint32, pts []point) {
	if len(pts) < 3 {
		return
	}
	br, _, _ := pCreateSolidBrush.Call(uintptr(color))
	nullPen, _, _ := pGetStockObject.Call(8) // NULL_PEN
	oldBr, _, _ := pSelectObject.Call(hdc, br)
	oldPen, _, _ := pSelectObject.Call(hdc, nullPen)
	pPolygon.Call(hdc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	pSelectObject.Call(hdc, oldBr)
	pSelectObject.Call(hdc, oldPen)
	pDeleteObject.Call(br)
}

// ringRect fills a rounded rectangle outline of thickness th in color, with bg
// inside. This is how HeroUI's 1px surface ring is drawn here with AA edges.
func (g *gfx) ringRect(x, y, w, h, radius, th int, color, bg uint32) {
	g.fillRound(x, y, w, h, radius, color)
	if w-2*th > 0 && h-2*th > 0 {
		r2 := radius - th
		if r2 < 0 {
			r2 = 0
		}
		g.fillRound(x+th, y+th, w-2*th, h-2*th, r2, bg)
	}
}

func (g *gfx) ring(cx, cy, rOuter, rInner int, color, bg uint32) {
	g.circle(cx, cy, rOuter, color)
	g.circle(cx, cy, rInner, bg)
}

// ---- class badges ------------------------------------------------------------

// badgeForClass returns the hue and glyph used for a device class badge.
func badgeForClass(class string) (uint32, glyphKind) {
	switch strings.ToUpper(strings.TrimSpace(class)) {
	case "MEDIA":
		return colAccent, glyphSpeaker
	case "NET":
		return rgb(0x9E, 0x7B, 0xFF), glyphGlobe
	case "BLUETOOTH":
		return rgb(0x2F, 0xB8, 0xEE), glyphBluetooth
	case "DISPLAY":
		return rgb(0x2D, 0xD4, 0xBF), glyphMonitor
	case "HDC", "SCSIADAPTER":
		return rgb(0x7C, 0x8C, 0xF8), glyphDrive
	case "DISKDRIVE":
		return rgb(0x7C, 0x8C, 0xF8), glyphDrive
	case "HIDCLASS", "KEYBOARD", "MOUSE":
		return rgb(0x9F, 0x9F, 0xA9), glyphKeyboard
	case "MONITOR":
		return rgb(0xF4, 0x72, 0xB6), glyphMonitor
	case "SECURITYDEVICES":
		return rgb(0xF0, 0x6C, 0x6F), glyphLock
	case "USB":
		return rgb(0x2D, 0xD4, 0xBF), glyphUSB
	case "SYSTEM":
		return colWarning, glyphChip
	case "WINDOWS UPDATE":
		return colAccent, glyphDownload
	case "PORTS":
		return rgb(0x9F, 0x9F, 0xA9), glyphChip
	}
	return colMuted, glyphChip
}

// drawBadge draws a rounded-square class badge with a coloured glyph.
func (a *app) drawBadge(hdc uintptr, x, y, size int, class string) {
	hue, kind := badgeForClass(class)
	bg := blend(colSurface, hue, 0.20)
	g := newGfx(hdc)
	g.fillRound(x, y, size, size, a.s(10), bg)
	g.close()
	gly := a.s(22)
	a.glyph(hdc, kind, x+size/2, y+size/2, gly, lighten(hue, 0.12), bg)
}

// ---- text helpers -------------------------------------------------------------

type textRun struct {
	text  string
	font  uintptr
	color uint32
}

// drawRuns draws several styled pieces of text on one line starting at x.
// Returns the x after the last run.
func drawRuns(hdc uintptr, x, y, h int, runs []textRun) int {
	cx := x
	for _, r := range runs {
		w := textWidth(hdc, r.font, r.text)
		drawText(hdc, r.font, r.color, r.text, rect{int32(cx), int32(y), int32(cx + w + 4), int32(y + h)}, dtLeft|dtVCenter|dtSingleLine)
		cx += w
	}
	return cx
}

// drawRunsRight draws runs right-aligned so the last run ends at rightX.
func drawRunsRight(hdc uintptr, rightX, y, h int, runs []textRun) int {
	total := 0
	for _, r := range runs {
		total += textWidth(hdc, r.font, r.text)
	}
	x := rightX - total
	drawRuns(hdc, x, y, h, runs)
	return x
}

func runsWidth(hdc uintptr, runs []textRun) int {
	w := 0
	for _, r := range runs {
		w += textWidth(hdc, r.font, r.text)
	}
	return w
}

// ---- buttons ------------------------------------------------------------------

type btnVariant int

const (
	btnAccent btnVariant = iota
	btnDanger
	btnDefault
	btnBordered
)

func buttonColors(v btnVariant, enabled, hover bool) (bg, border, fg uint32) {
	if !enabled {
		return rgb(0x1B, 0x1B, 0x1F), colBorder, rgb(0x6A, 0x6A, 0x73)
	}
	switch v {
	case btnAccent:
		bg = colAccent
		if hover {
			bg = colAccentHover
		}
		return bg, bg, colForeground
	case btnDanger:
		bg = colDanger
		if hover {
			bg = colDangerHover
		}
		return bg, bg, colForeground
	case btnDefault:
		bg = colDefault
		if hover {
			bg = colDefaultHover
		}
		return bg, colBorder, colForeground
	default: // btnBordered
		bg = colSurface
		border = colRing
		if hover {
			bg = colSurfaceHover
			border = colRingHover
		}
		return bg, border, colForeground
	}
}

// drawButton draws a HeroUI-style rounded button. radius defaults to 10.
func (a *app) drawButton(hdc uintptr, r rect, label string, v btnVariant, enabled, hover bool) {
	bg, border, fg := buttonColors(v, enabled, hover)
	rad := a.s(10)
	if int(r.Bottom-r.Top) >= a.s(40) {
		rad = a.s(12)
	}
	g := newGfx(hdc)
	g.card(int(r.Left), int(r.Top), int(r.Right-r.Left), int(r.Bottom-r.Top), rad, bg, border)
	g.close()
	drawText(hdc, a.fonts.button, fg, label, r, dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
}

// drawSplitButton draws a two-part button (main action + chevron menu part) and
// returns the two hit rectangles.
func (a *app) drawSplitButton(hdc uintptr, r rect, mainFrac float64, label string, v btnVariant, enabled, mainHover, moreHover bool) (rect, rect) {
	bg, border, fg := buttonColors(v, enabled, false)
	w := int(r.Right - r.Left)
	splitX := int(r.Left) + int(math.Round(float64(w)*mainFrac))
	rad := a.s(10)
	g := newGfx(hdc)
	g.card(int(r.Left), int(r.Top), w, int(r.Bottom-r.Top), rad, bg, border)
	// hover highlight on the hovered part only, inset so the outer radius stays
	if enabled {
		hbg, _, _ := buttonColors(v, enabled, true)
		if mainHover {
			g.fillRound(int(r.Left)+2, int(r.Top)+2, splitX-int(r.Left)-3, int(r.Bottom-r.Top)-4, rad-2, hbg)
		} else if moreHover {
			g.fillRound(splitX+1, int(r.Top)+2, int(r.Right)-splitX-3, int(r.Bottom-r.Top)-4, rad-2, hbg)
		}
	}
	// divider
	if v == btnAccent || v == btnDanger {
		g.fillRect(splitX-1, int(r.Top)+9, 1, int(r.Bottom-r.Top)-18, blend(bg, colForeground, 0.32))
	} else {
		g.fillRect(splitX-1, int(r.Top)+9, 1, int(r.Bottom-r.Top)-18, colSegment)
	}
	g.close()
	mainR := rect{r.Left, r.Top, int32(splitX), r.Bottom}
	moreR := rect{int32(splitX), r.Top, r.Right, r.Bottom}
	drawText(hdc, a.fonts.button, fg, label, rect{mainR.Left, mainR.Top, mainR.Right - 4, mainR.Bottom}, dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
	// chevron
	cx := int((moreR.Left + moreR.Right) / 2)
	cy := int((r.Top + r.Bottom) / 2)
	dw := a.s(4)
	strokePoly(hdc, fg, maxInt(a.s(2), 1), []point{{int32(cx - dw), int32(cy - dw/2)}, {int32(cx), int32(cy + dw/2)}, {int32(cx + dw), int32(cy - dw/2)}})
	return mainR, moreR
}

// ---- checkbox -----------------------------------------------------------------

// drawCheckbox renders a HeroUI-style checkbox. state: 0 off, 1 on, 2 partial.
func (a *app) drawCheckbox(hdc uintptr, x, y int, state int, enabled, hover bool, bg uint32) rect {
	m := a.s(20)
	r := a.s(6)
	rad := rect{int32(x), int32(y), int32(x + m), int32(y + m)}
	if state == 0 {
		border := colSegment
		if hover && enabled {
			border = colRingHover
		}
		if !enabled {
			border = colBorder
		}
		g := newGfx(hdc)
		g.ringRect(x, y, m, m, r, 2, border, bg)
		g.close()
	} else {
		fill := colAccent
		if !enabled {
			fill = rgb(0x2A, 0x3B, 0x55)
		}
		if hover && enabled {
			fill = colAccentHover
		}
		g := newGfx(hdc)
		g.fillRound(x, y, m, m, r, fill)
		g.close()
		fg := colForeground
		if !enabled {
			fg = rgb(0x7F, 0x8B, 0x9E)
		}
		if state == 1 {
			strokePoly(hdc, fg, maxInt(a.s(2), 2), []point{
				{int32(x + a.s(5)), int32(y + m/2)},
				{int32(x + a.s(9)), int32(y + a.s(14))},
				{int32(x + a.s(15)), int32(y + a.s(7))},
			})
		} else {
			strokePoly(hdc, fg, maxInt(a.s(2), 2), []point{
				{int32(x + a.s(5)), int32(y + m/2)},
				{int32(x + a.s(15)), int32(y + m/2)},
			})
		}
	}
	return rad
}

// ---- chips / pills -------------------------------------------------------------

// drawChip draws a pill chip and returns its width/height.
func (a *app) drawChip(hdc uintptr, x, y int, text string, fg, bg uint32, font uintptr, h int) (int, int) {
	tw := textWidth(hdc, font, text)
	w := tw + a.s(16)
	g := newGfx(hdc)
	g.fillRound(x, y, w, h, h/2, bg)
	g.close()
	drawText(hdc, font, fg, text, rect{int32(x + a.s(8)), int32(y), int32(x + w - a.s(8)), int32(y + h)}, dtCenter|dtVCenter|dtSingleLine)
	return w, h
}

// ---- scrollbar ---------------------------------------------------------------

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt2(a, b int) int {
	if a < b {
		return a
	}
	return b
}
