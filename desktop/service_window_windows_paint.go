//go:build windows

package main

import (
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// How the app window's own part of its title bar is drawn
// (service_window_windows_frame.go): its three buttons as a title bar
// overlay draws them, on the ground of the row of tabs beside them, their
// symbols in Segoe Fluent Icons (Segoe MDL2 Assets before Windows 11), black
// or white as the row is light or dark, grayer while the window is behind, a
// hover and a press laid over the ground and close red.

// The symbols (Segoe Fluent Icons, Segoe MDL2 Assets before Windows 11).
const (
	glyphMinimize = ''
	glyphMaximize = ''
	glyphRestore  = ''
	glyphClose    = ''
)

func (color rgb) ref() w32.COLORREF {
	return w32.COLORREF(uint32(color.r) | uint32(color.g)<<8 | uint32(color.b)<<16)
}

// over is the color with another laid over it at an alpha of 255.
func (color rgb) over(top rgb, alpha int) rgb {
	mix := func(under, over uint8) uint8 { return uint8((int(under)*(255-alpha) + int(over)*alpha + 127) / 255) }
	return rgb{mix(color.r, top.r), mix(color.g, top.g), mix(color.b, top.b)}
}

var (
	black = rgb{0, 0, 0}
	white = rgb{0xff, 0xff, 0xff}
)

// rgb is a color the app draws with.
type rgb struct{ r, g, b uint8 }

// rowGround is the ground of the row of tabs, as its page draws it
// (web/src/components/windowTabs/TabStrip.module.css, --strip-ground).
func rowGround(dark bool) rgb {
	if dark {
		return rgb{0x42, 0x41, 0x3e}
	}
	return rgb{0xcd, 0xcc, 0xc3}
}

// barLook is what the bar is drawn in now.
type barLook struct {
	ground, symbol rgb
	// The color a hover and a press lay over the ground, and how strongly.
	base                       rgb
	captionHover, captionPress int
}

func (bar *titleBar) look() barLook {
	look := barLook{ground: rowGround(bar.dark), base: black, captionHover: 0x1a, captionPress: 0x33}
	if bar.dark {
		look.base = white
	}
	look.symbol = look.ground.over(look.base, 0xe4)
	if !bar.active {
		look.symbol = look.ground.over(look.base, 0x73)
	}
	return look
}

var (
	barGDI                = windows.NewLazySystemDLL("gdi32.dll")
	procCreateCompatibleB = barGDI.NewProc("CreateCompatibleBitmap")
)

// paint draws the bar where it needs drawing, at once from a picture of it
// so that a hover never flickers.
func (bar *titleBar) paint() {
	hwnd := bar.hwnd
	var paint w32.PAINTSTRUCT
	hdc := w32.BeginPaint(hwnd, &paint)
	defer w32.EndPaint(hwnd, &paint)
	area := barRect(hwnd)
	if area == nil || area.Bottom <= 0 || area.Right <= 0 {
		return
	}
	width, height := int(area.Right), int(area.Bottom)
	memory := w32.CreateCompatibleDC(hdc)
	defer w32.DeleteDC(memory)
	bitmap, _, _ := procCreateCompatibleB.Call(uintptr(hdc), uintptr(width), uintptr(height))
	if bitmap == 0 {
		return
	}
	defer w32.DeleteObject(w32.HGDIOBJ(bitmap))
	old := w32.SelectObject(memory, w32.HGDIOBJ(bitmap))
	defer w32.SelectObject(memory, old)
	look := bar.look()
	fillRect(memory, *area, look.ground)
	w32.SetBkMode(memory, w32.TRANSPARENT)
	bar.paintCaption(memory, look)
	w32.BitBlt(hdc, 0, 0, width, height, memory, 0, 0, w32.SRCCOPY)
}

// paintCaption draws the window's three buttons.
func (bar *titleBar) paintCaption(hdc w32.HDC, look barLook) {
	hwnd := bar.hwnd
	glyphs := [3]rune{glyphMinimize, glyphMaximize, glyphClose}
	if w32.IsZoomed(hwnd) {
		glyphs[1] = glyphRestore
	}
	font := symbolFont(scaled(hwnd, 10))
	old := w32.SelectObject(hdc, w32.HGDIOBJ(font))
	defer w32.SelectObject(hdc, old)
	for index, rect := range buttonRects(hwnd) {
		hit := buttonHits[index]
		fill, color := look.ground, look.symbol
		switch {
		case hit == w32.HTCLOSE && bar.captionPressed == hit:
			fill, color = look.ground.over(rgb{0xe8, 0x11, 0x23}, 0x98), white
		case hit == w32.HTCLOSE && bar.captionHover == hit:
			fill, color = rgb{0xe8, 0x11, 0x23}, white
		case bar.captionPressed == hit:
			fill = look.ground.over(look.base, look.captionPress)
		case bar.captionHover == hit:
			fill = look.ground.over(look.base, look.captionHover)
		}
		fillRect(hdc, rect, fill)
		w32.SetTextColor(hdc, color.ref())
		text := windows.StringToUTF16(string(glyphs[index]))
		w32.DrawText(hdc, text, -1, &rect, w32.DT_CENTER|w32.DT_VCENTER|w32.DT_SINGLELINE|w32.DT_NOPREFIX)
	}
}

func fillRect(hdc w32.HDC, rect w32.RECT, color rgb) {
	brush := w32.CreateSolidBrush(color.ref())
	w32.FillRect(hdc, &rect, brush)
	w32.DeleteObject(w32.HGDIOBJ(brush))
}

var symbolFonts = map[int32]w32.HFONT{}

// symbolFont is the symbols' font at a pixel size, smoothed in grays as a
// title bar's symbols are.
func symbolFont(size int32) w32.HFONT {
	if font, ok := symbolFonts[size]; ok {
		return font
	}
	face := "Segoe Fluent Icons"
	if windows.RtlGetVersion().BuildNumber < 22000 {
		face = "Segoe MDL2 Assets"
	}
	logFont := w32.LOGFONT{Height: -size, Weight: 400, CharSet: 1, Quality: w32.ANTIALIASED_QUALITY}
	copy(logFont.FaceName[:len(logFont.FaceName)-1], windows.StringToUTF16(face))
	font := w32.CreateFontIndirect(&logFont)
	symbolFonts[size] = font
	return font
}
