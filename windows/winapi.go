package main

// Win32 bindings: raw syscalls only, no cgo, so the binary cross-builds from
// Linux CI with CGO_ENABLED=0.

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	gdiplus  = windows.NewLazySystemDLL("gdiplus.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	wininet  = windows.NewLazySystemDLL("wininet.dll")
	crypt32  = windows.NewLazySystemDLL("crypt32.dll")
)

var (
	pRegisterClassEx    = user32.NewProc("RegisterClassExW")
	pCreateWindowEx     = user32.NewProc("CreateWindowExW")
	pDefWindowProc      = user32.NewProc("DefWindowProcW")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pGetMessage         = user32.NewProc("GetMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessage    = user32.NewProc("DispatchMessageW")
	pBeginPaint         = user32.NewProc("BeginPaint")
	pEndPaint           = user32.NewProc("EndPaint")
	pInvalidateRect     = user32.NewProc("InvalidateRect")
	pGetClientRect      = user32.NewProc("GetClientRect")
	pLoadCursor         = user32.NewProc("LoadCursorW")
	pSetCursor          = user32.NewProc("SetCursor")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pShowWindow         = user32.NewProc("ShowWindow")
	pSetTimer           = user32.NewProc("SetTimer")
	pKillTimer          = user32.NewProc("KillTimer")
	pSetCapture         = user32.NewProc("SetCapture")
	pReleaseCapture     = user32.NewProc("ReleaseCapture")
	pGetCapture         = user32.NewProc("GetCapture")
	pGetKeyState        = user32.NewProc("GetKeyState")
	pOpenClipboard      = user32.NewProc("OpenClipboard")
	pCloseClipboard     = user32.NewProc("CloseClipboard")
	pGetClipboardData   = user32.NewProc("GetClipboardData")
	pDrawText           = user32.NewProc("DrawTextW")
	pGetTextExtent      = gdi32.NewProc("GetTextExtentPoint32W")
	pSetWindowPos       = user32.NewProc("SetWindowPos")
	pGetDpiForWindow    = user32.NewProc("GetDpiForWindow")
	pGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
	pSetDpiAwareness    = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetProcessDpiAware = user32.NewProc("SetProcessDPIAware")
	pTrackMouseEvent    = user32.NewProc("TrackMouseEvent")
	pMessageBox         = user32.NewProc("MessageBoxW")
	pPostMessage        = user32.NewProc("PostMessageW")
	pSetForegroundWnd   = user32.NewProc("SetForegroundWindow")
	pGetCursorPos       = user32.NewProc("GetCursorPos")
	pScreenToClient     = user32.NewProc("ScreenToClient")
	pSendMessage        = user32.NewProc("SendMessageW")
	pGetWindowRect      = user32.NewProc("GetWindowRect")
	pSystemParameters   = user32.NewProc("SystemParametersInfoW")
	pLoadImage          = user32.NewProc("LoadImageW")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pCreateFont             = gdi32.NewProc("CreateFontW")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pFillRect               = user32.NewProc("FillRect")
	pSaveDC                 = gdi32.NewProc("SaveDC")
	pRestoreDC              = gdi32.NewProc("RestoreDC")
	pIntersectClipRect      = gdi32.NewProc("IntersectClipRect")
	pGetDeviceCaps          = gdi32.NewProc("GetDeviceCaps")
	pCreatePen              = gdi32.NewProc("CreatePen")
	pMoveToEx               = gdi32.NewProc("MoveToEx")
	pLineTo                 = gdi32.NewProc("LineTo")

	pGlobalLock   = kernel32.NewProc("GlobalLock")
	pGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	pGetModule    = kernel32.NewProc("GetModuleHandleW")

	pDwmSetWindowAttr  = dwmapi.NewProc("DwmSetWindowAttribute")
	pInternetSetOption = wininet.NewProc("InternetSetOptionW")

	pGdiplusStartup       = gdiplus.NewProc("GdiplusStartup")
	pGdiplusShutdown      = gdiplus.NewProc("GdiplusShutdown")
	pGdipCreateFromHDC    = gdiplus.NewProc("GdipCreateFromHDC")
	pGdipDeleteGraphics   = gdiplus.NewProc("GdipDeleteGraphics")
	pGdipSetSmoothingMode = gdiplus.NewProc("GdipSetSmoothingMode")
	pGdipCreateSolidFill  = gdiplus.NewProc("GdipCreateSolidFill")
	pGdipDeleteBrush      = gdiplus.NewProc("GdipDeleteBrush")
	pGdipCreatePath       = gdiplus.NewProc("GdipCreatePath")
	pGdipAddPathRectI     = gdiplus.NewProc("GdipAddPathRectangleI")
	pGdipAddPathEllipseI  = gdiplus.NewProc("GdipAddPathEllipseI")
	pGdipDeletePath       = gdiplus.NewProc("GdipDeletePath")
	pGdipFillPath         = gdiplus.NewProc("GdipFillPath")
	pGdipFillEllipseI     = gdiplus.NewProc("GdipFillEllipseI")
	pGdipFillRectangleI   = gdiplus.NewProc("GdipFillRectangleI")
	pGdipCreateBitmapScan = gdiplus.NewProc("GdipCreateBitmapFromScan0")
	pGdipDisposeImage     = gdiplus.NewProc("GdipDisposeImage")
	pGdipDrawImageRectI   = gdiplus.NewProc("GdipDrawImageRectI")
	pGdipSetClipPath      = gdiplus.NewProc("GdipSetClipPath")
	pGdipResetClip        = gdiplus.NewProc("GdipResetClip")

	pCertOpenStore   = crypt32.NewProc("CertOpenStore")
	pCertAddEncoded  = crypt32.NewProc("CertAddEncodedCertificateToStore")
	pCertCloseStore  = crypt32.NewProc("CertCloseStore")
	pCertEnumCerts   = crypt32.NewProc("CertEnumCertificatesInStore")
	pCertDeleteCert  = crypt32.NewProc("CertDeleteCertificateFromStore")
	pCertFreeContext = crypt32.NewProc("CertFreeCertificateContext")
)

const (
	wsPopup      = 0x80000000
	wsThickFrame = 0x00040000
	wsMinimize   = 0x00020000
	wsMaximize   = 0x00010000
	wsSysMenu    = 0x00080000

	wsExAppWindow = 0x00040000

	cwUseDefault = 0x80000000

	csHRedraw = 0x0002
	csVRedraw = 0x0001

	wmDestroy         = 0x0002
	wmMove            = 0x0003
	wmSize            = 0x0005
	wmSetFocus        = 0x0007
	wmKillFocus       = 0x0008
	wmPaint           = 0x000F
	wmClose           = 0x0010
	wmEraseBkgnd      = 0x0014
	wmSettingChange   = 0x001A
	wmThemeChanged    = 0x0318
	wmGetMinMaxInfo   = 0x0024
	wmKeyDown         = 0x0100
	wmChar            = 0x0102
	wmTimer           = 0x0113
	wmMouseMove       = 0x0200
	wmLButtonDown     = 0x0201
	wmLButtonUp       = 0x0202
	wmLButtonDblClk   = 0x0203
	wmMouseWheel      = 0x020A
	wmMouseLeave      = 0x02A3
	wmDpiChanged      = 0x02E0
	wmNcHitTest       = 0x0084
	wmNcLButtonDblClk = 0x00A3

	htClient      = 1
	htCaption     = 2
	htLeft        = 10
	htRight       = 11
	htTop         = 12
	htTopLeft     = 13
	htTopRight    = 14
	htBottom      = 15
	htBottomLeft  = 16
	htBottomRight = 17

	swShow      = 5
	swMinimize  = 6
	swRestore   = 9
	swpNoZOrder = 0x0004

	spiGetWorkArea = 0x0030

	smCXScreen = 0
	smCYScreen = 1
	smCXIcon   = 11
	smCYIcon   = 12
	smCXSmIcon = 49
	smCYSmIcon = 50

	imageIcon      = 1
	lrDefaultColor = 0

	wmSetIcon = 0x0080
	wmGetIcon = 0x007F
	iconSmall = 0
	iconBig   = 1

	idcArrow = 32512
	idcIBeam = 32513
	idcHand  = 32649

	dtLeft        = 0x0000
	dtCenter      = 0x0001
	dtRight       = 0x0002
	dtVCenter     = 0x0004
	dtBottom      = 0x0008
	dtWordBreak   = 0x0010
	dtSingleLine  = 0x0020
	dtNoprefix    = 0x0800
	dtEndEllipsis = 0x8000
	dtCalcRect    = 0x0400

	tmeLeave = 0x0002

	vkBack    = 0x08
	vkReturn  = 0x0D
	vkEscape  = 0x1B
	vkEnd     = 0x23
	vkHome    = 0x24
	vkLeft    = 0x25
	vkRight   = 0x27
	vkDelete  = 0x2E
	vkShift   = 0x10
	vkControl = 0x11

	cfUnicodeText = 13

	internetOptionRefresh         = 37
	internetOptionSettingsChanged = 39

	certStoreProvSystem         = 10
	certSystemStoreCurrentUser  = 0x00010000
	certStoreAddReplaceExisting = 3
	x509AsnEncoding             = 0x00000001
	pkcs7AsnEncoding            = 0x00010000

	mfString = 0x0000

	srccopy = 0x00CC0020

	mbOK        = 0x00000000
	mbIconInfo  = 0x00000040
	mbIconWarn  = 0x00000030
	mbIconError = 0x00000010
	mbTopmost   = 0x00040000

	dwmwaWindowCornerPreference = 33
	dwmcpRound                  = 2

	errorAlreadyExists = 183
)

type rect struct{ left, top, right, bottom int32 }

type point struct{ x, y int32 }

type size struct{ cx, cy int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type minMaxInfo struct {
	ptReserved     point
	ptMaxSize      point
	ptMaxPosition  point
	ptMinTrackSize point
	ptMaxTrackSize point
}

type trackMouseEvent struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   uintptr
	dwHoverTime uint32
}

type certContext struct {
	dwCertEncodingType uint32
	pbCertEncoded      *byte
	cbCertEncoded      uint32
	pCertInfo          uintptr
	hCertStore         uintptr
	dwFlags            uint32
}

func utf16ptr(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		p, _ = windows.UTF16PtrFromString("")
	}
	return p
}

func procAddr(p *windows.LazyProc) uintptr {
	if err := p.Find(); err != nil {
		return 0
	}
	return p.Addr()
}

// uintptrToPointer reinterprets a raw address carried in a message parameter
// as a pointer. It exists to keep go vet's unsafeptr check quiet while still
// expressing the Win32 idiom.
func uintptrToPointer(v uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&v))
}

func allocBackBuffer(ref uintptr, w, h int32) (mem, bmp, old uintptr) {
	if w <= 0 || h <= 0 {
		return 0, 0, 0
	}
	mem, _, _ = pCreateCompatibleDC.Call(ref)
	if mem == 0 {
		return 0, 0, 0
	}
	bmp, _, _ = pCreateCompatibleBitmap.Call(ref, uintptr(w), uintptr(h))
	if bmp == 0 {
		pDeleteDC.Call(mem)
		return 0, 0, 0
	}
	old, _, _ = pSelectObject.Call(mem, bmp)
	return mem, bmp, old
}

func freeBackBuffer(mem, bmp, old uintptr) {
	if mem == 0 {
		return
	}
	if old != 0 {
		pSelectObject.Call(mem, old)
	}
	if bmp != 0 {
		pDeleteObject.Call(bmp)
	}
	pDeleteDC.Call(mem)
}

func clipboardText() string {
	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return ""
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return ""
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer pGlobalUnlock.Call(h)
	return windows.UTF16PtrToString((*uint16)(uintptrToPointer(p)))
}

func messageBox(hwnd uintptr, text, caption string, flags uint32) {
	pMessageBox.Call(hwnd,
		uintptr(unsafe.Pointer(utf16ptr(text))),
		uintptr(unsafe.Pointer(utf16ptr(caption))),
		uintptr(flags))
}

func mousePos(lp uintptr) (int32, int32) {
	return int32(int16(lp & 0xFFFF)), int32(int16((lp >> 16) & 0xFFFF))
}

func screenToClient(hwnd uintptr, p point) point {
	pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&p)))
	return p
}

func cursorPos() point {
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

func getDpi(hwnd uintptr) int32 {
	if procAddr(pGetDpiForWindow) != 0 {
		if dpi, _, _ := pGetDpiForWindow.Call(hwnd); dpi != 0 {
			return int32(dpi)
		}
	}
	if dc, _, _ := user32.NewProc("GetDC").Call(hwnd); dc != 0 {
		dpi, _, _ := pGetDeviceCaps.Call(dc, 88) // LOGPIXELSX
		user32.NewProc("ReleaseDC").Call(hwnd, dc)
		if dpi != 0 {
			return int32(dpi)
		}
	}
	return 96
}

// workArea returns the primary monitor's usable rectangle (taskbar excluded).
func workArea() rect {
	var r rect
	pSystemParameters.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0)
	if r.right <= r.left || r.bottom <= r.top {
		sw, _, _ := pGetSystemMetrics.Call(smCXScreen)
		sh, _, _ := pGetSystemMetrics.Call(smCYScreen)
		return rect{0, 0, int32(sw), int32(sh)}
	}
	return r
}
