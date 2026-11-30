package main

// Window creation and message pump. Borderless resizable window with a custom
// title area, dark GDI+ rendering, no cgo.

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	gApp                        *app
	curArrow, curIBeam, curHand uintptr
)

// appVersion is injected by the release workflow via
// -ldflags "-X main.appVersion=v1.0"; local builds keep "dev".
var appVersion = "dev"

// reportCrash persists a panic (the GUI binary has no console) and tells the
// user where to find it.
func reportCrash(v any, stack []byte) {
	path := filepath.Join(os.TempDir(), "tuibrave-crash.log")
	if cfg, err := os.UserConfigDir(); err == nil && cfg != "" {
		path = filepath.Join(cfg, "TuiBrave", "crash.log")
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		fmt.Fprintf(f, "--- %s ---\n%v\n%s\n", time.Now().Format(time.RFC3339), v, stack)
		_ = f.Close()
	}
	messageBox(0, fmt.Sprintf("TuiBrave hit an unexpected error:\n\n%v\n\nDetails: %s", v, path),
		"TuiBrave", mbOK|mbIconError|mbTopmost)
}

func wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) (result uintptr) {
	defer func() {
		if r := recover(); r != nil {
			result = 0
			reportCrash(r, debug.Stack())
		}
	}()
	a := gApp
	if a == nil {
		r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wp, lp)
		return r
	}
	switch msg {
	case wmNcHitTest:
		x, y := mousePos(lp)
		pc := screenToClient(hwnd, point{x, y})
		var rc rect
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		b := dp(6)
		leftEdge := pc.x < b
		rightEdge := pc.x >= rc.right-b
		topEdge := pc.y < b
		bottomEdge := pc.y >= rc.bottom-b
		switch {
		case topEdge && leftEdge:
			return htTopLeft
		case topEdge && rightEdge:
			return htTopRight
		case bottomEdge && leftEdge:
			return htBottomLeft
		case bottomEdge && rightEdge:
			return htBottomRight
		case leftEdge:
			return htLeft
		case rightEdge:
			return htRight
		case topEdge:
			return htTop
		case bottomEdge:
			return htBottom
		}
		if pc.y < dp(64) {
			L := computeLayout(rc.right, rc.bottom)
			if L.minBtn.contains(pc.x, pc.y) || L.maxBtn.contains(pc.x, pc.y) || L.closeBtn.contains(pc.x, pc.y) {
				return htClient
			}
			return htCaption
		}
		return htClient

	case wmNcLButtonDblClk:
		if wp == htCaption {
			a.toggleMaximize()
			return 0
		}
		r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wp, lp)
		return r

	case wmGetMinMaxInfo:
		mmi := (*minMaxInfo)(uintptrToPointer(lp))
		mmi.ptMinTrackSize = point{dp(800), dp(640)}
		return 0

	case wmEraseBkgnd:
		return 1

	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc rect
			pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			mem, bmp, old := allocBackBuffer(hdc, rc.right, rc.bottom)
			if mem != 0 {
				a.paint(mem, rc.right, rc.bottom)
				pBitBlt.Call(hdc, 0, 0, uintptr(rc.right), uintptr(rc.bottom), mem, 0, 0, srccopy)
			}
			freeBackBuffer(mem, bmp, old)
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0

	case wmSettingChange, wmThemeChanged:
		if dark := systemDark(); dark != gDark {
			applyTheme(dark)
			a.invalidate()
		}
		return 0

	case wmSize:
		a.invalidate()
		return 0

	case wmMove:
		if a.maximized {
			var r rect
			pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
			if r != workArea() {
				a.maximized = false
				a.invalidate()
			}
		}
		return 0

	case wmTimer:
		switch wp {
		case 1:
			a.poll()
		case 2:
			a.caretOn = !a.caretOn
			a.invalidate()
		}
		return 0

	case wmSetFocus:
		a.caretOn = true
		if a.editFocused {
			a.startCaretTimer()
		}
		a.invalidate()
		return 0

	case wmKillFocus:
		a.stopCaretTimer()
		a.caretOn = false
		a.invalidate()
		return 0

	case wmMouseMove:
		x, y := mousePos(lp)
		a.onMouseMove(x, y)
		tme := trackMouseEvent{cbSize: uint32(unsafe.Sizeof(trackMouseEvent{})), dwFlags: tmeLeave, hwndTrack: hwnd}
		pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		return 0

	case wmMouseLeave:
		a.hover = hitNone
		a.invalidate()
		return 0

	case wmLButtonDown:
		x, y := mousePos(lp)
		a.onLButtonDown(x, y)
		return 0

	case wmLButtonUp:
		x, y := mousePos(lp)
		a.onLButtonUp(x, y)
		return 0

	case wmMouseWheel:
		delta := int32(int16((wp >> 16) & 0xFFFF))
		a.onMouseWheel(delta)
		return 0

	case wmKeyDown:
		a.onKeyDown(int32(wp))
		return 0

	case wmChar:
		a.onChar(rune(wp))
		return 0

	case wmDpiChanged:
		if newDpi := int32(wp & 0xFFFF); newDpi > 0 {
			rebuildFonts(newDpi)
		}
		if lp != 0 {
			r := (*rect)(uintptrToPointer(lp))
			pSetWindowPos.Call(hwnd, 0,
				uintptr(r.left), uintptr(r.top), uintptr(r.width()), uintptr(r.height()),
				swpNoZOrder)
		}
		a.invalidate()
		return 0

	case wmClose:
		a.requestClose()
		return 0

	case wmDestroy:
		a.stopCaretTimer()
		pKillTimer.Call(hwnd, 1)
		destroyFonts()
		shutdownGDIPlus()
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func enableDpiAwareness() {
	if procAddr(pSetDpiAwareness) != 0 {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == -4
		if r, _, _ := pSetDpiAwareness.Call(^uintptr(3)); r != 0 {
			return
		}
	}
	pSetProcessDpiAware.Call()
}

func systemDpi() int32 {
	if procAddr(pGetDpiForSystem) != 0 {
		if dpi, _, _ := pGetDpiForSystem.Call(); dpi != 0 {
			return int32(dpi)
		}
	}
	return 96
}

func main() {
	runtime.LockOSThread()
	defer func() {
		if r := recover(); r != nil {
			reportCrash(r, debug.Stack())
		}
	}()

	enableDpiAwareness()
	if !initGDIPlus() {
		messageBox(0, "GDI+ could not be initialised.", "TuiBrave", mbOK|mbIconError)
		return
	}
	applyTheme(systemDark())
	initLogo()

	gDpi = systemDpi()
	curArrow, _, _ = pLoadCursor.Call(0, idcArrow)
	curIBeam, _, _ = pLoadCursor.Call(0, idcIBeam)
	curHand, _, _ = pLoadCursor.Call(0, idcHand)

	a := newApp()
	gApp = a

	className := utf16ptr("TuiBraveWindow")
	inst, _, _ := pGetModule.Call(0)
	bigW, _, _ := pGetSystemMetrics.Call(smCXIcon)
	bigH, _, _ := pGetSystemMetrics.Call(smCYIcon)
	smW, _, _ := pGetSystemMetrics.Call(smCXSmIcon)
	smH, _, _ := pGetSystemMetrics.Call(smCYSmIcon)
	hIcon := loadAppIcon(inst, int32(bigW), int32(bigH))
	hIconSm := loadAppIcon(inst, int32(smW), int32(smH))
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		style:         csHRedraw | csVRedraw,
		lpfnWndProc:   windows.NewCallback(wndProc),
		hInstance:     inst,
		hIcon:         hIcon,
		hCursor:       curArrow,
		lpszClassName: className,
		hIconSm:       hIconSm,
	}
	if atom, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		messageBox(0, "Could not register the window class: "+err.Error(), "TuiBrave", mbOK|mbIconError)
		return
	}

	w, h := dp(900), dp(740)
	wa := workArea()
	if maxW := wa.width() - dp(40); w > maxW {
		w = maxW
	}
	if maxH := wa.height() - dp(40); h > maxH {
		h = maxH
	}
	if w < dp(800) {
		w = dp(800)
	}
	if h < dp(640) {
		h = dp(640)
	}
	x := wa.left + (wa.width()-w)/2
	y := wa.top + (wa.height()-h)/2
	if y < wa.top {
		y = wa.top
	}
	hwnd, _, err := pCreateWindowEx.Call(
		wsExAppWindow,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16ptr("TuiBrave"))),
		wsPopup|wsThickFrame|wsMinimize|wsMaximize|wsSysMenu,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, inst, 0,
	)
	if hwnd == 0 {
		messageBox(0, "Could not create the window: "+err.Error(), "TuiBrave", mbOK|mbIconError)
		return
	}
	a.hwnd = hwnd
	if hIcon != 0 {
		pSendMessage.Call(hwnd, wmSetIcon, iconBig, hIcon)
	}
	if hIconSm != 0 {
		pSendMessage.Call(hwnd, wmSetIcon, iconSmall, hIconSm)
	}

	rebuildFonts(getDpi(hwnd))
	corner := int32(dwmcpRound)
	pDwmSetWindowAttr.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&corner)), 4)

	a.bootstrap()
	pShowWindow.Call(hwnd, swShow)
	user32.NewProc("UpdateWindow").Call(hwnd)
	pSetTimer.Call(hwnd, 1, 500, 0)

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
