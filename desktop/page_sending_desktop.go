//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A page of the app that holds changes this device hasn't sent yet — the
// window's own, kept from before or left by a page that went — says so while
// it holds them (web/src/lib/pageSending.ts), and the Mac app keeps its pages
// going at a shown page's pace though no window shows them, until none holds
// any (page_sending_darwin.go). A Mac app hidden or behind other apps'
// windows had WebKit slow its pages so that the 30,000 lines a tab closed
// while the server was away left reached it minutes after it answered
// again, where the app in front sent them in about half a minute
// (2026-12-07): WebKit lets a page no window shows wake at most once a
// second, lets its process nap and gives it the background role, which on a
// busy computer leaves it almost no time.

// PageSending is what a page of the app tells it of what it holds to send.
type PageSending struct{}

// Hold says whether the asking page holds changes to send: while any page
// does, the app keeps its pages going though no window shows them.
func (*PageSending) Hold(ctx context.Context, sending bool) {
	if window, _ := ctx.Value(application.WindowKey).(*application.WebviewWindow); window != nil {
		holdPageSending(window, sending)
	}
}
