//go:build windows

package main

import (
	"math"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// The tab bar's line runs on under the window's buttons (paintCaption), so
// it goes and comes there too as the strip's tab bar goes away while one
// writes in the shown page (window_tabs_typing.go), as Notion 7.44.1's goes
// under its title bar overlay (its Windows app, measured by pictures
// 2026-12-04): over 0.7s on the strip's "ease", the line drawn again each
// frame meanwhile — the line alone, the buttons' marks never half drawn
// between — and turning back midway from where it is.

const captionFadeTime = 700 * time.Millisecond

// captionFade is the line under a frame's buttons going or coming: from one
// share of it shown to another, from a time on, over a time.
type captionFade struct {
	from, to float64
	since    time.Time
	took     time.Duration
	ticking  bool
}

var captionFades = map[w32.HWND]*captionFade{}

// fadeCaptionLine has the line under the frame's buttons go (typing) or
// come back.
func fadeCaptionLine(window *application.WebviewWindow, typing bool) {
	hwnd := hwndOf(window)
	if hwnd == 0 || frameChromes[hwnd] == nil {
		return
	}
	to := 1.0
	if typing {
		to = 0
	}
	fade := captionFades[hwnd]
	if fade == nil {
		if !typing {
			return
		}
		fade = &captionFade{from: 1, to: 1}
		captionFades[hwnd] = fade
	}
	if fade.to == to {
		return
	}
	now := time.Now()
	from := fade.shown(now)
	fade.from, fade.to, fade.since = from, to, now
	fade.took = time.Duration(float64(captionFadeTime) * math.Abs(to-from))
	if !fade.ticking {
		fade.ticking = true
		tickCaption(hwnd, fade)
	}
}

// tickCaption draws the line under the frame's buttons again till the fade
// is done, or the frame is gone (forgetCaptionFade): a tick 16ms on can
// come to a window Ctrl+Shift+W closed meanwhile.
func tickCaption(hwnd w32.HWND, fade *captionFade) {
	if frameChromes[hwnd] == nil {
		delete(captionFades, hwnd)
		return
	}
	area := captionRect(hwnd)
	if area == nil {
		delete(captionFades, hwnd)
		return
	}
	line := *area
	line.Top = line.Bottom - 1
	w32.InvalidateRect(hwnd, &line, false)
	if time.Since(fade.since) >= fade.took {
		fade.ticking = false
		if fade.to == 1 {
			delete(captionFades, hwnd)
		}
		return
	}
	time.AfterFunc(16*time.Millisecond, func() {
		onMain(func() {
			if captionFades[hwnd] == fade {
				tickCaption(hwnd, fade)
			}
		})
	})
}

// forgetCaptionFade drops a gone frame's fade, so no tick of it comes again.
func forgetCaptionFade(hwnd w32.HWND) {
	delete(captionFades, hwnd)
}

// shown is how much of the line shows at a time.
func (fade *captionFade) shown(at time.Time) float64 {
	if fade.took <= 0 {
		return fade.to
	}
	part := float64(at.Sub(fade.since)) / float64(fade.took)
	if part >= 1 {
		return fade.to
	}
	return fade.from + (fade.to-fade.from)*cssEase(part)
}

// fadedCaptionLine is the line's color over the bar as much of it shows.
func fadedCaptionLine(hwnd w32.HWND, bar, border rgb) rgb {
	fade := captionFades[hwnd]
	if fade == nil {
		return border
	}
	return bar.over(border, int(math.Round(255*fade.shown(time.Now()))))
}

// cssEase is CSS's "ease", cubic-bezier(0.25, 0.1, 0.25, 1), at a share of
// its time.
func cssEase(x float64) float64 {
	curve := func(t, p1, p2 float64) float64 {
		u := 1 - t
		return 3*u*u*t*p1 + 3*u*t*t*p2 + t*t*t
	}
	low, high := 0.0, 1.0
	for range 30 {
		middle := (low + high) / 2
		if curve(middle, 0.25, 0.25) < x {
			low = middle
		} else {
			high = middle
		}
	}
	return curve((low+high)/2, 0.1, 1)
}
