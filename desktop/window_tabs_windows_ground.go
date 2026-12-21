//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The ground a web view shows where its page draws nothing: till the page
// draws, between one page and the next, and past the page's edge as the
// window grows. It is the one its page last painted, so no white or black
// comes between; a service may be dark where the person's pages are light.

// pageGrounds are the grounds the servers' pages painted last, by the
// service each is of: a new tab of one starts on it. The main thread's.
var pageGrounds = map[string]rgb{}

// ground is what the web view is on: the row's own; what its page painted,
// or the last of its service's did; else the person's screens' color.
func (view *tabView) ground() rgb {
	if view.id == tabRow {
		if bar := titleBarOf(view.window); bar != nil {
			return rowGround(bar.dark)
		}
	}
	if !view.opening.own {
		if view.painted != nil {
			return *view.painted
		}
		if last, ok := pageGrounds[serviceOfAddress(view.opening.address)]; ok {
			return last
		}
	}
	return windowGround(view.window)
}

// paintGround gives the web view its ground.
func (view *tabView) paintGround() {
	if view.controller == nil {
		return
	}
	ground := view.ground()
	if fuller := view.controller.comAs(&iidController2); fuller != nil {
		fuller.call(controllerPutBackground, uintptr(0xff|uint32(ground.r)<<8|uint32(ground.g)<<16|uint32(ground.b)<<24))
		fuller.release()
	}
}

// groundOfPage asks a page for the ground it paints: its color, another word
// for one of no single color, and for none the canvas it stands on
// (pageCanvas) marked so, or "" till it is whole.
const groundOfPage = `(() => {
  for (const part of [document.documentElement, document.body]) {
    const look = part && getComputedStyle(part);
    if (look && look.backgroundImage !== "none") return "picture";
    if (look && !/^(transparent|rgba\(.*, 0\))$/.test(look.backgroundColor)) return look.backgroundColor;
  }
  const canvas = (` + pageCanvas + `)();
  return canvas && "canvas rgb(" + canvas.split(",").join(", ") + ")";
})()`

// iidExecuteScriptCompletedHandler is WebView2.h's name for who hears a script's value.
var iidExecuteScriptCompletedHandler = windows.GUID{Data1: 0x49511172, Data2: 0xcc67, Data3: 0x4bca,
	Data4: [8]byte{0x99, 0x23, 0x13, 0x71, 0x12, 0xf4, 0xc4, 0xcc}}

// hearsGround has the web view's ground follow its page's, as the page is
// read and once it is whole. A page that paints none — a sign-in elsewhere, a
// plain file — has the canvas a browser gives it once it is whole, which its
// words are written for: white, or dark where its colors are dark ones. The
// app's own pages' is the person's, always.
func (view *tabView) hearsGround(fuller *comObject) {
	script, err := windows.UTF16PtrFromString(groundOfPage)
	if view.opening.own || err != nil {
		return
	}
	ask := func(*comObject) {
		page := view.entered
		hearing(&iidExecuteScriptCompletedHandler, func(_ uintptr, said *comObject) {
			if said != nil && page == view.entered && !view.gone {
				view.paints(windows.UTF16PtrToString((*uint16)(unsafe.Pointer(said))))
			}
		}, func(answer uintptr) uintptr {
			return view.webView.call(coreWebView2ExecuteScript, uintptr(unsafe.Pointer(script)), answer)
		})
	}
	hearEvent(fuller, coreWebView2AddDOMContentLoaded, &iidDOMContentLoadedHandler, ask)
	hearEvent(view.webView, coreWebView2AddNavigationCompleted, &iidNavigationCompletedHandler, ask)
}

// paints takes what the page answered groundOfPage, as JSON. A canvas is the
// page's alone: a new tab of its service doesn't start on it.
func (view *tabView) paints(said string) {
	var ground string
	if json.Unmarshal([]byte(said), &ground) != nil || ground == "" {
		return
	}
	color, canvas := strings.CutPrefix(ground, "canvas ")
	var painted rgb
	if _, err := fmt.Sscanf(color, "rgb(%d, %d, %d)", &painted.r, &painted.g, &painted.b); err != nil {
		return
	}
	if !canvas {
		pageGrounds[serviceOfAddress(view.address())] = painted
	}
	if view.painted == nil || *view.painted != painted {
		view.painted = &painted
		view.paintGround()
	}
}

// serviceOfAddress is the service an address is of: its server and the first
// part of its path.
func serviceOfAddress(address string) string {
	at, err := url.Parse(address)
	if err != nil {
		return address
	}
	service, _, _ := strings.Cut(strings.TrimPrefix(at.Path, "/"), "/")
	return at.Host + "/" + service
}
