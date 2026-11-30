package main

// App logo: the embedded 256x256 PNG is decoded once into a top-down BGRA
// buffer and blitted into the header with rounded clipping.

import (
	"bytes"
	_ "embed"
	"image"
	_ "image/png"
)

//go:embed logo.png
var logoPNG []byte

var (
	logoPixels []byte
	logoW      int32
	logoH      int32
)

func initLogo() {
	img, _, err := image.Decode(bytes.NewReader(logoPNG))
	if err != nil {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return
	}
	buf := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := (y*w + x) * 4
			buf[i] = byte(bl >> 8)
			buf[i+1] = byte(g >> 8)
			buf[i+2] = byte(r >> 8)
			buf[i+3] = 0xFF
		}
	}
	logoPixels = buf
	logoW, logoH = int32(w), int32(h)
}

func (a *app) drawLogo(dc uintptr, r rect) {
	if logoPixels == nil || logoW == 0 {
		return
	}
	g := newGfx(dc)
	if g == nil {
		return
	}
	g.drawImage(logoPixels, logoW, logoH, r.left, r.top, r.width(), r.height(), dp(12))
	g.destroy()
}

// loadAppIcon pulls the icon embedded by rsrc.syso out of the executable.
func loadAppIcon(inst uintptr, cx, cy int32) uintptr {
	if inst == 0 {
		return 0
	}
	h, _, _ := pLoadImage.Call(inst, 1, imageIcon, uintptr(cx), uintptr(cy), lrDefaultColor)
	return h
}
