//go:build windows || (linux && !android)

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The dot the tray's icon carries on Windows and Linux while the person has
// unread notifications (tray_windows.go, tray_linux.go setTaskbarIcon).

var (
	trayUnread atomic.Bool
	// trayGive gives the tray its icon again, once the tray is up.
	trayGive atomic.Pointer[func()]
	dotted   sync.Map
)

// showTrayUnread puts the dot on the tray's icon, or takes it off.
func showTrayUnread(unread bool) {
	if trayUnread.Swap(unread) == unread {
		return
	}
	if give := trayGive.Load(); give != nil {
		application.InvokeAsync(*give)
	}
}

// withUnreadDot is the icon with a red dot at its top right corner, drawn
// once for each icon.
func withUnreadDot(icon []byte) []byte {
	if kept, ok := dotted.Load(&icon[0]); ok {
		return kept.([]byte)
	}
	decoded, err := png.Decode(bytes.NewReader(icon))
	if err != nil {
		return icon
	}
	bounds := decoded.Bounds()
	canvas := image.NewRGBA(bounds)
	draw.Draw(canvas, bounds, decoded, bounds.Min, draw.Src)
	side := bounds.Dx()
	radius := float64(side) * 0.22
	centerX, centerY := float64(bounds.Max.X)-radius-0.5, float64(bounds.Min.Y)+radius+0.5
	red := color.RGBA{R: 0xeb, G: 0x57, B: 0x57, A: 0xff}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			dx, dy := float64(x)+0.5-centerX, float64(y)+0.5-centerY
			if dx*dx+dy*dy <= radius*radius {
				canvas.Set(x, y, red)
			}
		}
	}
	var out bytes.Buffer
	if png.Encode(&out, canvas) != nil {
		return icon
	}
	dotted.Store(&icon[0], out.Bytes())
	return out.Bytes()
}
