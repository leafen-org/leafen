//go:build windows

package main

import (
	"math"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// How the app window's title bar is drawn (service_window_windows_frame.go):
// on the page's ground, its words in the font Windows draws titles in — the
// caption font of the system's settings, Segoe UI with Malgun Gothic for
// Korean on most — black or white as the page is light or dark, grayer
// while the window is behind; the window's buttons as a title bar overlay
// draws them, their symbols in Segoe Fluent Icons (Segoe MDL2 Assets before
// Windows 11), a hover and a press laid over the ground and close red; the
// bar's own buttons with the same symbols — the way back to the start screen
// its nine dots (service_bar_icon.go) — a hover and a press as Windows 11's
// subtle buttons; a hairline under it all, over the page's top.

// The bar's own buttons' measures at 96 dpi.
const (
	barButtonHeight  = 24
	barButtonPadding = 8
	barButtonGap     = 6
	barButtonRound   = 4
	barEdgeMargin    = 6
	barSymbolSize    = 12
	barDotsSize      = 16
	barIconSize      = 16
	barIconInset     = 10
	barTitleGap      = 8
)

// The symbols (Segoe Fluent Icons, Segoe MDL2 Assets before Windows 11).
const (
	glyphMinimize = ''
	glyphMaximize = ''
	glyphRestore  = ''
	glyphClose    = ''
	glyphGlobe    = ''
)

// rgb is a color the app draws with.
type rgb struct{ r, g, b uint8 }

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

// barLook is what the bar is drawn in now.
type barLook struct {
	ground, line, text, symbol rgb
	// The color a hover and a press lay over the ground, and how strongly,
	// for the window's buttons and the bar's own.
	base                       rgb
	captionHover, captionPress int
	buttonHover, buttonPress   int
}

func (bar *titleBar) look() barLook {
	look := barLook{ground: bar.ground, base: black, captionHover: 0x1a, captionPress: 0x33, buttonHover: 0x0a, buttonPress: 0x06}
	ink := black
	if bar.dark {
		ink, look.base = white, white
		look.buttonHover, look.buttonPress = 0x0f, 0x0b
	}
	look.text = bar.ground.over(ink, 0xe4)
	if !bar.active {
		look.text = bar.ground.over(ink, 0x73)
	}
	look.symbol = look.text
	look.line = bar.ground.over(ink, 0x17)
	return look
}

var (
	barGDI                = windows.NewLazySystemDLL("gdi32.dll")
	procCreateCompatibleB = barGDI.NewProc("CreateCompatibleBitmap")
	procRoundRect         = barGDI.NewProc("RoundRect")
	procEllipse           = barGDI.NewProc("Ellipse")
	procSetDCBrushColor   = barGDI.NewProc("SetDCBrushColor")
	procDrawIconEx        = user32.NewProc("DrawIconEx")
	procLoadImage         = user32.NewProc("LoadImageW")
	procSystemParamsDpi   = user32.NewProc("SystemParametersInfoForDpi")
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
	line := *area
	line.Top = line.Bottom - lineWidth(hwnd)
	fillRect(memory, line, look.line)
	w32.SetBkMode(memory, w32.TRANSPARENT)
	bar.paintCaption(memory, look)
	if bar.words == nil {
		bar.paintPlain(memory, look)
	} else {
		bar.paintService(memory, look)
	}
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
		// A hover or a press leaves the line under it; close's red covers it.
		under := rect
		if hit != w32.HTCLOSE || (bar.captionPressed != hit && bar.captionHover != hit) {
			under.Bottom -= lineWidth(hwnd)
		}
		fillRect(hdc, under, fill)
		w32.SetTextColor(hdc, color.ref())
		text := windows.StringToUTF16(string(glyphs[index]))
		w32.DrawText(hdc, text, -1, &rect, w32.DT_CENTER|w32.DT_VCENTER|w32.DT_SINGLELINE|w32.DT_NOPREFIX)
	}
}

// paintPlain draws the start screen's bar: the app's icon and its name, as
// Windows draws a window's.
func (bar *titleBar) paintPlain(hdc w32.HDC, look barLook) {
	hwnd := bar.hwnd
	area := barRect(hwnd)
	size := scaled(hwnd, barIconSize)
	left := scaled(hwnd, barIconInset)
	if icon := appIcon(size); icon != 0 {
		top := (area.Bottom - size) / 2
		procDrawIconEx.Call(uintptr(hdc), uintptr(left), uintptr(top), uintptr(icon), uintptr(size), uintptr(size), 0, 0, 3 /* DI_NORMAL */)
	}
	text := w32.RECT{Left: left + size + scaled(hwnd, barTitleGap), Top: 0, Right: captionRect(hwnd).Left - scaled(hwnd, barEdgeMargin), Bottom: area.Bottom}
	drawBarText(hdc, hwnd, plainWindowTitle, text, look.text, w32.DT_LEFT)
}

// paintService draws a service's bar: the nine dots back to the start
// screen (service_bar_icon.go), its name in the middle and "웹으로 열기".
func (bar *titleBar) paintService(hdc w32.HDC, look barLook) {
	hwnd := bar.hwnd
	area := barRect(hwnd)
	places := bar.buttonPlaces()
	bar.paintSwitchService(hdc, look, places.services)
	bar.paintButton(hdc, look, places.onWeb, glyphGlobe, bar.words.OnWeb, partOnWeb)
	end := places.onWeb.Left
	// The name stands in the window's middle, or as near it as the buttons
	// leave room.
	gap := scaled(hwnd, barButtonGap)
	width := textWidth(hdc, hwnd, bar.words.Name)
	left := max(places.services.Right+gap, (area.Right-width)/2)
	right := min(end-gap, left+width)
	if right-left < width {
		left = max(places.services.Right+gap, right-width)
	}
	drawBarText(hdc, hwnd, bar.words.Name, w32.RECT{Left: left, Top: 0, Right: right, Bottom: area.Bottom}, look.text, w32.DT_CENTER)
}

// barPlaces are where the bar's own buttons stand.
type barPlaces struct {
	services, onWeb w32.RECT
}

// buttonPlaces are where the bar's buttons stand.
func (bar *titleBar) buttonPlaces() (places barPlaces) {
	hwnd := bar.hwnd
	area := barRect(hwnd)
	if area == nil || bar.words == nil {
		return
	}
	height := scaled(hwnd, barButtonHeight)
	top := (area.Bottom - height) / 2
	width := func(words string) int32 {
		hdc := w32.GetDC(hwnd)
		defer w32.ReleaseDC(hwnd, hdc)
		return scaled(hwnd, 2*barButtonPadding+barSymbolSize+barButtonGap) + textWidth(hdc, hwnd, words)
	}
	left := scaled(hwnd, barEdgeMargin)
	// The way back is its dots and its words, as "웹으로 열기" is its globe and
	// its words; its tip says what it does. Without words, its dots alone.
	places.services = w32.RECT{Left: left, Top: top, Right: left + width(bar.words.Start), Bottom: top + height}
	if bar.words.Start == "" {
		places.services.Right = left + scaled(hwnd, 2*barButtonPadding+barDotsSize)
	}
	right := captionRect(hwnd).Left - scaled(hwnd, barEdgeMargin)
	places.onWeb = w32.RECT{Left: right - width(bar.words.OnWeb), Top: top, Right: right, Bottom: top + height}
	return places
}

// paintButton draws one of the bar's own buttons: its symbol and words, on
// a rounded hover or press.
func (bar *titleBar) paintButton(hdc w32.HDC, look barLook, place w32.RECT, symbol rune, words string, part int) {
	hwnd := bar.hwnd
	bar.paintButtonGround(hdc, look, place, part)
	symbolBox := w32.RECT{Left: place.Left + scaled(hwnd, barButtonPadding), Top: place.Top, Bottom: place.Bottom}
	symbolBox.Right = symbolBox.Left + scaled(hwnd, barSymbolSize)
	font := symbolFont(scaled(hwnd, barSymbolSize))
	old := w32.SelectObject(hdc, w32.HGDIOBJ(font))
	w32.SetTextColor(hdc, look.text.ref())
	w32.DrawText(hdc, windows.StringToUTF16(string(symbol)), -1, &symbolBox, w32.DT_CENTER|w32.DT_VCENTER|w32.DT_SINGLELINE|w32.DT_NOPREFIX)
	w32.SelectObject(hdc, old)
	text := w32.RECT{Left: symbolBox.Right + scaled(hwnd, barButtonGap), Top: place.Top, Right: place.Right, Bottom: place.Bottom}
	drawBarText(hdc, hwnd, words, text, look.text, w32.DT_LEFT)
}

// paintSwitchService draws the way back to the start screen: its nine dots
// where the other buttons' symbols stand, the size of theirs, and its words,
// on a rounded hover or press — without words, its dots in the middle of its
// place.
func (bar *titleBar) paintSwitchService(hdc w32.HDC, look barLook, place w32.RECT) {
	hwnd := bar.hwnd
	bar.paintButtonGround(hdc, look, place, partServices)
	size := scaled(hwnd, barDotsSize)
	left := place.Left + (place.Right-place.Left-size)/2
	if bar.words.Start != "" {
		size = scaled(hwnd, barSymbolSize)
		left = place.Left + scaled(hwnd, barButtonPadding)
		text := w32.RECT{Left: left + size + scaled(hwnd, barButtonGap), Top: place.Top, Right: place.Right, Bottom: place.Bottom}
		drawBarText(hdc, hwnd, bar.words.Start, text, look.text, w32.DT_LEFT)
	}
	top := place.Top + (place.Bottom-place.Top-size)/2
	pen := w32.SelectObject(hdc, w32.GetStockObject(w32.NULL_PEN))
	brush := w32.SelectObject(hdc, w32.GetStockObject(w32.DC_BRUSH))
	defer w32.SelectObject(hdc, brush)
	defer w32.SelectObject(hdc, pen)
	procSetDCBrushColor.Call(uintptr(hdc), uintptr(look.text.ref()))
	// Whole pixels, the same step between every two dots: rounded one by one
	// they stood unevenly apart at 150%.
	first, _, width := switchServiceIcon.dot(float64(size), 0, 0)
	d := max(1, int32(math.Round(width)))
	step := int32(math.Round(switchServiceIcon.step * float64(size) / switchServiceIcon.box))
	start := int32(math.Round(first))
	for row := range int32(switchServiceIcon.across) {
		for column := range int32(switchServiceIcon.across) {
			x, y := left+start+column*step, top+start+row*step
			if d <= 5 {
				// A small dot is its square, as small launcher icons draw them:
				// GDI rounds one this small into a cross.
				w32.FillRect(hdc, &w32.RECT{Left: x, Top: y, Right: x + d, Bottom: y + d}, w32.HBRUSH(w32.GetStockObject(w32.DC_BRUSH)))
				continue
			}
			// Drawn without a pen, an ellipse fills one pixel short of its right and bottom edges.
			procEllipse.Call(uintptr(hdc), uintptr(x), uintptr(y), uintptr(x+d+1), uintptr(y+d+1))
		}
	}
}

// paintButtonGround lays a rounded hover or press under one of the bar's
// own buttons.
func (bar *titleBar) paintButtonGround(hdc w32.HDC, look barLook, place w32.RECT, part int) {
	hwnd := bar.hwnd
	alpha := 0
	switch {
	case bar.pressed == part:
		alpha = look.buttonPress
	case bar.hover == part && bar.pressed == partNone:
		alpha = look.buttonHover
	}
	if alpha > 0 {
		fill := look.ground.over(look.base, alpha)
		pen := w32.SelectObject(hdc, w32.GetStockObject(w32.NULL_PEN))
		brush := w32.SelectObject(hdc, w32.GetStockObject(w32.DC_BRUSH))
		procSetDCBrushColor.Call(uintptr(hdc), uintptr(fill.ref()))
		round := 2 * scaled(hwnd, barButtonRound)
		procRoundRect.Call(uintptr(hdc), uintptr(place.Left), uintptr(place.Top), uintptr(place.Right+1), uintptr(place.Bottom+1), uintptr(round), uintptr(round))
		w32.SelectObject(hdc, brush)
		w32.SelectObject(hdc, pen)
	}
}

// lineWidth is how thick the line under the bar is.
func lineWidth(hwnd w32.HWND) int32 { return max(1, scaled(hwnd, 1)) }

func fillRect(hdc w32.HDC, rect w32.RECT, color rgb) {
	brush := w32.CreateSolidBrush(color.ref())
	w32.FillRect(hdc, &rect, brush)
	w32.DeleteObject(w32.HGDIOBJ(brush))
}

// drawBarText draws words in the title font, in one line cut short with an
// ellipsis where they don't fit.
func drawBarText(hdc w32.HDC, hwnd w32.HWND, words string, place w32.RECT, color rgb, align uint32) {
	if place.Right <= place.Left {
		return
	}
	old := w32.SelectObject(hdc, w32.HGDIOBJ(titleFont(hwnd)))
	defer w32.SelectObject(hdc, old)
	w32.SetTextColor(hdc, color.ref())
	w32.DrawText(hdc, windows.StringToUTF16(words), -1, &place, align|w32.DT_VCENTER|w32.DT_SINGLELINE|w32.DT_NOPREFIX|w32.DT_END_ELLIPSIS)
}

// textWidth is how wide words are in the title font.
func textWidth(hdc w32.HDC, hwnd w32.HWND, words string) int32 {
	old := w32.SelectObject(hdc, w32.HGDIOBJ(titleFont(hwnd)))
	defer w32.SelectObject(hdc, old)
	rect := w32.RECT{}
	w32.DrawText(hdc, windows.StringToUTF16(words), -1, &rect, w32.DT_CALCRECT|w32.DT_SINGLELINE|w32.DT_NOPREFIX)
	return rect.Right - rect.Left
}

var (
	titleFonts  = map[uint32]w32.HFONT{}
	symbolFonts = map[int32]w32.HFONT{}
	appIcons    = map[int32]w32.HICON{}
)

// nonClientMetrics is NONCLIENTMETRICSW, the system's title and menu fonts.
type nonClientMetrics struct {
	size                                                         uint32
	borderWidth, scrollWidth, scrollHeight, captionWidth, height int32
	captionFont                                                  w32.LOGFONT
	smallCaptionWidth, smallCaptionHeight                        int32
	smallCaptionFont                                             w32.LOGFONT
	menuWidth, menuHeight                                        int32
	menuFont, statusFont, messageFont                            w32.LOGFONT
	paddedBorderWidth                                            int32
}

// titleFont is the font Windows draws titles in, at the window's scale.
func titleFont(hwnd w32.HWND) w32.HFONT {
	dpi := uint32(w32.GetDpiForWindow(hwnd))
	if font, ok := titleFonts[dpi]; ok {
		return font
	}
	metrics := nonClientMetrics{}
	metrics.size = uint32(unsafe.Sizeof(metrics))
	logFont := w32.LOGFONT{Height: -scaled(hwnd, 12), Weight: 400, Quality: w32.CLEARTYPE_QUALITY}
	copy(logFont.FaceName[:len(logFont.FaceName)-1], windows.StringToUTF16("Segoe UI"))
	if done, _, _ := procSystemParamsDpi.Call(0x29 /* SPI_GETNONCLIENTMETRICS */, uintptr(metrics.size), uintptr(unsafe.Pointer(&metrics)), 0, uintptr(dpi)); done != 0 {
		logFont = metrics.captionFont
		logFont.Weight = 400
	}
	font := w32.CreateFontIndirect(&logFont)
	titleFonts[dpi] = font
	return font
}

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

// forgetBarFonts lets the fonts go as the system's settings change: the
// next drawing makes them anew.
func forgetBarFonts() {
	for dpi, font := range titleFonts {
		w32.DeleteObject(w32.HGDIOBJ(font))
		delete(titleFonts, dpi)
	}
}

// appIcon is the app's icon at a size, from the program's own (its
// resource 3, as Wails sets the window's), its best picture for that size.
func appIcon(size int32) w32.HICON {
	if icon, ok := appIcons[size]; ok {
		return icon
	}
	icon, _, _ := procLoadImage.Call(uintptr(w32.GetModuleHandle("")), 3, 1 /* IMAGE_ICON */, uintptr(size), uintptr(size), 0)
	appIcons[size] = w32.HICON(icon)
	return w32.HICON(icon)
}
