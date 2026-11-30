package main

// Palette and typography. The palette follows the Windows app theme
// (Settings → Personalization → Colors → "Choose your default app mode") and
// is re-applied when the system broadcasts a theme change.

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	colBg          uint32
	colBgSoft      uint32
	colCard        uint32
	colCardAlt     uint32
	colBorder      uint32
	colBorderHi    uint32
	colText        uint32
	colMuted       uint32
	colFaint       uint32
	colAccent      uint32
	colAccentDim   uint32
	colAccentHover uint32
	colAccentPress uint32
	colOnAccent    uint32
	colKnob        uint32
	colSwitchOff   uint32
	colBtnBg       uint32
	colBtnHover    uint32
	colDanger      uint32
	colWarn        uint32
)

var gDark = true

// applyTheme installs the dark or light palette.
func applyTheme(dark bool) {
	gDark = dark
	if dark {
		colBg = argb(0xFF, 0x0F, 0x11, 0x15)
		colBgSoft = argb(0xFF, 0x12, 0x15, 0x1B)
		colCard = argb(0xFF, 0x18, 0x1A, 0x20)
		colCardAlt = argb(0xFF, 0x10, 0x13, 0x1A)
		colBorder = argb(0xFF, 0x27, 0x2B, 0x35)
		colBorderHi = argb(0xFF, 0x3D, 0x44, 0x55)
		colText = argb(0xFF, 0xF8, 0xFA, 0xFC)
		colMuted = argb(0xFF, 0x94, 0xA3, 0xB8)
		colFaint = argb(0xFF, 0x64, 0x74, 0x8B)
		colAccent = argb(0xFF, 0x3E, 0xD3, 0xB8)
		colAccentDim = argb(0xFF, 0x1F, 0x6F, 0x63)
		colAccentHover = argb(0xFF, 0x5A, 0xE6, 0xCD)
		colAccentPress = argb(0xFF, 0x2C, 0xB8, 0xA0)
		colOnAccent = argb(0xFF, 0x0F, 0x11, 0x15)
		colKnob = argb(0xFF, 0xF8, 0xFA, 0xFC)
		colSwitchOff = argb(0xFF, 0x33, 0x38, 0x46)
		colBtnBg = argb(0xFF, 0x22, 0x26, 0x30)
		colBtnHover = argb(0xFF, 0x2D, 0x33, 0x40)
		colDanger = argb(0xFF, 0xEF, 0x44, 0x44)
		colWarn = argb(0xFF, 0xF5, 0x9E, 0x0B)
		return
	}
	colBg = argb(0xFF, 0xF4, 0xF5, 0xF7)
	colBgSoft = argb(0xFF, 0xF7, 0xF8, 0xFA)
	colCard = argb(0xFF, 0xFF, 0xFF, 0xFF)
	colCardAlt = argb(0xFF, 0xF1, 0xF3, 0xF6)
	colBorder = argb(0xFF, 0xDD, 0xE1, 0xE7)
	colBorderHi = argb(0xFF, 0xC7, 0xCD, 0xD6)
	colText = argb(0xFF, 0x16, 0x18, 0x1D)
	colMuted = argb(0xFF, 0x5B, 0x64, 0x72)
	colFaint = argb(0xFF, 0x7B, 0x84, 0x92)
	colAccent = argb(0xFF, 0x0F, 0x7A, 0x63)
	colAccentDim = argb(0xFF, 0x0C, 0x66, 0x52)
	colAccentHover = argb(0xFF, 0x12, 0x8F, 0x74)
	colAccentPress = argb(0xFF, 0x0A, 0x56, 0x45)
	colOnAccent = argb(0xFF, 0xFF, 0xFF, 0xFF)
	colKnob = argb(0xFF, 0xFF, 0xFF, 0xFF)
	colSwitchOff = argb(0xFF, 0xD3, 0xD8, 0xE0)
	colBtnBg = argb(0xFF, 0xFF, 0xFF, 0xFF)
	colBtnHover = argb(0xFF, 0xEE, 0xF1, 0xF5)
	colDanger = argb(0xFF, 0xDC, 0x26, 0x26)
	colWarn = argb(0xFF, 0xB4, 0x53, 0x09)
}

// systemDark reports whether Windows is set to the dark app mode.
func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return true
	}
	return v == 0
}

var gDpi int32 = 96

// dp scales a logical (96 DPI) pixel value to the current window DPI.
func dp(v int32) int32 {
	return int32(int64(v) * int64(gDpi) / 96)
}

func colorRef(c uint32) uintptr {
	r := (c >> 16) & 0xFF
	g := (c >> 8) & 0xFF
	b := c & 0xFF
	return uintptr(b<<16 | g<<8 | r)
}

var (
	fontTitle    uintptr
	fontSubtitle uintptr
	fontSection  uintptr
	fontBody     uintptr
	fontSmall    uintptr
	fontMono     uintptr
	fontButton   uintptr
)

func makeFont(px int32, weight int32, face string) uintptr {
	h, _, _ := pCreateFont.Call(
		uintptr(-px), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16ptr(face))),
	)
	return h
}

func rebuildFonts(dpi int32) {
	gDpi = dpi
	for _, f := range []*uintptr{&fontTitle, &fontSubtitle, &fontSection, &fontBody, &fontSmall, &fontMono, &fontButton} {
		if *f != 0 {
			pDeleteObject.Call(*f)
			*f = 0
		}
	}
	fontTitle = makeFont(dp(21), 600, "Segoe UI")
	fontSubtitle = makeFont(dp(12), 400, "Segoe UI")
	fontSection = makeFont(dp(11), 700, "Segoe UI")
	fontBody = makeFont(dp(14), 400, "Segoe UI")
	fontSmall = makeFont(dp(12), 400, "Segoe UI")
	fontMono = makeFont(dp(11), 400, "Consolas")
	fontButton = makeFont(dp(13), 600, "Segoe UI")
}

func destroyFonts() {
	for _, f := range []*uintptr{&fontTitle, &fontSubtitle, &fontSection, &fontBody, &fontSmall, &fontMono, &fontButton} {
		if *f != 0 {
			pDeleteObject.Call(*f)
			*f = 0
		}
	}
}

func utf16z(s string) []uint16 {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return []uint16{0}
	}
	return u
}

func drawText(dc uintptr, s string, r rect, font uintptr, color uint32, flags uint32) int32 {
	if s == "" || dc == 0 {
		return 0
	}
	u := utf16z(s)
	pSetBkMode.Call(dc, 1) // TRANSPARENT
	pSetTextColor.Call(dc, colorRef(color))
	pSelectObject.Call(dc, font)
	ret, _, _ := pDrawText.Call(dc,
		uintptr(unsafe.Pointer(&u[0])),
		uintptr(len(u)-1),
		uintptr(unsafe.Pointer(&r)),
		uintptr(flags))
	return int32(ret)
}

func textSize(dc uintptr, s string, font uintptr) size {
	if s == "" || dc == 0 {
		return size{}
	}
	u := utf16z(s)
	pSelectObject.Call(dc, font)
	var sz size
	pGetTextExtent.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
	return sz
}

func textWidth(dc uintptr, s string, font uintptr) int32 {
	return textSize(dc, s, font).cx
}

func fillRectColor(dc uintptr, r rect, color uint32) {
	br, _, _ := pCreateSolidBrush.Call(colorRef(color))
	if br == 0 {
		return
	}
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), br)
	pDeleteObject.Call(br)
}

// drawLine strokes a single straight segment with a solid pen.
func drawLine(dc uintptr, x1, y1, x2, y2, width int32, color uint32) {
	if width < 1 {
		width = 1
	}
	pen, _, _ := pCreatePen.Call(0, uintptr(width), colorRef(color))
	if pen == 0 {
		return
	}
	old, _, _ := pSelectObject.Call(dc, pen)
	pMoveToEx.Call(dc, uintptr(x1), uintptr(y1), 0)
	pLineTo.Call(dc, uintptr(x2), uintptr(y2))
	pSelectObject.Call(dc, old)
	pDeleteObject.Call(pen)
}

func drawRectOutline(dc uintptr, r rect, width int32, color uint32) {
	drawLine(dc, r.left, r.top, r.right, r.top, width, color)
	drawLine(dc, r.right, r.top, r.right, r.bottom, width, color)
	drawLine(dc, r.right, r.bottom, r.left, r.bottom, width, color)
	drawLine(dc, r.left, r.bottom, r.left, r.top, width, color)
}

func inset(r rect, dx, dy int32) rect {
	return rect{r.left + dx, r.top + dy, r.right - dx, r.bottom - dy}
}

func (r rect) width() int32  { return r.right - r.left }
func (r rect) height() int32 { return r.bottom - r.top }

func (r rect) contains(x, y int32) bool {
	return x >= r.left && x < r.right && y >= r.top && y < r.bottom
}
