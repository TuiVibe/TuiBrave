package main

// Minimal GDI+ wrapper for anti-aliased rounded surfaces.
//
// Only the integer flat-API entry points are used: the REAL variants take their
// arguments in XMM registers on amd64, which syscall.SyscallN cannot set. A
// rounded rectangle is therefore built from integer rectangles and ellipses in
// one winding-mode path, and borders are drawn as an outer fill plus an inset
// fill. Text stays on GDI (ClearType via DrawTextW).

import "unsafe"

type gdiplusStartupInput struct {
	version                  uint32
	debugEventCallback       uintptr
	suppressBackgroundThread int32
	suppressExternalCodecs   int32
}

var gdiplusToken uintptr

const (
	smoothingAntiAlias   = 4
	fillModeWinding      = 1
	pixelFormat32bppARGB = 0x0026200A
)

func initGDIPlus() bool {
	in := gdiplusStartupInput{version: 1}
	var out uintptr
	status, _, _ := pGdiplusStartup.Call(
		uintptr(unsafe.Pointer(&gdiplusToken)),
		uintptr(unsafe.Pointer(&in)),
		uintptr(unsafe.Pointer(&out)),
	)
	return status == 0
}

func shutdownGDIPlus() {
	if gdiplusToken != 0 {
		pGdiplusShutdown.Call(gdiplusToken)
		gdiplusToken = 0
	}
}

func argb(a, r, g, b byte) uint32 {
	return uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

type gfx struct {
	h uintptr
}

func newGfx(hdc uintptr) *gfx {
	var h uintptr
	if status, _, _ := pGdipCreateFromHDC.Call(hdc, uintptr(unsafe.Pointer(&h))); status != 0 || h == 0 {
		return nil
	}
	pGdipSetSmoothingMode.Call(h, smoothingAntiAlias)
	return &gfx{h: h}
}

func (g *gfx) destroy() {
	if g != nil && g.h != 0 {
		pGdipDeleteGraphics.Call(g.h)
		g.h = 0
	}
}

func (g *gfx) brush(color uint32) uintptr {
	var b uintptr
	pGdipCreateSolidFill.Call(uintptr(color), uintptr(unsafe.Pointer(&b)))
	return b
}

// roundPath builds a rounded rectangle out of two rectangles and four corner
// ellipses. Winding fill merges the overlapping sub-paths into one shape.
func (g *gfx) roundPath(x, y, w, h, r int32) uintptr {
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	if r < 0 {
		r = 0
	}
	var p uintptr
	if status, _, _ := pGdipCreatePath.Call(fillModeWinding, uintptr(unsafe.Pointer(&p))); status != 0 || p == 0 {
		return 0
	}
	if r == 0 {
		pGdipAddPathRectI.Call(p, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
		return p
	}
	d := r * 2
	pGdipAddPathRectI.Call(p, uintptr(x), uintptr(y+r), uintptr(w), uintptr(h-d))
	pGdipAddPathRectI.Call(p, uintptr(x+r), uintptr(y), uintptr(w-d), uintptr(h))
	pGdipAddPathEllipseI.Call(p, uintptr(x), uintptr(y), uintptr(d), uintptr(d))
	pGdipAddPathEllipseI.Call(p, uintptr(x+w-d), uintptr(y), uintptr(d), uintptr(d))
	pGdipAddPathEllipseI.Call(p, uintptr(x), uintptr(y+h-d), uintptr(d), uintptr(d))
	pGdipAddPathEllipseI.Call(p, uintptr(x+w-d), uintptr(y+h-d), uintptr(d), uintptr(d))
	return p
}

func (g *gfx) fillRect(x, y, w, h int32, color uint32) {
	if g == nil || g.h == 0 || w <= 0 || h <= 0 {
		return
	}
	b := g.brush(color)
	if b == 0 {
		return
	}
	pGdipFillRectangleI.Call(g.h, b, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
	pGdipDeleteBrush.Call(b)
}

func (g *gfx) fillRound(x, y, w, h, r int32, color uint32) {
	if g == nil || g.h == 0 || w <= 0 || h <= 0 {
		return
	}
	p := g.roundPath(x, y, w, h, r)
	if p == 0 {
		return
	}
	b := g.brush(color)
	if b != 0 {
		pGdipFillPath.Call(g.h, b, p)
		pGdipDeleteBrush.Call(b)
	}
	pGdipDeletePath.Call(p)
}

// fillRoundBorder paints a rounded surface with a 1px border.
func (g *gfx) fillRoundBorder(x, y, w, h, r int32, fill, border uint32) {
	g.fillRound(x, y, w, h, r, border)
	if w > 2 && h > 2 {
		g.fillRound(x+1, y+1, w-2, h-2, r-1, fill)
	}
}

func (g *gfx) fillCircle(cx, cy, r int32, color uint32) {
	if g == nil || g.h == 0 || r <= 0 {
		return
	}
	b := g.brush(color)
	if b == 0 {
		return
	}
	d := r * 2
	pGdipFillEllipseI.Call(g.h, b, uintptr(cx-r), uintptr(cy-r), uintptr(d), uintptr(d))
	pGdipDeleteBrush.Call(b)
}

// drawImage blits a BGRA buffer (stride = width*4) scaled into a rounded rect.
func (g *gfx) drawImage(pixels []byte, srcW, srcH, x, y, w, h, radius int32) {
	if g == nil || g.h == 0 || len(pixels) == 0 || srcW <= 0 || srcH <= 0 {
		return
	}
	var bmp uintptr
	status, _, _ := pGdipCreateBitmapScan.Call(
		uintptr(srcW), uintptr(srcH), uintptr(srcW*4),
		pixelFormat32bppARGB, uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&bmp)))
	if status != 0 || bmp == 0 {
		return
	}
	p := g.roundPath(x, y, w, h, radius)
	if p != 0 {
		pGdipSetClipPath.Call(g.h, p, 0) // CombineModeReplace
	}
	pGdipDrawImageRectI.Call(g.h, bmp, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
	if p != 0 {
		pGdipResetClip.Call(g.h)
		pGdipDeletePath.Call(p)
	}
	pGdipDisposeImage.Call(bmp)
}
