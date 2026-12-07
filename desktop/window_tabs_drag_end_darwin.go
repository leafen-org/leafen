//go:build darwin && !ios

package main

// whenLetGo: a Mac web view ends a strip's drag once it is let go or called
// off (window_tabs_drag_end_windows.go), there.
func (t *windowTabs) whenLetGo(_ *tabFrame, x, y int, _ bool, then func(x, y int)) { then(x, y) }
