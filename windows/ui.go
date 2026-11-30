package main

// Layout, painting and input handling for the TuiBrave window.

import (
	"strings"
	"unsafe"
)

const (
	hitNone = iota
	hitEdit
	hitSwitch
	hitInstall
	hitRemove
	hitLog
	hitTitle
	hitMin
	hitMax
	hitClose
)

type layout struct {
	logo     rect
	title    rect
	subtitle rect
	minBtn   rect
	maxBtn   rect
	closeBtn rect
	purchase rect
	edit     rect
	proxy    rect
	sw       rect
	cert     rect
	install  rect
	remove   rect
	logCard  rect
	logView  rect
}

func computeLayout(w, h int32) layout {
	m := dp(22)
	cardW := w - 2*m
	x := m
	y := dp(70)

	var L layout
	L.logo = rect{m, dp(12), m + dp(44), dp(56)}
	L.title = rect{L.logo.right + dp(14), dp(8), w - m - dp(150), dp(36)}
	L.subtitle = rect{L.logo.right + dp(14), dp(36), w - m - dp(150), dp(56)}

	btnW, btnH := dp(44), dp(30)
	bx := w - m - btnW
	L.closeBtn = rect{bx, dp(8), bx + btnW, dp(8) + btnH}
	bx -= btnW
	L.maxBtn = rect{bx, dp(8), bx + btnW, dp(8) + btnH}
	bx -= btnW
	L.minBtn = rect{bx, dp(8), bx + btnW, dp(8) + btnH}

	L.purchase = rect{x, y, x + cardW, y + dp(112)}
	y = L.purchase.bottom + dp(12)
	L.proxy = rect{x, y, x + cardW, y + dp(132)}
	y = L.proxy.bottom + dp(12)
	L.cert = rect{x, y, x + cardW, y + dp(168)}
	y = L.cert.bottom + dp(12)
	logBottom := h - dp(18)
	if logBottom < y+dp(90) {
		logBottom = y + dp(90)
	}
	L.logCard = rect{x, y, x + cardW, logBottom}

	L.edit = rect{L.purchase.left + dp(16), L.purchase.top + dp(38), L.purchase.right - dp(16), L.purchase.top + dp(74)}
	L.sw = rect{L.proxy.right - dp(16) - dp(46), L.proxy.top + dp(10), L.proxy.right - dp(16), L.proxy.top + dp(36)}
	btnTop := L.cert.bottom - dp(14) - dp(32)
	L.install = rect{L.cert.left + dp(16), btnTop, L.cert.left + dp(16) + dp(150), btnTop + dp(32)}
	L.remove = rect{L.install.right + dp(10), btnTop, L.install.right + dp(10) + dp(176), btnTop + dp(32)}
	L.logView = rect{L.logCard.left + dp(12), L.logCard.top + dp(32), L.logCard.right - dp(12), L.logCard.bottom - dp(10)}
	return L
}

func (a *app) clientSize() (int32, int32) {
	var rc rect
	pGetClientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&rc)))
	return rc.right, rc.bottom
}

func (a *app) layout() layout {
	w, h := a.clientSize()
	return computeLayout(w, h)
}

func (a *app) hitTest(x, y int32) int {
	L := a.layout()
	switch {
	case L.closeBtn.contains(x, y):
		return hitClose
	case L.maxBtn.contains(x, y):
		return hitMax
	case L.minBtn.contains(x, y):
		return hitMin
	case L.edit.contains(x, y):
		return hitEdit
	case L.sw.contains(x, y):
		return hitSwitch
	case L.install.contains(x, y):
		return hitInstall
	case L.remove.contains(x, y):
		return hitRemove
	case L.logView.contains(x, y):
		return hitLog
	case y < dp(64):
		return hitTitle
	}
	return hitNone
}

func (a *app) statusColor() uint32 {
	switch a.kind {
	case statusOn:
		return colAccent
	case statusBusy:
		return colWarn
	case statusError:
		return colDanger
	}
	return colFaint
}

func (a *app) paint(dc uintptr, w, h int32) {
	L := computeLayout(w, h)
	g := newGfx(dc)
	if g != nil {
		g.fillRect(0, 0, w, h, colBg)
		for _, c := range []rect{L.purchase, L.proxy, L.cert, L.logCard} {
			g.fillRoundBorder(c.left, c.top, c.width(), c.height(), dp(14), colCard, colBorder)
		}
		border := colBorderHi
		if a.editFocused {
			border = colAccent
		}
		g.fillRoundBorder(L.edit.left, L.edit.top, L.edit.width(), L.edit.height(), dp(10), colCardAlt, border)
		g.fillRound(L.logView.left, L.logView.top, L.logView.width(), L.logView.height(), dp(10), colBgSoft)

		on := a.eng != nil
		track := colSwitchOff
		if on {
			track = colAccent
		}
		g.fillRound(L.sw.left, L.sw.top, L.sw.width(), L.sw.height(), dp(13), track)
		kr := dp(9)
		kx := L.sw.left + kr + dp(4)
		if on {
			kx = L.sw.right - kr - dp(4)
		}
		g.fillCircle(kx, (L.sw.top+L.sw.bottom)/2, kr, colKnob)

		a.drawButton(g, L.install, true)
		a.drawButton(g, L.remove, false)
		a.drawCaptionBg(g, L.minBtn, hitMin, false)
		a.drawCaptionBg(g, L.maxBtn, hitMax, false)
		a.drawCaptionBg(g, L.closeBtn, hitClose, true)
		g.fillCircle(L.proxy.left+dp(22), L.proxy.top+dp(48), dp(4), a.statusColor())
		g.destroy()
	}

	// Header
	a.drawLogo(dc, L.logo)
	drawText(dc, "TuiBrave", L.title, fontTitle, colText, dtLeft|dtVCenter|dtSingleLine|dtNoprefix)
	drawText(dc, "On-device purchase proxy for Brave Origin", L.subtitle, fontSubtitle, colMuted, dtLeft|dtVCenter|dtSingleLine|dtNoprefix)
	if appVersion != "" && appVersion != "dev" {
		drawText(dc, appVersion, rect{L.title.right - dp(160), L.title.top, L.title.right, L.title.bottom},
			fontSmall, colFaint, dtRight|dtVCenter|dtSingleLine|dtNoprefix)
	}
	a.drawCaptionGlyphs(dc, L)

	a.drawSection(dc, L.purchase, "PURCHASE ID")
	a.drawEdit(dc, L)
	hint := "Brave must use the same Purchase ID · default " + defaultOrderID
	hintCol := colFaint
	if !a.validOrderID() {
		hint = "Only letters, digits, . _ ~ - are allowed"
		hintCol = colDanger
	}
	drawText(dc, hint, rect{L.edit.left, L.edit.bottom + dp(4), L.edit.right, L.edit.bottom + dp(22)},
		fontSmall, hintCol, dtLeft|dtVCenter|dtSingleLine|dtNoprefix)

	a.drawSection(dc, L.proxy, "PROXY")
	statusRect := rect{L.proxy.left + dp(34), L.proxy.top + dp(36), L.proxy.right - dp(16), L.proxy.top + dp(60)}
	drawText(dc, a.status, statusRect, fontBody, colText, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoprefix)
	addr := "System proxy is off"
	if a.eng != nil {
		addr = "HTTP " + a.httpAddr + "   ·   SOCKS5 " + a.socksAddr
	}
	drawText(dc, addr, rect{statusRect.left, L.proxy.top + dp(60), statusRect.right, L.proxy.top + dp(80)},
		fontSmall, colMuted, dtLeft|dtVCenter|dtSingleLine|dtNoprefix)
	drawText(dc,
		"To turn the proxy on, open Brave → Settings → General → Brave Origin and enter the same Purchase ID (default "+defaultOrderID+").",
		rect{L.proxy.left + dp(16), L.proxy.top + dp(84), L.proxy.right - dp(16), L.proxy.top + dp(130)},
		fontSmall, colFaint, dtLeft|dtWordBreak|dtNoprefix)

	a.drawSection(dc, L.cert, "CERTIFICATE")
	rows := []struct {
		label string
		value string
		mono  bool
	}{
		{"Name", a.certName, false},
		{"Expires", a.certExpiry, false},
		{"SHA-256", a.certFingerprint, true},
	}
	y := L.cert.top + dp(36)
	for _, row := range rows {
		drawText(dc, row.label, rect{L.cert.left + dp(16), y, L.cert.left + dp(94), y + dp(18)},
			fontSmall, colFaint, dtLeft|dtVCenter|dtSingleLine|dtNoprefix)
		f := fontSmall
		if row.mono {
			f = fontMono
		}
		drawText(dc, row.value, rect{L.cert.left + dp(94), y, L.cert.right - dp(16), y + dp(18)},
			f, colText, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoprefix)
		y += dp(20)
	}
	certHint := "Trusted for the current Windows user only. Restart Brave after installing."
	certHintCol := colFaint
	if a.certInstalled {
		certHint = "Trusted for the current Windows user."
		certHintCol = colAccent
	}
	drawText(dc, certHint, rect{L.cert.left + dp(16), y + dp(2), L.cert.right - dp(16), y + dp(20)},
		fontSmall, certHintCol, dtLeft|dtVCenter|dtSingleLine|dtNoprefix)

	drawText(dc, "Install certificate", L.install, fontButton, colOnAccent, dtCenter|dtVCenter|dtSingleLine)
	drawText(dc, "Remove certificate…", L.remove, fontButton, colText, dtCenter|dtVCenter|dtSingleLine)

	a.drawSection(dc, L.logCard, "LOG")
	a.drawLog(dc, L.logView)
}

func (a *app) drawSection(dc uintptr, r rect, title string) {
	drawText(dc, title, rect{r.left + dp(16), r.top + dp(10), r.right - dp(16), r.top + dp(30)},
		fontSection, colMuted, dtLeft|dtVCenter|dtSingleLine|dtNoprefix)
}

func (a *app) drawButton(g *gfx, r rect, primary bool) {
	id := hitInstall
	if !primary {
		id = hitRemove
	}
	hover := a.hover == id
	bg := colBtnBg
	border := colBorderHi
	if primary {
		bg = colAccent
		border = colAccent
		if hover {
			bg = colAccentHover
		}
	} else if hover {
		bg = colBtnHover
	}
	if a.pressed == id {
		bg = colAccentDim
		if primary {
			bg = colAccentPress
		}
	}
	g.fillRoundBorder(r.left, r.top, r.width(), r.height(), dp(10), bg, border)
}

func (a *app) drawCaptionBg(g *gfx, r rect, id int, danger bool) {
	if a.hover != id && a.pressed != id {
		return
	}
	col := colBtnHover
	if danger {
		col = colDanger
	} else if a.pressed == id {
		col = colBorderHi
	}
	g.fillRound(r.left, r.top, r.width(), r.height(), dp(8), col)
}

func (a *app) drawCaptionGlyphs(dc uintptr, L layout) {
	col := colMuted
	if a.hover == hitMin || a.pressed == hitMin {
		col = colText
	}
	cx := (L.minBtn.left + L.minBtn.right) / 2
	cy := (L.minBtn.top + L.minBtn.bottom) / 2
	drawLine(dc, cx-dp(5), cy, cx+dp(5), cy, dp(1), col)

	col = colMuted
	if a.hover == hitMax || a.pressed == hitMax {
		col = colText
	}
	cx = (L.maxBtn.left + L.maxBtn.right) / 2
	cy = (L.maxBtn.top + L.maxBtn.bottom) / 2
	if a.maximized {
		s := dp(9)
		drawRectOutline(dc, rect{cx - s/2 + dp(2), cy - s/2 - dp(2), cx + s/2 + dp(2), cy + s/2 - dp(2)}, dp(1), col)
		drawRectOutline(dc, rect{cx - s/2 - dp(2), cy - s/2 + dp(2), cx + s/2 - dp(2), cy + s/2 + dp(2)}, dp(1), col)
	} else {
		s := dp(10)
		drawRectOutline(dc, rect{cx - s/2, cy - s/2, cx + s/2, cy + s/2}, dp(1), col)
	}

	col = colMuted
	if a.hover == hitClose || a.pressed == hitClose {
		col = colOnAccent
	}
	cx = (L.closeBtn.left + L.closeBtn.right) / 2
	cy = (L.closeBtn.top + L.closeBtn.bottom) / 2
	d := dp(5)
	drawLine(dc, cx-d, cy-d, cx+d, cy+d, dp(1), col)
	drawLine(dc, cx-d, cy+d, cx+d, cy-d, dp(1), col)
}

func (a *app) drawEdit(dc uintptr, L layout) {
	textRect := rect{L.edit.left + dp(12), L.edit.top, L.edit.right - dp(12), L.edit.bottom}
	runes := []rune(a.orderID)
	start := 0
	avail := textRect.width()
	if textWidth(dc, string(runes), fontBody) > avail {
		for start < len(runes)-1 && textWidth(dc, string(runes[start:]), fontBody) > avail {
			start++
		}
	}
	drawText(dc, string(runes[start:]), textRect, fontBody, colText, dtLeft|dtVCenter|dtSingleLine|dtNoprefix)
	if a.editFocused && a.caretOn {
		caret := a.caret
		if caret < start {
			caret = start
		}
		if caret > len(runes) {
			caret = len(runes)
		}
		x := textRect.left + textWidth(dc, string(runes[start:caret]), fontBody)
		fillRectColor(dc, rect{x, L.edit.top + dp(9), x + 1, L.edit.bottom - dp(9)}, colAccent)
	}
}

func (a *app) drawLog(dc uintptr, view rect) {
	lineH := dp(15)
	if view.height() < lineH {
		return
	}
	var lines []string
	if a.logText != "" {
		lines = strings.Split(a.logText, "\n")
	}
	visible := int(view.height() / lineH)
	maxScroll := len(lines) - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if a.autoScroll {
		a.logScroll = maxScroll
	}
	if a.logScroll > maxScroll {
		a.logScroll = maxScroll
	}
	if a.logScroll < 0 {
		a.logScroll = 0
	}

	pSaveDC.Call(dc)
	pIntersectClipRect.Call(dc, uintptr(view.left), uintptr(view.top), uintptr(view.right), uintptr(view.bottom))
	if len(lines) == 0 {
		drawText(dc, "Proxy log appears here.", rect{view.left + dp(8), view.top + dp(4), view.right - dp(8), view.top + dp(4) + lineH},
			fontMono, colFaint, dtLeft|dtVCenter|dtSingleLine|dtNoprefix)
	} else {
		for i := 0; i < visible && a.logScroll+i < len(lines); i++ {
			ly := view.top + dp(4) + int32(i)*lineH
			drawText(dc, lines[a.logScroll+i], rect{view.left + dp(8), ly, view.right - dp(10), ly + lineH},
				fontMono, colMuted, dtLeft|dtVCenter|dtSingleLine|dtNoprefix|dtEndEllipsis)
		}
	}
	pRestoreDC.Call(dc, ^uintptr(0))

	if maxScroll > 0 {
		trackH := view.height() - dp(8)
		thumbH := trackH * int32(visible) / int32(len(lines))
		if thumbH < dp(16) {
			thumbH = dp(16)
		}
		offset := trackH * int32(a.logScroll) / int32(maxScroll)
		top := view.top + dp(4) + offset
		if top+thumbH > view.bottom-dp(4) {
			top = view.bottom - dp(4) - thumbH
		}
		fillRectColor(dc, rect{view.right - dp(4), top, view.right - dp(1), top + thumbH}, colBorderHi)
	}
}

func isOrderChar(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	case r == '.', r == '_', r == '~', r == '-':
		return true
	}
	return false
}

func (a *app) setOrderText(s string) {
	a.orderID = s
	runes := len([]rune(s))
	if a.caret > runes {
		a.caret = runes
	}
}

func (a *app) insertRunes(add []rune) {
	if len(add) == 0 {
		return
	}
	runes := []rune(a.orderID)
	if a.caret > len(runes) {
		a.caret = len(runes)
	}
	out := make([]rune, 0, len(runes)+len(add))
	out = append(out, runes[:a.caret]...)
	out = append(out, add...)
	out = append(out, runes[a.caret:]...)
	a.caret += len(add)
	a.setOrderText(string(out))
	a.invalidate()
}

func (a *app) backspace() {
	runes := []rune(a.orderID)
	if a.caret <= 0 || len(runes) == 0 {
		return
	}
	if a.caret > len(runes) {
		a.caret = len(runes)
	}
	a.caret--
	a.setOrderText(string(append(runes[:a.caret], runes[a.caret+1:]...)))
	a.invalidate()
}

func (a *app) deleteForward() {
	runes := []rune(a.orderID)
	if a.caret >= len(runes) {
		return
	}
	a.setOrderText(string(append(runes[:a.caret], runes[a.caret+1:]...)))
	a.invalidate()
}

func (a *app) caretFromX(x int32) int {
	L := a.layout()
	dc, _, _ := user32.NewProc("GetDC").Call(a.hwnd)
	if dc == 0 {
		return len([]rune(a.orderID))
	}
	defer user32.NewProc("ReleaseDC").Call(a.hwnd, dc)
	runes := []rune(a.orderID)
	left := L.edit.left + dp(12)
	for i := 0; i <= len(runes); i++ {
		if left+textWidth(dc, string(runes[:i]), fontBody) >= x {
			return i
		}
	}
	return len(runes)
}

func (a *app) onMouseMove(x, y int32) {
	id := a.hitTest(x, y)
	if id != a.hover {
		a.hover = id
		a.invalidate()
	}
	var cur uintptr
	switch id {
	case hitEdit:
		cur = curIBeam
	case hitSwitch, hitInstall, hitRemove:
		cur = curHand
	default:
		cur = curArrow
	}
	if cur != 0 {
		pSetCursor.Call(cur)
	}
}

func (a *app) onLButtonDown(x, y int32) {
	id := a.hitTest(x, y)
	switch id {
	case hitEdit:
		a.editFocused = true
		a.caret = a.caretFromX(x)
		a.caretOn = true
		a.startCaretTimer()
	case hitSwitch, hitInstall, hitRemove, hitMin, hitMax, hitClose:
		a.pressed = id
		pSetCapture.Call(a.hwnd)
	default:
		a.editFocused = false
	}
	a.invalidate()
}

func (a *app) onLButtonUp(x, y int32) {
	if a.pressed == 0 {
		return
	}
	id := a.pressed
	a.pressed = 0
	pReleaseCapture.Call()
	if a.hitTest(x, y) == id {
		switch id {
		case hitSwitch:
			a.toggleProxy()
		case hitInstall:
			a.installCert()
		case hitRemove:
			a.removeCert()
		case hitMin:
			pShowWindow.Call(a.hwnd, swMinimize)
		case hitMax:
			a.toggleMaximize()
		case hitClose:
			a.requestClose()
		}
	}
	a.invalidate()
}

func (a *app) onMouseWheel(delta int32) {
	L := a.layout()
	lineH := dp(15)
	visible := int(L.logView.height() / lineH)
	if visible <= 0 {
		return
	}
	lines := 0
	if a.logText != "" {
		lines = len(strings.Split(a.logText, "\n"))
	}
	maxScroll := lines - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	a.logScroll -= int(delta/120) * 3
	if a.logScroll > maxScroll {
		a.logScroll = maxScroll
	}
	if a.logScroll < 0 {
		a.logScroll = 0
	}
	a.autoScroll = a.logScroll >= maxScroll
	a.invalidate()
}

func (a *app) onKeyDown(vk int32) {
	if !a.editFocused {
		return
	}
	runes := []rune(a.orderID)
	switch vk {
	case vkBack:
		a.backspace()
	case vkDelete:
		a.deleteForward()
	case vkLeft:
		if a.caret > 0 {
			a.caret--
			a.invalidate()
		}
	case vkRight:
		if a.caret < len(runes) {
			a.caret++
			a.invalidate()
		}
	case vkHome:
		a.caret = 0
		a.invalidate()
	case vkEnd:
		a.caret = len(runes)
		a.invalidate()
	case vkReturn:
		a.saveSettings()
		a.editFocused = false
		a.invalidate()
	case vkEscape:
		a.editFocused = false
		a.invalidate()
	case 'V':
		if ctrlHeld() {
			var add []rune
			for _, r := range clipboardText() {
				if isOrderChar(r) {
					add = append(add, r)
				}
			}
			a.insertRunes(add)
		}
	}
}

func ctrlHeld() bool {
	st, _, _ := pGetKeyState.Call(vkControl)
	return int16(st) < 0
}

func (a *app) onChar(r rune) {
	if !a.editFocused || !isOrderChar(r) {
		return
	}
	a.insertRunes([]rune{r})
}

func (a *app) startCaretTimer() {
	if a.hwnd != 0 {
		pSetTimer.Call(a.hwnd, 2, 530, 0)
	}
}

func (a *app) stopCaretTimer() {
	if a.hwnd != 0 {
		pKillTimer.Call(a.hwnd, 2)
	}
}
