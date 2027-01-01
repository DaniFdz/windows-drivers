//go:build windows

package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/repair"
)

// Driver-list row kinds produced by buildDrvRows.
const (
	rowOutdated = iota
	rowEmpty
	rowIssueHeader
	rowIssue
	rowUpHeader
	rowUp
)

type drvRow struct {
	kind int
	di   int
	y    int // content-relative top
	h    int
}

// paintToScreen renders the whole window into a back buffer and blits it.
func (a *app) paintToScreen(hdc uintptr) {
	W, H := a.W, a.H
	if W <= 0 || H <= 0 {
		return
	}
	mem, _, _ := pCreateCompatibleDC.Call(hdc)
	bmp, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(W), uintptr(H))
	if mem == 0 || bmp == 0 {
		a.paint(hdc)
		return
	}
	old, _, _ := pSelectObject.Call(mem, bmp)
	a.paint(mem)
	pBitBlt.Call(hdc, 0, 0, uintptr(W), uintptr(H), mem, 0, 0, psrccopy)
	pSelectObject.Call(mem, old)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
}

// hint returns the colour used for an upper-case section caption.
func hintColor() uint32 { return colFaint }

// paint draws the entire window into hdc (also used by WM_PRINT and snapshots).
func (a *app) paint(hdc uintptr) {
	a.hits = a.hits[:0]
	a.frame = frameState{}

	g := newGfx(hdc)
	g.fillRect(0, 0, a.W, a.H, colBg)
	g.close()

	a.paintSidebar(hdc)

	switch a.view {
	case viewDrivers:
		a.paintDrivers(hdc)
	case viewDevices:
		a.paintDevices(hdc)
	case viewFix:
		a.paintFix(hdc)
	case viewAbout:
		a.paintAbout(hdc)
	}

	a.paintToast(hdc)
	a.paintFooter(hdc)
	a.paintMenu(hdc)
}

// ---- sidebar -------------------------------------------------------------------

func (a *app) paintSidebar(hdc uintptr) {
	sideW := a.s(68)
	H := a.H
	g := newGfx(hdc)
	g.fillRect(0, 0, sideW, H, colSide)
	g.fillRect(sideW-1, 0, 1, H, colSeparator)
	g.close()

	// Logo at the top of the rail.
	ic := a.s(32)
	if a.hIcon != 0 {
		pDrawIconEx.Call(hdc, uintptr((sideW-ic)/2), uintptr(a.s(16)), a.hIcon, uintptr(ic), uintptr(ic), 0, 0, 3)
	}

	addNav := func(kind glyphKind, y int, active, hover bool, hk hitKind) {
		size := a.s(44)
		x := (sideW - size) / 2
		bg := uint32(0)
		if active {
			bg = colAccentSoft
		} else if hover {
			bg = colSurfaceHover
		}
		if bg != 0 {
			g := newGfx(hdc)
			g.fillRound(x, y, size, size, a.s(12), bg)
			g.close()
		}
		icol := colMuted
		if active {
			icol = colAccentSoftFg
		} else if hover {
			icol = colForeground
		}
		glyphBg := bg
		if glyphBg == 0 {
			glyphBg = colSide
		}
		a.glyph(hdc, kind, x+size/2, y+size/2, a.s(21), icol, glyphBg)
		if active {
			// accent marker on the left edge, like a selected list item
			g := newGfx(hdc)
			g.fillRound(a.s(4), y+a.s(10), a.s(3), size-a.s(20), a.s(2), colAccent)
			g.close()
		}
		a.hits = append(a.hits, hit{rc: rect{int32(x), int32(y), int32(x + size), int32(y + size)}, kind: hk})
	}

	navBadge := func(navY, n int, bg, fg uint32) {
		if a.rep == nil || n <= 0 {
			return
		}
		size := a.s(44)
		x := (sideW-size)/2 + size
		ty := navY + a.s(2)
		bw, bh := a.s(24), a.s(16)
		g := newGfx(hdc)
		g.fillRound(x-bw/2, ty, bw, bh, bh/2, bg)
		g.close()
		drawText(hdc, a.fonts.microSemi, fg, strconv.Itoa(n), rect{int32(x - bw/2), int32(ty), int32(x + bw/2), int32(ty + bh)}, dtCenter|dtVCenter|dtSingleLine)
	}
	addNav(glyphTarget, a.s(84), a.view == viewDrivers, a.hoverIs(hitSideDrivers), hitSideDrivers)
	navBadge(a.s(84), len(a.outdatedDevs()), colWarning, rgb(0x18, 0x18, 0x1B))
	addNav(glyphChip, a.s(140), a.view == viewDevices, a.hoverIs(hitSideDevices), hitSideDevices)
	addNav(glyphWrench, a.s(196), a.view == viewFix, a.hoverIs(hitSideFix), hitSideFix)
	navBadge(a.s(196), len(a.issueDevs()), colDanger, colForeground)
	addNav(glyphInfo, H-a.s(44)-a.s(22), a.view == viewAbout, a.hoverIs(hitSideAbout), hitSideAbout)
}

// ---- footer --------------------------------------------------------------------

func (a *app) paintFooter(hdc uintptr) {
	L := a.s(68) + a.s(30)
	R := a.W - a.s(30)
	y := a.H - a.s(28)
	text := ""
	color := colMuted
	_, progText, _ := a.progressInfo()
	switch {
	case a.scanning:
		text = progText + "…"
	case a.statusMsg != "":
		text = a.statusMsg
		if a.statusIsErr {
			color = colDangerSoftFg
		} else {
			color = colForeground
		}
	case a.rep != nil:
		text = fmt.Sprintf("Last scan %s · %.1f s · %d hardware devices · %d system nodes hidden",
			a.rep.ScannedAt.Local().Format("15:04:05"), float64(a.rep.DurationMS)/1000, a.rep.Stats.Total, a.rep.Stats.Internal)
	}
	drawText(hdc, a.fonts.tiny, color, text, rect{int32(L), int32(y), int32(R - a.s(96)), int32(y + a.s(18))}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	drawText(hdc, a.fonts.tiny, colFaint, "windows-drivers "+appVersion(), rect{int32(R - a.s(140)), int32(y), int32(R), int32(y + a.s(18))}, dtRight|dtVCenter|dtSingleLine)
}

// ---- Drivers view ----------------------------------------------------------------

func (a *app) paintDrivers(hdc uintptr) {
	sideW := a.s(68)
	L := sideW + a.s(30)
	R := a.W - a.s(30)
	headTop := a.s(22)
	out := a.outdatedDevs()
	iss := a.issueDevs()
	up := a.uptodateDevs()

	// ---- headline ------------------------------------------------------
	iconD := a.s(46)
	ix, iy := L, headTop
	hasAttention := len(out) > 0 || len(iss) > 0
	ibg, icol := colSuccessSoft, colSuccess
	if len(out) > 0 {
		ibg, icol = colWarningSoft, colWarning
	}
	if len(out) == 0 && len(iss) > 0 {
		ibg, icol = colDangerSoft, colDangerSoftFg
	}
	g := newGfx(hdc)
	g.fillRound(ix, iy, iconD, iconD, iconD/2, ibg)
	g.close()
	if hasAttention {
		drawText(hdc, a.fonts.hero, icol, "!", rect{int32(ix), int32(iy), int32(ix + iconD), int32(iy + iconD)}, dtCenter|dtVCenter|dtSingleLine)
	} else {
		a.glyph(hdc, glyphCheck, ix+iconD/2, iy+iconD/2, a.s(26), icol, ibg)
	}

	// Update Now split button geometry (needed to clamp the headline width).
	unW, unH := a.s(192), a.s(44)
	ur := rect{int32(R - unW), int32(headTop + a.s(1)), int32(R), int32(headTop + a.s(1) + unH)}

	var runs []textRun
	if len(out) > 0 {
		runs = append(runs,
			textRun{strconv.Itoa(len(out)), a.fonts.hero, colWarning},
			textRun{" device drivers outdated", a.fonts.hero, colForeground})
		if len(iss) > 0 {
			runs = append(runs,
				textRun{"  ·  ", a.fonts.hero, colFaint},
				textRun{strconv.Itoa(len(iss)), a.fonts.hero, colDangerSoftFg},
				textRun{plural(len(iss), " device issue needs attention", " device issues need attention"), a.fonts.hero, colForeground})
		}
	} else {
		runs = append(runs, textRun{"All drivers are up to date", a.fonts.hero, colForeground})
		if len(iss) > 0 {
			runs = append(runs,
				textRun{"  ·  ", a.fonts.hero, colFaint},
				textRun{strconv.Itoa(len(iss)), a.fonts.hero, colDangerSoftFg},
				textRun{plural(len(iss), " device issue needs attention", " device issues need attention"), a.fonts.hero, colForeground})
		}
	}
	tx := ix + iconD + a.s(16)
	ty := headTop + a.s(10)
	maxHeadW := int(ur.Left) - tx - a.s(16) // keep clear of the Update Now button
	if runsWidth(hdc, runs) > maxHeadW && len(runs) > 2 {
		runs = runs[:2]
	}
	drawRuns(hdc, tx, ty, a.s(34), runs)

	// Update Now split button.
	selN := len(a.selectedOutdated())
	unEnabled := selN > 0 && !a.installing && !a.scanning
	mainR, moreR := a.drawSplitButton(hdc, ur, 0.74, "Update Now", btnDanger, unEnabled, a.hoverIs(hitUpdateNow), a.hoverIs(hitUpdateNowMore))
	a.frame.updateNow, a.frame.updateNowMain, a.frame.updateNowMore = ur, mainR, moreR
	a.hits = append(a.hits,
		hit{rc: mainR, kind: hitUpdateNow},
		hit{rc: moreR, kind: hitUpdateNowMore})

	// ---- info banner -----------------------------------------------------
	by := a.s(90)
	bh := a.s(58)
	g = newGfx(hdc)
	g.card(L, by, R-L, bh, a.s(14), colSurface, colRing)
	g.close()
	icD := a.s(34)
	ibx, iby := L+a.s(14), by+a.s(12)
	g = newGfx(hdc)
	g.fillRound(ibx, iby, icD, icD, icD/2, colAccentSoft)
	g.close()
	a.glyph(hdc, glyphInfo, ibx+icD/2, iby+icD/2, a.s(20), colAccentSoftFg, colAccentSoft)

	btx := ibx + icD + a.s(14)
	drawText(hdc, a.fonts.body, colForeground, "Official sources only — Windows Update and the Microsoft Update Catalog",
		rect{int32(btx), int32(by + a.s(9)), int32(R - a.s(140)), int32(by + a.s(28))}, dtLeft|dtTop|dtSingleLine|dtEndEllipsis)
	line2, line2Col := "", colMuted
	_, progText, progActive := a.progressInfo()
	switch {
	case a.scanning && progActive:
		line2 = progText + "…"
	case a.statusMsg != "":
		line2 = a.statusMsg
		if a.statusIsErr {
			line2Col = colDangerSoftFg
		}
	case a.rep != nil:
		line2 = fmt.Sprintf("Last scan %s · %.1f s · %d hardware devices · %d system nodes hidden",
			a.rep.ScannedAt.Local().Format("15:04:05"), float64(a.rep.DurationMS)/1000, a.rep.Stats.Total, a.rep.Stats.Internal)
	}
	drawText(hdc, a.fonts.small, line2Col, line2, rect{int32(btx), int32(by + a.s(30)), int32(R - a.s(140)), int32(by + a.s(47))}, dtLeft|dtTop|dtSingleLine|dtEndEllipsis)

	scanBtnW, scanBtnH := a.s(108), a.s(34)
	sr := rect{int32(R - a.s(14) - scanBtnW), int32(by + (bh-scanBtnH)/2), int32(R - a.s(14)), int32(by + (bh+scanBtnH)/2)}
	scanEnabled := !a.scanning && !a.installing
	scanLabel := "Scan again"
	if a.scanning {
		scanLabel = "Scanning…"
	} else if a.rep == nil {
		scanLabel = "Scan"
	}
	a.drawButton(hdc, sr, scanLabel, btnBordered, scanEnabled, a.hoverIs(hitScan))
	a.hits = append(a.hits, hit{rc: sr, kind: hitScan})

	if frac, _, active := a.progressInfo(); a.scanning && active {
		barX := btx
		barR := int(sr.Left) - a.s(16)
		barY := by + bh - a.s(12)
		barW := barR - barX
		if barW > a.s(40) {
			g = newGfx(hdc)
			g.fillRound(barX, barY, barW, a.s(4), a.s(2), colSeparator)
			fw := int(float64(barW) * frac)
			if fw > a.s(3) {
				g.fillRound(barX, barY, fw, a.s(4), a.s(2), colAccent)
			}
			g.close()
		}
	}

	if a.rep == nil {
		// First scan still running: wait in the list area.
		vpTop, vpBot := a.s(202), a.H-a.s(30)
		drawText(hdc, a.fonts.small, colMuted, "Reading hardware and drivers…", rect{int32(L), int32(vpTop), int32(R), int32(vpBot)}, dtCenter|dtVCenter|dtSingleLine)
		a.frame.curContentH, a.frame.curViewH = 0, vpBot-vpTop
		return
	}

	// ---- pinned Outdated section header --------------------------------
	secY := a.s(162)
	secH := a.s(34)
	instCount := a.installableOutdatedCount()
	selCount := len(a.selectedOutdated())
	cbState := 0
	if instCount > 0 {
		if selCount >= instCount {
			cbState = 1
		} else if selCount > 0 {
			cbState = 2
		}
	}
	cbEnabled := instCount > 0 && !a.installing && !a.scanning
	cbx, cby := L, secY+a.s(6)
	cbW := int(a.s(20))
	a.drawCheckbox(hdc, cbx, cby, cbState, cbEnabled, a.hoverIs(hitSelectAll), colBg)
	a.hits = append(a.hits, hit{rc: rect{int32(cbx - 6), int32(secY), int32(cbx + cbW + 6), int32(secY + secH)}, kind: hitSelectAll})

	labelX := cbx + cbW + a.s(12)
	lw := textWidth(hdc, a.fonts.section, "Outdated")
	drawText(hdc, a.fonts.section, colForeground, "Outdated", rect{int32(labelX), int32(secY), int32(labelX + lw + 4), int32(secY + secH)}, dtLeft|dtVCenter|dtSingleLine)
	countText := fmt.Sprintf("(total: %d, selected: %d)", len(out), selCount)
	drawText(hdc, a.fonts.small, colMuted, countText, rect{int32(labelX + lw + a.s(8)), int32(secY), int32(R - a.s(10)), int32(secY + secH)}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)

	// ---- scrollable list -------------------------------------------------
	listTop := a.s(202)
	listBottom := a.H - a.s(30)
	viewH := listBottom - listTop
	rows, contentH := a.buildDrvRows(out, iss, up)
	maxScroll := maxInt(0, contentH-viewH)
	a.drvScroll = clampInt(a.drvScroll, 0, maxScroll)
	a.frame.curContentH, a.frame.curViewH = contentH, viewH

	pSaveDC.Call(hdc)
	pIntersectClipRect.Call(hdc, uintptr(L), uintptr(listTop), uintptr(R), uintptr(listBottom))
	topPad := a.s(4)
	for _, row := range rows {
		sy := listTop + topPad - a.drvScroll + row.y
		if sy+row.h <= listTop || sy >= listBottom {
			continue
		}
		a.drawDrvRow(hdc, row, L, R, sy, cbState, instCount, selCount)
	}
	pRestoreDC.Call(hdc, ^uintptr(0))

	a.paintScrollbar(hdc, R, listTop, listBottom, contentH, viewH, a.drvScroll)
}

// buildDrvRows lays out the scrollable list content (content-relative y).
func (a *app) buildDrvRows(out, iss, up []int) ([]drvRow, int) {
	var rows []drvRow
	y := 0
	if len(out) == 0 && len(iss) == 0 {
		rows = append(rows, drvRow{kind: rowEmpty, di: -1, y: y, h: a.s(140)})
		y += a.s(140) + a.s(14)
	}
	for _, di := range out {
		rows = append(rows, drvRow{kind: rowOutdated, di: di, y: y, h: a.s(78)})
		y += a.s(78) + a.s(10)
	}
	if len(iss) > 0 {
		if len(out) > 0 {
			y += a.s(6)
		}
		rows = append(rows, drvRow{kind: rowIssueHeader, di: -1, y: y, h: a.s(28)})
		y += a.s(28) + a.s(8)
		for _, di := range iss {
			rows = append(rows, drvRow{kind: rowIssue, di: di, y: y, h: a.s(74)})
			y += a.s(74) + a.s(10)
		}
	}
	if len(up) > 0 {
		if len(out) > 0 || len(iss) > 0 {
			y += a.s(8)
		}
		rows = append(rows, drvRow{kind: rowUpHeader, di: -1, y: y, h: a.s(36)})
		y += a.s(36)
		if a.upToDateOpen {
			y += a.s(8)
			for _, di := range up {
				rows = append(rows, drvRow{kind: rowUp, di: di, y: y, h: a.s(42)})
				y += a.s(42) + a.s(6)
			}
		}
	}
	return rows, y + a.s(18)
}

func (a *app) drawDrvRow(hdc uintptr, row drvRow, L, R, sy int, cbState, instCount, selCount int) {
	cardRight := R - a.s(16)
	switch row.kind {
	case rowEmpty:
		y := sy
		w := cardRight - L
		g := newGfx(hdc)
		g.card(L, y, w, row.h, a.s(16), colSurface, colRing)
		g.close()
		cx := L + w/2
		ic := a.s(46)
		ibx, iby := cx-ic/2, y+a.s(22)
		g = newGfx(hdc)
		g.fillRound(ibx, iby, ic, ic, ic/2, colSuccessSoft)
		g.close()
		a.glyph(hdc, glyphCheck, ibx+ic/2, iby+ic/2, a.s(26), colSuccess, colSuccessSoft)
		drawText(hdc, a.fonts.section, colForeground, "No outdated drivers found", rect{int32(cx - w/2 + a.s(20)), int32(y + a.s(80)), int32(cx + w/2 - a.s(20)), int32(y + a.s(106))}, dtCenter|dtVCenter|dtSingleLine)
		drawText(hdc, a.fonts.small, colMuted, "Windows Update and the Microsoft Update Catalog list nothing newer for this hardware.",
			rect{int32(cx - w/2 + a.s(40)), int32(y + a.s(106)), int32(cx + w/2 - a.s(40)), int32(y + a.s(128))}, dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)

	case rowIssueHeader:
		y := sy
		lw := textWidth(hdc, a.fonts.section, "Device issues")
		drawText(hdc, a.fonts.section, colForeground, "Device issues", rect{int32(L), int32(y), int32(L + lw + 4), int32(y + row.h)}, dtLeft|dtVCenter|dtSingleLine)
		drawText(hdc, a.fonts.small, colMuted, fmt.Sprintf("(%d)", len(a.issueDevs())), rect{int32(L + lw + a.s(8)), int32(y), int32(cardRight), int32(y + row.h)}, dtLeft|dtVCenter|dtSingleLine)

	case rowUpHeader:
		y := sy
		cols := len(a.uptodateDevs())
		hover := a.hoverIs(hitUpToDateToggle)
		ccol := colMuted
		if hover || a.upToDateOpen {
			ccol = colForeground
		}
		ax, ay := L+a.s(8), y+row.h/2
		dw := a.s(5)
		if a.upToDateOpen {
			strokePoly(hdc, ccol, maxInt(a.s(2), 1), []point{{int32(ax - dw), int32(ay - dw/2)}, {int32(ax), int32(ay + dw/2)}, {int32(ax + dw), int32(ay - dw/2)}})
		} else {
			strokePoly(hdc, ccol, maxInt(a.s(2), 1), []point{{int32(ax - dw/2), int32(ay - dw)}, {int32(ax + dw/2), int32(ay)}, {int32(ax - dw/2), int32(ay + dw)}})
		}
		lx := L + a.s(22)
		lw := textWidth(hdc, a.fonts.section, "Up to date")
		drawText(hdc, a.fonts.section, ccol, "Up to date", rect{int32(lx), int32(y), int32(lx + lw + 4), int32(y + row.h)}, dtLeft|dtVCenter|dtSingleLine)
		drawText(hdc, a.fonts.small, colMuted, fmt.Sprintf("(%d)", cols), rect{int32(lx + lw + a.s(8)), int32(y), int32(cardRight), int32(y + row.h)}, dtLeft|dtVCenter|dtSingleLine)
		a.hits = append(a.hits, hit{rc: rect{int32(L), int32(y), int32(cardRight), int32(y + row.h)}, kind: hitUpToDateToggle})

	case rowOutdated:
		a.drawOutdatedCard(hdc, row.di, L, R, sy, row.h)

	case rowIssue:
		a.drawIssueCard(hdc, row.di, L, R, sy, row.h)

	case rowUp:
		d := &a.rep.Devices[row.di]
		y := sy
		cardR := rect{int32(L), int32(y), int32(cardRight), int32(y + row.h)}
		bg, ring := colSurface, colRing
		if a.hoverIs(hitRowOpen, row.di) {
			bg, ring = colSurfaceHover, colRingHover
		}
		g := newGfx(hdc)
		g.card(L, y, cardRight-L, row.h, a.s(12), bg, ring)
		g.close()
		cy := y + row.h/2
		dotX := L + a.s(18)
		g = newGfx(hdc)
		g.circle(dotX, cy, a.s(3), colSuccess)
		g.close()
		nx := dotX + a.s(14)
		cw := cardRight - L
		classX := nx + int(float64(cw)*0.44)
		drawText(hdc, a.fonts.body, colForeground, d.Name, rect{int32(nx), int32(y), int32(classX - a.s(6)), int32(y + row.h)}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		drawText(hdc, a.fonts.small, colMuted, classLabel(d.Class), rect{int32(classX), int32(y), int32(cardRight - a.s(160)), int32(y + row.h)}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		right := dashIfEmpty(d.DriverVersion)
		if d.DriverDate != "" {
			right += " · " + formatDateLong(d.DriverDate)
		}
		drawText(hdc, a.fonts.small, colMuted, right, rect{int32(cardRight - a.s(202)), int32(y), int32(cardRight - a.s(16)), int32(y + row.h)}, dtRight|dtVCenter|dtSingleLine|dtEndEllipsis)
		a.hits = append(a.hits, hit{rc: cardR, kind: hitRowOpen, payload: row.di})
	}
}

func (a *app) drawOutdatedCard(hdc uintptr, di, L, R, y, cardH int) {
	d := &a.rep.Devices[di]
	u := d.Update
	cardRight := R - a.s(16)
	cardR := rect{int32(L), int32(y), int32(cardRight), int32(y + cardH)}
	bg, ring := colSurface, colRing
	if a.hoverIs(hitRowOpen, di) {
		bg, ring = colSurfaceHover, colRingHover
	}
	g := newGfx(hdc)
	g.card(L, y, cardRight-L, cardH, a.s(14), bg, ring)
	g.close()

	inst := u != nil && u.Installable
	checked := inst && a.selected[d.InstanceID]
	cbState := 0
	if checked {
		cbState = 1
	}
	cbx := L + a.s(16)
	cby := y + (cardH-a.s(20))/2
	cbEnabled := inst && !a.installing && !a.scanning
	a.drawCheckbox(hdc, cbx, cby, cbState, cbEnabled, a.hoverIs(hitRowCheck, di), bg)
	a.hits = append(a.hits, hit{rc: rect{int32(cbx - 6), int32(y), int32(cbx + a.s(20) + 6), int32(y + cardH)}, kind: hitRowCheck, payload: di})

	bx := L + a.s(50)
	by := y + (cardH-a.s(40))/2
	a.drawBadge(hdc, bx, by, a.s(40), d.Class)

	tx := bx + a.s(40) + a.s(14)
	btnW := a.s(122)
	btnX := cardRight - a.s(14) - btnW
	rightEdge := btnX - a.s(18)

	// Title + optional source chip.
	titleW := textWidth(hdc, a.fonts.item, d.Name)
	titleMax := rightEdge - a.s(8) - tx
	if titleMax < a.s(60) {
		titleMax = a.s(60)
	}
	drawText(hdc, a.fonts.item, colForeground, d.Name, rect{int32(tx), int32(y + 14), int32(tx + titleMax), int32(y + 36)}, dtLeft|dtTop|dtSingleLine|dtEndEllipsis)
	shownW := minInt2(titleW, titleMax)
	chip := "Catalog"
	chipFg, chipBg := colMuted, colSurfaceHigh
	if u.Source == model.SourceWindowsUpdate {
		chip = "Windows Update"
		chipFg, chipBg = colAccentSoftFg, colAccentSoft
	}
	chipW := textWidth(hdc, a.fonts.microSemi, chip) + a.s(16)
	if tx+shownW+a.s(10)+chipW <= rightEdge {
		a.drawChip(hdc, tx+shownW+a.s(10), y+a.s(17), chip, chipFg, chipBg, a.fonts.microSemi, a.s(20))
	}

	// Subtitle: provider · class.
	sub := classLabel(d.Class)
	if p := strings.TrimSpace(d.DriverProvider); p != "" {
		sub = p + " · " + sub
	}
	drawText(hdc, a.fonts.small, colMuted, sub, rect{int32(tx), int32(y + 37), int32(rightEdge - a.s(8)), int32(y + 58)}, dtLeft|dtTop|dtSingleLine|dtEndEllipsis)

	// Current / Available block, right aligned.
	curVal := "—"
	if d.DriverVersion != "" {
		curVal = d.DriverVersion
		if d.DriverDate != "" {
			curVal += " · " + formatDateLong(d.DriverDate)
		}
	}
	availVal := "—"
	if u.Version != "" {
		availVal = u.Version
		if u.Date != "" {
			availVal += " · " + formatDateLong(u.Date)
		}
	}
	drawRunsRight(hdc, rightEdge, y+a.s(17), a.s(19), []textRun{
		{"Current ", a.fonts.micro, colFaint},
		{curVal, a.fonts.small, colMuted},
	})
	drawRunsRight(hdc, rightEdge, y+a.s(39), a.s(19), []textRun{
		{"Available ", a.fonts.micro, colFaint},
		{availVal, a.fonts.smallSemi, colForeground},
	})

	// Split Update button.
	btnH := a.s(34)
	btnR := rect{int32(btnX), int32(y + (cardH-btnH)/2), int32(btnX + btnW), int32(y + (cardH-btnH)/2 + btnH)}
	btnEnabled := inst && !a.installing && !a.scanning
	mainR, moreR := a.drawSplitButton(hdc, btnR, 0.68, "Update", btnDefault, btnEnabled, a.hoverIs(hitRowUpdate, di), a.hoverIs(hitRowMore, di))
	a.hits = append(a.hits,
		hit{rc: mainR, kind: hitRowUpdate, payload: di},
		hit{rc: moreR, kind: hitRowMore, payload: di})
	// Whole-card click opens the device details; appended last so inner
	// controls win hit testing.
	a.hits = append(a.hits, hit{rc: cardR, kind: hitRowOpen, payload: di})
}

func (a *app) drawIssueCard(hdc uintptr, di, L, R, y, cardH int) {
	d := &a.rep.Devices[di]
	cardRight := R - a.s(16)
	cardR := rect{int32(L), int32(y), int32(cardRight), int32(y + cardH)}
	bg, ring := colSurface, colRing
	if a.hoverIs(hitRowOpen, di) || a.hoverIs(hitIssueOpen, di) {
		bg, ring = colSurfaceHover, colRingHover
	}
	g := newGfx(hdc)
	g.card(L, y, cardRight-L, cardH, a.s(14), bg, ring)
	g.close()

	bx := L + a.s(18)
	by := y + (cardH-a.s(40))/2
	g = newGfx(hdc)
	g.fillRound(bx, by, a.s(40), a.s(40), a.s(10), colDangerSoft)
	g.close()
	a.glyph(hdc, glyphAlert, bx+a.s(20), by+a.s(20), a.s(22), colDangerSoftFg, colDangerSoft)

	tx := bx + a.s(40) + a.s(14)
	btnW, btnH := a.s(92), a.s(32)
	btnX := cardRight - a.s(14) - btnW
	rightEdge := btnX - a.s(16)
	drawText(hdc, a.fonts.item, colForeground, d.Name, rect{int32(tx), int32(y + 14), int32(rightEdge - a.s(8)), int32(y + 36)}, dtLeft|dtTop|dtSingleLine|dtEndEllipsis)
	sub := "Device needs attention"
	if d.ProblemCode > 0 {
		sub = fmt.Sprintf("%s · Code %d", firstNonEmpty(d.ProblemShort, "Device error"), d.ProblemCode)
	}
	drawText(hdc, a.fonts.small, colDangerSoftFg, sub, rect{int32(tx), int32(y + 37), int32(rightEdge - a.s(8)), int32(y + 58)}, dtLeft|dtTop|dtSingleLine|dtEndEllipsis)

	info := "No driver installed"
	if d.DriverVersion != "" {
		info = "Installed driver " + d.DriverVersion
	}
	drawRunsRight(hdc, rightEdge, y+a.s(27), a.s(20), []textRun{{info, a.fonts.small, colMuted}})

	btnR := rect{int32(btnX), int32(y + (cardH-btnH)/2), int32(btnX + btnW), int32(y + (cardH-btnH)/2 + btnH)}
	a.drawButton(hdc, btnR, "Details", btnDefault, true, a.hoverIs(hitIssueOpen, di))
	a.hits = append(a.hits,
		hit{rc: btnR, kind: hitIssueOpen, payload: di},
		hit{rc: cardR, kind: hitRowOpen, payload: di})
}

// paintScrollbar draws the thin HeroUI-style scrollbar and registers its hit.
func (a *app) paintScrollbar(hdc uintptr, rightX, top, bottom, contentH, viewH, scroll int) {
	if contentH <= viewH || viewH <= 0 {
		return
	}
	tw := a.s(6)
	track := rect{int32(rightX - tw), int32(top + 2), int32(rightX), int32(bottom - 2)}
	th := maxInt(a.s(36), int(viewH)*viewH/contentH)
	travel := (bottom - top - 4) - th
	thumbTop := top + 2
	if maxScroll := contentH - viewH; maxScroll > 0 && travel > 0 {
		thumbTop += int(float64(scroll) * float64(travel) / float64(maxScroll))
	}
	thumb := rect{track.Left, int32(thumbTop), track.Right, int32(thumbTop + th)}
	col := colScrollThumb
	if a.hoverIs(hitScrollTrack, 0) {
		col = colScrollThumbHi
	}
	g := newGfx(hdc)
	g.fillRound(int(thumb.Left), int(thumb.Top), tw, th, tw/2, col)
	g.close()
	a.frame.scrollTrack, a.frame.scrollThumb = track, thumb
	a.hits = append(a.hits, hit{rc: rect{track.Left - int32(a.s(5)), track.Top, track.Right + int32(a.s(5)), track.Bottom}, kind: hitScrollTrack})
}

// ---- Devices view -------------------------------------------------------------------

func (a *app) paintDevices(hdc uintptr) {
	sideW := a.s(68)
	L := sideW + a.s(30)
	R := a.W - a.s(30)

	drawText(hdc, a.fonts.title, colForeground, "Devices", rect{int32(L), int32(a.s(20)), int32(L + a.s(240)), int32(a.s(52))}, dtLeft|dtTop|dtSingleLine)
	sub := "Every hardware device and the driver it is running"
	if a.rep != nil {
		sub = fmt.Sprintf("%d hardware devices · %d device classes · %d system nodes hidden",
			a.rep.Stats.Total, a.countClasses(), a.rep.Stats.Internal)
	}
	drawText(hdc, a.fonts.small, colMuted, sub, rect{int32(L), int32(a.s(56)), int32(R - a.s(140)), int32(a.s(74))}, dtLeft|dtTop|dtSingleLine|dtEndEllipsis)

	sr := rect{int32(R - a.s(110)), int32(a.s(24)), int32(R), int32(a.s(60))}
	scanLabel := "Scan again"
	if a.scanning {
		scanLabel = "Scanning…"
	}
	a.drawButton(hdc, sr, scanLabel, btnBordered, !a.scanning && !a.installing, a.hoverIs(hitScan))
	a.hits = append(a.hits, hit{rc: sr, kind: hitScan})

	// Filter tabs (HeroUI segmented pill style).
	ty := a.s(90)
	th := a.s(30)
	x := L
	for i, f := range devFilters {
		label := f.label
		cnt := strconv.Itoa(a.filterCount(f.id))
		lw := textWidth(hdc, a.fonts.smallSemi, label)
		cw := textWidth(hdc, a.fonts.micro, cnt)
		w := lw + a.s(6) + cw + a.s(24)
		active := a.devFilter == f.id
		hover := a.hoverIs(hitTab, i)
		if active || hover {
			bg := colDefault
			if hover && !active {
				bg = colSurface
			}
			g := newGfx(hdc)
			g.fillRound(x, ty, w, th, a.s(15), bg)
			g.close()
		}
		tcol := colMuted
		if active {
			tcol = colForeground
		} else if hover {
			tcol = colForeground
		}
		drawText(hdc, a.fonts.smallSemi, tcol, label, rect{int32(x + a.s(12)), int32(ty), int32(x + a.s(12) + lw + 4), int32(ty + th)}, dtLeft|dtVCenter|dtSingleLine)
		ccol := colFaint
		if active {
			ccol = colMuted
		}
		drawText(hdc, a.fonts.micro, ccol, cnt, rect{int32(x + a.s(12) + lw + a.s(6)), int32(ty), int32(x + a.s(12) + lw + a.s(6) + cw + 4), int32(ty + th)}, dtLeft|dtVCenter|dtSingleLine)
		a.hits = append(a.hits, hit{rc: rect{int32(x), int32(ty), int32(x + w), int32(ty + th)}, kind: hitTab, payload: i})
		x += w + a.s(8)
	}

	top := a.s(134)
	bottom := a.H - a.s(34)
	listW := int(float64(R-L-a.s(16)) * 0.57)
	listR := rect{int32(L), int32(top), int32(L + listW), int32(bottom)}
	detR := rect{int32(L + listW + 16), int32(top), int32(R), int32(bottom)}
	g := newGfx(hdc)
	g.card(int(listR.Left), int(listR.Top), int(listR.Right-listR.Left), int(listR.Bottom-listR.Top), a.s(16), colSurface, colRing)
	g.card(int(detR.Left), int(detR.Top), int(detR.Right-detR.Left), int(detR.Bottom-detR.Top), a.s(16), colSurface, colRing)
	g.close()

	padX := a.s(14)
	dateW, drvW, clsW, statW := a.s(70), a.s(108), a.s(84), a.s(128)
	dateX := int(listR.Right) - a.s(12) - dateW
	drvX := dateX - drvW - a.s(6)
	clsX := drvX - clsW - a.s(6)
	nameX := int(listR.Left) + padX + statW
	nameR := clsX - a.s(8)

	hy := int(top) + a.s(11)
	hh := a.s(18)
	drawText(hdc, a.fonts.microSemi, colFaint, "STATUS", rect{int32(int(listR.Left) + padX), int32(hy), int32(nameX - 4), int32(hy + hh)}, dtLeft|dtVCenter|dtSingleLine)
	drawText(hdc, a.fonts.microSemi, colFaint, "DEVICE", rect{int32(nameX), int32(hy), int32(nameR), int32(hy + hh)}, dtLeft|dtVCenter|dtSingleLine)
	drawText(hdc, a.fonts.microSemi, colFaint, "CLASS", rect{int32(clsX), int32(hy), int32(drvX - 6), int32(hy + hh)}, dtLeft|dtVCenter|dtSingleLine)
	drawText(hdc, a.fonts.microSemi, colFaint, "INSTALLED DRIVER", rect{int32(drvX), int32(hy), int32(dateX - 6), int32(hy + hh)}, dtLeft|dtVCenter|dtSingleLine)
	drawText(hdc, a.fonts.microSemi, colFaint, "RELEASED", rect{int32(dateX), int32(hy), int32(int(listR.Right) - padX), int32(hy + hh)}, dtLeft|dtVCenter|dtSingleLine)
	fillRectColor(hdc, rect{int32(int(listR.Left) + padX), int32(top + a.s(38)), int32(int(listR.Right) - padX), int32(top + a.s(39))}, colSeparator)

	rowsTop := int(top) + a.s(41)
	rowsBottom := int(bottom) - a.s(8)
	rowH := a.s(44)
	vh := rowsBottom - rowsTop
	all := a.devRows()
	contentH := len(all) * rowH
	maxScroll := maxInt(0, contentH-vh)
	a.devScroll = clampInt(a.devScroll, 0, maxScroll)
	a.frame.curContentH, a.frame.curViewH = contentH, vh

	pSaveDC.Call(hdc)
	pIntersectClipRect.Call(hdc, uintptr(int(listR.Left)+2), uintptr(rowsTop), uintptr(int(listR.Right)-2), uintptr(rowsBottom))
	if len(all) == 0 {
		drawText(hdc, a.fonts.small, colMuted, "No devices match this filter.", rect{int32(int(listR.Left)), int32(rowsTop), int32(int(listR.Right)), int32(rowsBottom)}, dtCenter|dtVCenter|dtSingleLine)
	}
	for idx, di := range all {
		sy := rowsTop - a.devScroll + idx*rowH
		if sy+rowH <= rowsTop || sy >= rowsBottom {
			continue
		}
		d := &a.rep.Devices[di]
		rowR := rect{int32(int(listR.Left) + a.s(8)), int32(sy), int32(int(listR.Right) - a.s(16)), int32(sy + rowH)}
		sel := di == a.selectedDev
		hov := a.hoverIs(hitDeviceRow, di)
		if sel || hov {
			bg := colSurfaceHover
			if sel {
				bg = colAccentSoft
			}
			g := newGfx(hdc)
			g.fillRound(int(rowR.Left), int(rowR.Top), int(rowR.Right-rowR.Left), rowH, a.s(10), bg)
			g.close()
		}
		fg, dot := statusColors(d)
		cx0 := int(listR.Left) + padX
		cy := sy + rowH/2
		g := newGfx(hdc)
		g.circle(cx0+a.s(6), cy, a.s(3), dot)
		g.close()
		drawText(hdc, a.fonts.smallSemi, fg, statusTableText(d), rect{int32(cx0 + a.s(16)), int32(sy), int32(nameX - 4), int32(sy + rowH)}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		drawText(hdc, a.fonts.body, colForeground, d.Name, rect{int32(nameX), int32(sy), int32(nameR), int32(sy + rowH)}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		drawText(hdc, a.fonts.small, colMuted, classLabel(d.Class), rect{int32(clsX), int32(sy), int32(drvX - 6), int32(sy + rowH)}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		drawText(hdc, a.fonts.mono, colMuted, dashIfEmpty(d.DriverVersion), rect{int32(drvX), int32(sy), int32(dateX - 6), int32(sy + rowH)}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		drawText(hdc, a.fonts.small, colMuted, dashIfEmpty(d.DriverDate), rect{int32(dateX), int32(sy), int32(int(listR.Right) - padX), int32(sy + rowH)}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		a.hits = append(a.hits, hit{rc: rowR, kind: hitDeviceRow, payload: di})
	}
	pRestoreDC.Call(hdc, ^uintptr(0))

	a.paintScrollbar(hdc, int(listR.Right)-a.s(5), rowsTop, rowsBottom, contentH, vh, a.devScroll)

	// Details panel.
	d := a.selectedDevice()
	a.paintDetails(hdc, detR, d)
}

func (a *app) countClasses() int {
	if a.rep == nil {
		return 0
	}
	m := map[string]bool{}
	for i := range a.rep.Devices {
		d := &a.rep.Devices[i]
		if d.Internal && !d.Synthetic {
			continue
		}
		if d.Class != "" {
			m[d.Class] = true
		}
	}
	return len(m)
}

func (a *app) paintDetails(hdc uintptr, card rect, d *model.Device) {
	pad := a.s(18)
	x := int(card.Left) + pad
	w := int(card.Right) - int(card.Left) - 2*pad
	top := int(card.Top)
	bottom := int(card.Bottom)

	if d == nil {
		drawText(hdc, a.fonts.body, colMuted, "Select a device in the list to see its driver and any available update.",
			rect{int32(x), int32(top + a.s(20)), int32(x + w), int32(top + a.s(120))}, dtLeft|dtTop|dtWordBreak)
		return
	}

	// Action buttons sit at the bottom of the card; content is clipped above.
	showInst := d.Update != nil && d.Update.Installable
	showCopy := true
	rec := repair.Recommend(d)
	showRepair := !showInst && rec.Kind != ""
	btnH := a.s(36)
	btnY := bottom - a.s(16) - btnH
	innerL, innerR := x, x+w
	var copyR, instR, repairR rect
	if showInst && showCopy {
		copyW := (innerR - innerL - a.s(10)) * 40 / 100
		copyR = rect{int32(innerL), int32(btnY), int32(innerL + copyW), int32(btnY + btnH)}
		instR = rect{int32(innerL + copyW + a.s(10)), int32(btnY), int32(innerR), int32(btnY + btnH)}
	} else if showRepair {
		copyW := (innerR - innerL - a.s(10)) * 36 / 100
		copyR = rect{int32(innerL), int32(btnY), int32(innerL + copyW), int32(btnY + btnH)}
		repairR = rect{int32(innerL + copyW + a.s(10)), int32(btnY), int32(innerR), int32(btnY + btnH)}
	} else if showInst {
		instR = rect{int32(innerL), int32(btnY), int32(innerR), int32(btnY + btnH)}
	} else {
		copyR = rect{int32(innerL), int32(btnY), int32(innerR), int32(btnY + btnH)}
	}
	clipBottom := btnY - a.s(10)
	y := top + a.s(16)
	fits := func(h int) bool { return y+h <= clipBottom }

	pSaveDC.Call(hdc)
	pIntersectClipRect.Call(hdc, uintptr(x), uintptr(top), uintptr(x+w), uintptr(clipBottom))

	// Name.
	nh := measureHeight(hdc, a.fonts.detail, d.Name, w, dtWordBreak)
	if fits(nh) {
		drawText(hdc, a.fonts.detail, colForeground, d.Name, rect{int32(x), int32(y), int32(x + w), int32(y + nh)}, dtLeft|dtTop|dtWordBreak)
	}
	y += nh + a.s(8)

	// Pills.
	if fits(a.s(26)) {
		fg, bg := statusPillStyle(d)
		pw, _ := a.drawChip(hdc, x, y, statusPillText(d), fg, bg, a.fonts.smallSemi, a.s(26))
		if d.HasProblem && d.State != model.StateMissing && d.ProblemCode > 0 {
			a.drawChip(hdc, x+pw+a.s(6), y, fmt.Sprintf("Code %d", d.ProblemCode), colDangerSoftFg, colDangerSoft, a.fonts.smallSemi, a.s(26))
		}
	}
	y += a.s(26) + a.s(10)

	// Problem alert.
	if d.HasProblem && d.ProblemText != "" {
		tw := w - 2*a.s(12)
		th := measureHeight(hdc, a.fonts.small, d.ProblemText, tw, dtWordBreak)
		boxH := th + a.s(18)
		if fits(boxH) {
			g := newGfx(hdc)
			g.fillRound(x, y, w, boxH, a.s(10), colDangerSoft)
			g.close()
			drawText(hdc, a.fonts.small, colForeground, d.ProblemText, rect{int32(x + a.s(12)), int32(y + a.s(9)), int32(x + a.s(12) + tw), int32(y + a.s(9) + th)}, dtLeft|dtTop|dtWordBreak)
		}
		y += boxH + a.s(10)
	}

	// Installed driver.
	if fits(a.s(18)) {
		drawText(hdc, a.fonts.microSemi, hintColor(), "INSTALLED DRIVER", rect{int32(x), int32(y), int32(x + w), int32(y + a.s(14))}, dtLeft|dtTop|dtSingleLine)
	}
	y += a.s(16)
	installed := dashIfEmpty(d.DriverVersion)
	if d.Missing {
		installed = "None"
	}
	y = a.drawKV(hdc, "Version", installed, x, y, w, fits)
	if d.DriverDate != "" {
		y = a.drawKV(hdc, "Released", formatDateLong(d.DriverDate), x, y, w, fits)
	}
	if d.DriverProvider != "" {
		y = a.drawKV(hdc, "Provider", d.DriverProvider, x, y, w, fits)
	}
	pack := d.DriverInf
	if d.DriverPackage != nil && d.DriverPackage.OriginalName != "" && !strings.EqualFold(d.DriverPackage.OriginalName, d.DriverInf) {
		if pack != "" {
			pack += " · "
		}
		pack += d.DriverPackage.OriginalName
	}
	if pack != "" {
		y = a.drawKV(hdc, "Package", pack, x, y, w, fits)
	}
	sig := "Not verified"
	if d.Signed {
		sig = shortSigner(d.DriverSigner)
	}
	y = a.drawKV(hdc, "Signature", sig, x, y, w, fits)
	if d.HardwareID != "" {
		y = a.drawKVLong(hdc, "Hardware ID", d.HardwareID, x, y, w, fits)
	}
	y += a.s(8)

	if fits(a.s(10)) {
		fillRectColor(hdc, rect{int32(x), int32(y), int32(x + w), int32(y + 1)}, colSeparator)
	}
	y += a.s(12)

	if d.Update != nil {
		u := d.Update
		if fits(a.s(18)) {
			drawText(hdc, a.fonts.microSemi, hintColor(), "AVAILABLE UPDATE", rect{int32(x), int32(y), int32(x + w), int32(y + a.s(14))}, dtLeft|dtTop|dtSingleLine)
		}
		y += a.s(16)
		src := "MICROSOFT UPDATE CATALOG"
		if u.Source == model.SourceWindowsUpdate {
			src = "WINDOWS UPDATE"
		}
		if fits(a.s(22)) {
			a.drawChip(hdc, x, y, src, colAccentSoftFg, colAccentSoft, a.fonts.microSemi, a.s(22))
		}
		y += a.s(22) + a.s(8)

		th := measureHeight(hdc, a.fonts.item, u.Title, w, dtWordBreak)
		if fits(th) {
			drawText(hdc, a.fonts.item, colForeground, u.Title, rect{int32(x), int32(y), int32(x + w), int32(y + th)}, dtLeft|dtTop|dtWordBreak)
		}
		y += th + a.s(5)

		var meta []string
		if u.Version != "" {
			meta = append(meta, "Version "+u.Version)
		}
		if u.Date != "" {
			meta = append(meta, formatDateLong(u.Date))
		}
		if u.SizeBytes > 0 {
			meta = append(meta, formatBytes(u.SizeBytes))
		}
		if len(meta) > 0 && fits(a.s(17)) {
			drawText(hdc, a.fonts.small, colMuted, strings.Join(meta, " · "), rect{int32(x), int32(y), int32(x + w), int32(y + a.s(17))}, dtLeft|dtTop|dtSingleLine|dtEndEllipsis)
		}
		y += a.s(19)

		if u.Reason != "" && (strings.Contains(u.Reason, "numbering scheme") || strings.Contains(u.Reason, "No driver is installed")) {
			rh := measureHeight(hdc, a.fonts.small, u.Reason, w, dtWordBreak)
			if fits(rh) {
				drawText(hdc, a.fonts.small, colMuted, u.Reason, rect{int32(x), int32(y), int32(x + w), int32(y + rh)}, dtLeft|dtTop|dtWordBreak)
			}
			y += rh + a.s(5)
		}
		if !u.Installable {
			msg := "This package cannot be installed automatically."
			rh := measureHeight(hdc, a.fonts.small, msg, w, dtWordBreak)
			if fits(rh) {
				drawText(hdc, a.fonts.small, colDangerSoftFg, msg, rect{int32(x), int32(y), int32(x + w), int32(y + rh)}, dtLeft|dtTop|dtWordBreak)
			}
			y += rh + a.s(5)
		}
	} else {
		if fits(a.s(18)) {
			drawText(hdc, a.fonts.microSemi, hintColor(), "DRIVER STATUS", rect{int32(x), int32(y), int32(x + w), int32(y + a.s(14))}, dtLeft|dtTop|dtSingleLine)
		}
		y += a.s(16)
		status := a.noUpdateText(d)
		sh := measureHeight(hdc, a.fonts.small, status, w, dtWordBreak)
		if fits(sh) {
			drawText(hdc, a.fonts.small, colMuted, status, rect{int32(x), int32(y), int32(x + w), int32(y + sh)}, dtLeft|dtTop|dtWordBreak)
		}
		y += sh + a.s(6)
	}
	for _, n := range d.Notes {
		nh := measureHeight(hdc, a.fonts.small, n, w, dtWordBreak)
		if !fits(nh) {
			break
		}
		drawText(hdc, a.fonts.small, colMuted, n, rect{int32(x), int32(y), int32(x + w), int32(y + nh)}, dtLeft|dtTop|dtWordBreak)
		y += nh + a.s(5)
	}
	pRestoreDC.Call(hdc, ^uintptr(0))

	// Buttons.
	if showCopy {
		a.drawButton(hdc, copyR, "Copy hardware ID", btnBordered, true, a.hoverIs(hitCopyDetail, a.selectedDev))
		a.hits = append(a.hits, hit{rc: copyR, kind: hitCopyDetail, payload: a.selectedDev})
	}
	if showInst {
		a.drawButton(hdc, instR, "Install update", btnAccent, !a.installing && !a.scanning, a.hoverIs(hitInstallDetail, a.selectedDev))
		a.hits = append(a.hits, hit{rc: instR, kind: hitInstallDetail, payload: a.selectedDev})
	}
	if showRepair {
		v := btnAccent
		if rec.Kind == repair.KindRestartWindows {
			v = btnDanger
		}
		a.drawButton(hdc, repairR, rec.Label, v, !a.installing && !a.scanning, a.hoverIs(hitRepair, a.selectedDev))
		a.hits = append(a.hits, hit{rc: repairR, kind: hitRepair, payload: a.selectedDev, data: rec.Kind})
	}
}

// ---- About view ---------------------------------------------------------------------

func (a *app) paintAbout(hdc uintptr) {
	sideW := a.s(68)
	L := sideW + a.s(30)
	R := a.W - a.s(30)
	drawText(hdc, a.fonts.title, colForeground, "About windows-drivers", rect{int32(L), int32(a.s(20)), int32(L + a.s(400)), int32(a.s(52))}, dtLeft|dtTop|dtSingleLine)

	cardW := minInt2(R-L, a.s(820))
	cardH := a.H - a.s(134)
	if cardH < a.s(300) {
		cardH = a.s(300)
	}
	top := a.s(78)
	g := newGfx(hdc)
	g.card(L, top, cardW, cardH, a.s(16), colSurface, colRing)
	g.close()

	pad := a.s(24)
	x := L + pad
	w := cardW - 2*pad
	y := top + a.s(22)

	ic := a.s(40)
	if a.hIcon != 0 {
		pDrawIconEx.Call(hdc, uintptr(x), uintptr(y), a.hIcon, uintptr(ic), uintptr(ic), 0, 0, 3)
	}
	tx := x + ic + a.s(14)
	tw := textWidth(hdc, a.fonts.title, "windows-drivers")
	drawText(hdc, a.fonts.title, colForeground, "windows-drivers", rect{int32(tx), int32(y - a.s(2)), int32(tx + tw + 4), int32(y + a.s(30))}, dtLeft|dtVCenter|dtSingleLine)
	drawText(hdc, a.fonts.small, colMuted, "v"+appVersion(), rect{int32(tx + tw + a.s(10)), int32(y + a.s(4)), int32(tx + tw + a.s(100)), int32(y + a.s(28))}, dtLeft|dtVCenter|dtSingleLine)
	y += ic + a.s(16)

	y += a.drawWrappedAt(hdc, a.fonts.body, colMuted,
		"A driver checker for Windows that uses only official sources — Windows Update and the Microsoft Update Catalog. Scanning never changes anything and needs no administrator rights.",
		x, y, w, dtWordBreak) + a.s(12)

	bullets := []string{
		"Official sources only: the Windows Update Agent and the Microsoft Update Catalog.",
		"Installing asks for elevation (UAC), creates a System Restore point, verifies the download's SHA-1 digest, Authenticode signature and the device hardware ID, then installs the package with pnputil.",
		"No bundles, no third-party driver packs, no background services.",
	}
	for _, b := range bullets {
		bw := textWidth(hdc, a.fonts.small, "•")
		drawText(hdc, a.fonts.small, colAccentSoftFg, "•", rect{int32(x), int32(y), int32(x + bw + 4), int32(y + a.s(18))}, dtLeft|dtTop|dtSingleLine)
		bh := a.drawWrappedAt(hdc, a.fonts.small, colForeground, b, x+a.s(16), y, w-a.s(16), dtWordBreak)
		y += bh + a.s(7)
	}
	y += a.s(8)
	if y < top+cardH-a.s(60) {
		drawText(hdc, a.fonts.microSemi, hintColor(), "DATA & COMMAND LINE", rect{int32(x), int32(y), int32(x + w), int32(y + a.s(14))}, dtLeft|dtTop|dtSingleLine)
	}
	y += a.s(18)
	lines := []string{
		"Data directory: " + a.opts.DataDir,
		"Report: windows-drivers.exe --scan --json --out report.json",
		"Elevated helper: windows-drivers.exe --apply job.json --result result.json",
	}
	if a.rep != nil {
		lines = append(lines, fmt.Sprintf("This machine: %s · %s", osLineText(a.rep), hwLineText(a.rep)))
	}
	for _, ln := range lines {
		if y > top+cardH-a.s(20) {
			break
		}
		lh := a.drawWrappedAt(hdc, a.fonts.small, colMuted, ln, x, y, w, dtWordBreak)
		y += lh + a.s(5)
	}
	if a.rep != nil && len(a.rep.Notes) > 0 && y < top+cardH-a.s(40) {
		y += a.s(8)
		drawText(hdc, a.fonts.microSemi, hintColor(), "SCAN NOTES", rect{int32(x), int32(y), int32(x + w), int32(y + a.s(14))}, dtLeft|dtTop|dtSingleLine)
		y += a.s(18)
		for _, n := range a.rep.Notes {
			if y > top+cardH-a.s(20) {
				break
			}
			nh := a.drawWrappedAt(hdc, a.fonts.small, colMuted, n, x, y, w, dtWordBreak)
			y += nh + a.s(5)
		}
	}
}

// ---- toast ---------------------------------------------------------------------------

func (a *app) paintToast(hdc uintptr) {
	if a.toastKind == 0 || a.toastText == "" {
		return
	}
	L := a.s(68) + a.s(30)
	R := a.W - a.s(30)
	w := minInt2(a.s(660), R-L)
	x := (a.s(68)+a.W)/2 - w/2
	pad := a.s(12)
	textW := w - pad*2 - a.s(34)
	th := measureHeight(hdc, a.fonts.small, a.toastText, textW, dtWordBreak)
	h := maxInt(a.s(46), th+a.s(20))
	y := a.H - a.s(30) - h - a.s(12)
	var bg, hue uint32
	var glyph glyphKind
	switch a.toastKind {
	case 1:
		bg, hue, glyph = colSuccessSoft, colSuccess, glyphCheck
	case 2:
		bg, hue, glyph = colDangerSoft, colDangerSoftFg, glyphAlert
	default:
		bg, hue, glyph = colAccentSoft, colAccentSoftFg, glyphInfo
	}
	g := newGfx(hdc)
	g.card(x, y, w, h, a.s(14), bg, blend(bg, hue, 0.42))
	g.close()
	a.glyph(hdc, glyph, x+pad+a.s(10), y+h/2, a.s(21), hue, bg)
	drawText(hdc, a.fonts.small, colForeground, a.toastText, rect{int32(x + pad + a.s(30)), int32(y + (h-th)/2), int32(x + pad + a.s(30) + textW), int32(y + (h-th)/2 + th)}, dtLeft|dtTop|dtWordBreak)
	// close ×
	cr := rect{int32(x + w - a.s(36)), int32(y + (h-a.s(24))/2), int32(x + w - a.s(12)), int32(y + (h+a.s(24))/2)}
	col := colMuted
	if a.hoverIs(hitToastClose) {
		col = colForeground
	}
	drawText(hdc, a.fonts.smallSemi, col, "×", cr, dtCenter|dtVCenter|dtSingleLine)
	a.hits = append(a.hits, hit{rc: cr, kind: hitToastClose})
}

// ---- popup menu -------------------------------------------------------------------------

func (a *app) paintMenu(hdc uintptr) {
	m := a.menu
	if m == nil {
		return
	}
	g := newGfx(hdc)
	g.card(int(m.rc.Left), int(m.rc.Top), int(m.rc.Right-m.rc.Left), int(m.rc.Bottom-m.rc.Top), a.s(12), colOverlay, rgb(0x3D, 0x3D, 0x44))
	g.close()
	for i, it := range m.items {
		r := m.rects[i]
		if a.menuHover == i && it.enabled {
			g = newGfx(hdc)
			g.fillRound(int(r.Left), int(r.Top), int(r.Right-r.Left), int(r.Bottom-r.Top), a.s(8), colSurfaceHigh)
			g.close()
		}
		col := colForeground
		if !it.enabled {
			col = colFaint
		}
		drawText(hdc, a.fonts.small, col, it.label, rect{r.Left + int32(a.s(11)), r.Top, r.Right - int32(a.s(11)), r.Bottom}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	}
}

// ---- details text helpers -------------------------------------------------------------

func (a *app) drawWrappedAt(hdc, font uintptr, color uint32, text string, x, y, w int, flags uint32) int {
	h := measureHeight(hdc, font, text, w, flags)
	drawText(hdc, font, color, text, rect{int32(x), int32(y), int32(x + w), int32(y + h)}, flags|dtLeft|dtTop)
	return h
}

func measureHeight(hdc, font uintptr, text string, w int, flags uint32) int {
	if text == "" {
		return 0
	}
	_, h := measureText(hdc, font, text, w, flags)
	return h
}

// drawKV renders a label/value row with a wrapped value. Returns the next y.
func (a *app) drawKV(hdc uintptr, label, value string, x, y, w int, fits func(int) bool) int {
	labelW := a.s(86)
	vx := x + labelW
	vw := w - labelW
	vh := measureHeight(hdc, a.fonts.small, value, vw, dtWordBreak)
	rowH := vh
	if lh := measureHeight(hdc, a.fonts.small, label, labelW, dtSingleLine); lh > rowH {
		rowH = lh
	}
	rowH += a.s(3)
	if !fits(rowH) {
		return y + rowH
	}
	drawText(hdc, a.fonts.small, colMuted, label, rect{int32(x), int32(y + 1), int32(vx), int32(y + rowH)}, dtLeft|dtTop|dtSingleLine)
	drawText(hdc, a.fonts.small, colForeground, value, rect{int32(vx), int32(y), int32(vx + vw), int32(y + vh)}, dtLeft|dtTop|dtWordBreak)
	return y + rowH + a.s(4)
}

// drawKVLong renders a label/value row whose value has no spaces (hardware ID).
func (a *app) drawKVLong(hdc uintptr, label, value string, x, y, w int, fits func(int) bool) int {
	labelW := a.s(86)
	vx := x + labelW
	vw := w - labelW
	lines := wrapLong(hdc, a.fonts.mono, value, vw)
	lineH := a.s(15)
	rowH := len(lines)*lineH + a.s(6)
	if !fits(rowH) {
		return y + rowH
	}
	drawText(hdc, a.fonts.small, colMuted, label, rect{int32(x), int32(y + 1), int32(vx), int32(y + lineH + 2)}, dtLeft|dtTop|dtSingleLine)
	for i, ln := range lines {
		ly := y + i*lineH
		drawText(hdc, a.fonts.mono, colMuted, ln, rect{int32(vx), int32(ly), int32(vx + vw), int32(ly + lineH)}, dtLeft|dtTop|dtSingleLine)
	}
	return y + rowH + a.s(3)
}

// wrapLong breaks a long unbroken string into lines that fit maxW, preferring
// breaks after separators found in hardware IDs.
func wrapLong(hdc, font uintptr, s string, maxW int) []string {
	if s == "" {
		return nil
	}
	var lines []string
	cur := ""
	for _, r := range s {
		cand := cur + string(r)
		if cur != "" && textWidth(hdc, font, cand) > maxW {
			cut := len(cur)
			for i := len(cur) - 1; i >= 0 && i >= len(cur)-12; i-- {
				if cur[i] == '\\' || cur[i] == '&' || cur[i] == '_' || cur[i] == '-' {
					cut = i + 1
					break
				}
			}
			lines = append(lines, cur[:cut])
			cur = cur[cut:] + string(r)
		} else {
			cur = cand
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// ---- status text helpers ---------------------------------------------------------------

func statusShortText(d *model.Device) string {
	switch d.State {
	case model.StateMissing:
		return "Missing driver"
	case model.StateOutdated:
		if d.HasProblem && d.ProblemCode > 0 {
			return fmt.Sprintf("Update · Error %d", d.ProblemCode)
		}
		return "Update available"
	case model.StateProblem:
		if d.ProblemCode > 0 {
			return fmt.Sprintf("Device error (Code %d)", d.ProblemCode)
		}
		return "Device error"
	}
	if !d.HasDriver && !d.Synthetic {
		return "No driver package"
	}
	return "Up to date"
}

// statusTableText is the compact status label used in the devices table.
func statusTableText(d *model.Device) string {
	switch d.State {
	case model.StateMissing:
		return "Missing"
	case model.StateOutdated:
		if d.HasProblem && d.ProblemCode > 0 {
			return fmt.Sprintf("Update · Error %d", d.ProblemCode)
		}
		return "Update available"
	case model.StateProblem:
		if d.ProblemCode > 0 {
			return fmt.Sprintf("Error · Code %d", d.ProblemCode)
		}
		return "Error"
	}
	if !d.HasDriver && !d.Synthetic {
		return "No driver"
	}
	return "Up to date"
}

func statusColors(d *model.Device) (fg, dot uint32) {
	switch d.State {
	case model.StateMissing:
		return colDangerSoftFg, colDanger
	case model.StateOutdated:
		return colWarning, colWarning
	case model.StateProblem:
		return colDangerSoftFg, colDanger
	}
	if !d.HasDriver && !d.Synthetic {
		return colMuted, colFaint
	}
	return colSuccessSoftFg, colSuccess
}

func statusPillText(d *model.Device) string {
	switch d.State {
	case model.StateMissing:
		return "Missing driver"
	case model.StateOutdated:
		return "Update available"
	case model.StateProblem:
		return "Device error"
	}
	if !d.HasDriver && !d.Synthetic {
		return "No driver package"
	}
	return "Up to date"
}

func statusPillStyle(d *model.Device) (fg, bg uint32) {
	switch d.State {
	case model.StateMissing, model.StateProblem:
		return colDangerSoftFg, colDangerSoft
	case model.StateOutdated:
		return colWarning, colWarningSoft
	}
	if !d.HasDriver && !d.Synthetic {
		return colMuted, colSurfaceHigh
	}
	return colSuccessSoftFg, colSuccessSoft
}

func (a *app) noUpdateText(d *model.Device) string {
	if d.HasProblem && (d.ProblemCode == 14 || d.ProblemCode == 45) {
		return "The driver is installed and Windows will start the device after a restart. Restart the computer to finish."
	}
	if d.Missing {
		return "No driver is installed for this device. No catalog release matching its hardware ID was found; check the manufacturer's support page, or let Windows Update run."
	}
	if !d.HasDriver {
		return "No driver package is loaded for this device and Windows reports no problem with it. No newer driver was found in Windows Update or the Microsoft Update Catalog."
	}
	if providerIsMS(d.DriverProvider) && d.CatalogQuery == "" {
		return "This device uses a Microsoft-supplied driver. No newer driver was found in Windows Update."
	}
	if d.CatalogQuery == "" {
		return "No newer driver was found in Windows Update, and this device is not indexed by the Microsoft Update Catalog."
	}
	return "No newer driver was found in Windows Update or the Microsoft Update Catalog for this device."
}

func providerIsMS(p string) bool {
	p = strings.ToLower(strings.TrimSpace(p))
	return p == "" || strings.HasPrefix(p, "microsoft")
}

func shortSigner(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "Signed"
	}
	if strings.Contains(s, "Hardware Compatibility Publisher") {
		return "Microsoft WHQL (WHCP)"
	}
	if s == "Microsoft Windows" {
		return "Microsoft Windows (inbox)"
	}
	return s
}

func classLabel(c string) string {
	switch strings.ToUpper(strings.TrimSpace(c)) {
	case "MEDIA":
		return "Audio / Media"
	case "NET":
		return "Network"
	case "DISPLAY":
		return "Display"
	case "BLUETOOTH":
		return "Bluetooth"
	case "SYSTEM":
		return "System"
	case "HIDCLASS":
		return "Input device"
	case "KEYBOARD":
		return "Keyboard"
	case "MOUSE":
		return "Mouse"
	case "MONITOR":
		return "Monitor"
	case "DISKDRIVE":
		return "Disk drive"
	case "HDC", "SCSIADAPTER":
		return "Storage controller"
	case "USB":
		return "USB"
	case "SECURITYDEVICES":
		return "Security device"
	case "PORTS":
		return "Port"
	case "IMAGE":
		return "Imaging"
	case "CAMERA":
		return "Camera"
	case "FIRMWARE":
		return "Firmware"
	case "BATTERY":
		return "Battery"
	case "WINDOWS UPDATE":
		return "Windows Update"
	}
	return c
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatDateLong(s string) string {
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(s)); err == nil {
		return t.Format("2 Jan 2006")
	}
	return s
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func osLineText(rep *model.Report) string {
	cap := strings.TrimSpace(rep.OS.Caption)
	cap = strings.TrimPrefix(cap, "Microsoft ")
	parts := []string{}
	if rep.Machine.ComputerName != "" {
		parts = append(parts, rep.Machine.ComputerName)
	}
	osPart := cap
	if rep.OS.DisplayVersion != "" {
		osPart += " " + rep.OS.DisplayVersion
	}
	b := rep.OS.Build
	if b == "" {
		b = strconv.Itoa(rep.OS.BuildNumber())
	}
	osPart += fmt.Sprintf(" (build %s)", b)
	parts = append(parts, osPart)
	return strings.Join(parts, "  ·  ")
}

func shortCPU(s string) string {
	s = strings.TrimSpace(s)
	repl := strings.NewReplacer("(R)", "", "(TM)", "", " CPU", "", " Processor", "")
	s = repl.Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func hwLineText(rep *model.Report) string {
	m := rep.Machine
	var parts []string
	if c := shortCPU(m.CPUName); c != "" {
		parts = append(parts, c)
	}
	if m.MemorySummary != "" {
		parts = append(parts, m.MemorySummary)
	}
	for _, g := range m.GPUs {
		if n := strings.TrimSpace(g.Name); n != "" {
			parts = append(parts, n)
		}
	}
	if m.BoardProduct != "" {
		parts = append(parts, m.BoardProduct)
	}
	if m.BIOSVersion != "" {
		parts = append(parts, "BIOS "+m.BIOSVersion)
	}
	return strings.Join(parts, "  ·  ")
}

// ---- Fix view ---------------------------------------------------------------------

func (a *app) paintFix(hdc uintptr) {
	sideW := a.s(68)
	L := sideW + a.s(30)
	R := a.W - a.s(30)
	drawText(hdc, a.fonts.title, colForeground, "Fix", rect{int32(L), int32(a.s(20)), int32(L + a.s(240)), int32(a.s(52))}, dtLeft|dtTop|dtSingleLine)
	sub := "Repair broken devices. Every repair asks for elevation (UAC) and re-checks the device afterwards."
	drawText(hdc, a.fonts.small, colMuted, sub, rect{int32(L), int32(a.s(56)), int32(R - a.s(140)), int32(a.s(74))}, dtLeft|dtTop|dtSingleLine|dtEndEllipsis)
	sr := rect{int32(R - a.s(110)), int32(a.s(24)), int32(R), int32(a.s(60))}
	scanLabel := "Scan again"
	if a.scanning {
		scanLabel = "Scanning…"
	}
	a.drawButton(hdc, sr, scanLabel, btnBordered, !a.scanning && !a.installing, a.hoverIs(hitScan))
	a.hits = append(a.hits, hit{rc: sr, kind: hitScan})

	top := a.s(100)
	bottom := a.H - a.s(34)
	vh := bottom - top
	iss := a.issueDevs()
	if a.rep == nil {
		drawText(hdc, a.fonts.small, colMuted, "Reading hardware and drivers…", rect{int32(L), int32(top), int32(R), int32(bottom)}, dtCenter|dtVCenter|dtSingleLine)
		a.frame.curContentH, a.frame.curViewH = 0, vh
		return
	}
	pad := a.s(18)
	cardW := R - L
	type fixRow struct{ di, y, h int }
	var rows []fixRow
	contentH := 0
	if len(iss) == 0 {
		contentH = a.s(160) + a.s(16)
	} else {
		for _, di := range iss {
			d := &a.rep.Devices[di]
			rec := repair.Recommend(d)
			th := measureHeight(hdc, a.fonts.small, rec.What, cardW-2*pad, dtWordBreak)
			h := pad + a.s(38) + a.s(8) + th + a.s(18)
			if h < a.s(100) {
				h = a.s(100)
			}
			rows = append(rows, fixRow{di: di, y: contentH, h: h})
			contentH += h + a.s(12)
		}
		contentH += a.s(6)
	}
	a.fixScroll = clampInt(a.fixScroll, 0, maxInt(0, contentH-vh))
	a.frame.curContentH, a.frame.curViewH = contentH, vh

	pSaveDC.Call(hdc)
	pIntersectClipRect.Call(hdc, uintptr(L), uintptr(top), uintptr(R), uintptr(bottom))
	if len(iss) == 0 {
		y := top - a.fixScroll
		g := newGfx(hdc)
		g.card(L, y, cardW, a.s(160), a.s(16), colSurface, colRing)
		g.close()
		cx := L + cardW/2
		ic := a.s(46)
		ix, iy := cx-ic/2, y+a.s(24)
		g = newGfx(hdc)
		g.fillRound(ix, iy, ic, ic, ic/2, colSuccessSoft)
		g.close()
		a.glyph(hdc, glyphCheck, ix+ic/2, iy+ic/2, a.s(26), colSuccess, colSuccessSoft)
		drawText(hdc, a.fonts.section, colForeground, "No broken devices", rect{int32(cx - cardW/2 + a.s(20)), int32(y + a.s(82)), int32(cx + cardW/2 - a.s(20)), int32(y + a.s(108))}, dtCenter|dtVCenter|dtSingleLine)
		drawText(hdc, a.fonts.small, colMuted, "Windows reports no device problems right now. If something still misbehaves, run Scan again or check the Devices view.", rect{int32(cx - cardW/2 + a.s(40)), int32(y + a.s(108)), int32(cx + cardW/2 - a.s(40)), int32(y + a.s(146))}, dtCenter|dtTop|dtWordBreak)
	} else {
		for _, row := range rows {
			sy := top - a.fixScroll + row.y
			if sy+row.h <= top || sy >= bottom {
				continue
			}
			a.drawFixCard(hdc, row.di, L, sy, cardW, row.h, pad)
		}
	}
	pRestoreDC.Call(hdc, ^uintptr(0))
	a.paintScrollbar(hdc, R, top, bottom, contentH, vh, a.fixScroll)
}

func (a *app) drawFixCard(hdc uintptr, di, L, y, cardW, cardH, pad int) {
	d := &a.rep.Devices[di]
	rec := repair.Recommend(d)
	R := L + cardW
	cardR := rect{int32(L), int32(y), int32(R), int32(y + cardH)}
	bg, ring := colSurface, colRing
	if a.hoverIs(hitRowOpen, di) {
		bg, ring = colSurfaceHover, colRingHover
	}
	g := newGfx(hdc)
	g.card(L, y, cardW, cardH, a.s(14), bg, ring)
	g.close()

	// Danger badge.
	bx, by := L+pad, y+pad
	g = newGfx(hdc)
	g.fillRound(bx, by, a.s(40), a.s(40), a.s(10), colDangerSoft)
	g.close()
	a.glyph(hdc, glyphAlert, bx+a.s(20), by+a.s(20), a.s(22), colDangerSoftFg, colDangerSoft)

	// Buttons on the title row, right aligned.
	btnH := a.s(34)
	btnY := y + pad + 2
	btnTop := int32(btnY)
	rightEdge := R - pad
	busy := a.installing || a.scanning
	actionsLeft := rightEdge
	if rec.Kind != "" {
		label := rec.Label
		mainW := textWidth(hdc, a.fonts.button, label) + a.s(40)
		if mainW < a.s(150) {
			mainW = a.s(150)
		}
		totalW := mainW + a.s(34)
		btnR := rect{int32(rightEdge - totalW), btnTop, int32(rightEdge), btnTop + int32(btnH)}
		v := btnAccent
		if rec.Kind == repair.KindRestartWindows {
			v = btnDanger
		}
		mainR, moreR := a.drawSplitButton(hdc, btnR, float64(mainW)/float64(totalW), label, v, !busy, a.hoverIs(hitRepair, di), a.hoverIs(hitRepairMore, di))
		a.hits = append(a.hits,
			hit{rc: mainR, kind: hitRepair, payload: di, data: rec.Kind},
			hit{rc: moreR, kind: hitRepairMore, payload: di})
		actionsLeft = int(btnR.Left)
	} else {
		w := textWidth(hdc, a.fonts.button, "View device details") + a.s(36)
		btnR := rect{int32(rightEdge - w), btnTop, int32(rightEdge), btnTop + int32(btnH)}
		a.drawButton(hdc, btnR, "View device details", btnBordered, true, a.hoverIs(hitRowOpen, di))
		a.hits = append(a.hits, hit{rc: btnR, kind: hitRowOpen, payload: di})
		actionsLeft = int(btnR.Left)
	}

	// Title + status chip.
	tx := bx + a.s(40) + a.s(14)
	titleMax := actionsLeft - a.s(14) - tx
	if titleMax < a.s(80) {
		titleMax = a.s(80)
	}
	titleR := rect{int32(tx), int32(btnY), int32(tx + titleMax), int32(btnY + btnH)}
	drawText(hdc, a.fonts.item, colForeground, d.Name, titleR, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	titleW := minInt2(textWidth(hdc, a.fonts.item, d.Name), titleMax)
	chip := "Device needs attention"
	if d.ProblemCode > 0 {
		chip = fmt.Sprintf("%s · Code %d", firstNonEmpty(d.ProblemShort, "Device error"), d.ProblemCode)
	} else if d.Missing {
		chip = "Missing driver"
	}
	chipW := textWidth(hdc, a.fonts.microSemi, chip) + a.s(16)
	if tx+titleW+a.s(10)+chipW <= actionsLeft-a.s(8) {
		a.drawChip(hdc, tx+titleW+a.s(10), btnY+(btnH-a.s(22))/2, chip, colDangerSoftFg, colDangerSoft, a.fonts.microSemi, a.s(22))
	}

	// Explanation.
	ty := y + pad + a.s(38) + a.s(8)
	tw := cardW - 2*pad
	th := measureHeight(hdc, a.fonts.small, rec.What, tw, dtWordBreak)
	drawText(hdc, a.fonts.small, colMuted, rec.What, rect{int32(L + pad), int32(ty), int32(L + pad + tw), int32(ty + th)}, dtLeft|dtTop|dtWordBreak)

	a.hits = append(a.hits, hit{rc: cardR, kind: hitRowOpen, payload: di})
}
