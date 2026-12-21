//go:build (darwin && !ios) || windows || (linux && !android)

package main

// The title bar's button back to the start screen, where the person
// switches to another service, is an icon alone — nine dots, three by three,
// as an app launcher is drawn — named "서비스 바꾸기" in its tip and to a
// screen reader (ServiceBarWords.Services). The Mac's bar and the Windows
// bar draw the one drawing here, each at its own scale: on a Mac a template
// image the system tints as it does the bar's other symbols
// (service_window_darwin.m), on Windows the bar's own painting
// (service_window_windows_paint.go).

// dotGrid is a grid of round dots in a square box, in the box's units: the
// first dot's center from the box's edge, the step from one center to the
// next and each dot's diameter.
type dotGrid struct {
	box, first, step, diameter float64
	across                     int
}

// switchServiceIcon is the button's icon: nine dots in a 16-unit box,
// 3 units wide, their centers 5 apart.
var switchServiceIcon = dotGrid{box: 16, first: 3, step: 5, diameter: 3, across: 3}

// dot is one dot's box — its left and top edges and its size — in a box of
// size at the grid's place (row, column).
func (grid dotGrid) dot(size float64, row, column int) (left, top, width float64) {
	scale := size / grid.box
	width = grid.diameter * scale
	left = (grid.first+float64(column)*grid.step)*scale - width/2
	top = (grid.first+float64(row)*grid.step)*scale - width/2
	return left, top, width
}
