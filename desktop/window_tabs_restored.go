//go:build (darwin && !ios) || windows

package main

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/app"
)

// After a restore the app's own server holds an earlier history: a tab kept
// on a page the restore took away opens home, where the workspace's start
// page opens what is still there, rather than on a page not found
// (2026-11-21: the window came back on "페이지 찾지 못함"). The tabs whose
// page isn't up — brought back from the last time, or put away — take home
// as their place now; a tab whose page is up learns of the restore itself
// and opens afresh where it can (web/src/lib/restoredPlace.ts). Tabs on
// another server keep theirs. It looks once the app's own server answers
// with data restored as it started — again after "지금 다시 시작", or at the
// app's start after a restore that waited for it.
func forgetGoneTabPages(product core.App) { forgetGoneTabs(product, false) }

// openGoneTabPagesHome takes the tabs whose page is up too, after a standby
// in the app took over: no window asked for it, as one asks to finish a
// restore, and the primary's data in place of the app's, its accounts with
// it, has none of the pages the app showed — the window stood on "페이지
// 찾지 못함" (the Windows VM, 2026-12-06). Such a tab's page is made afresh
// at home, as the app's start makes it: sent elsewhere, the page asked to
// be left first, as a page with typing under way does.
func openGoneTabPagesHome(product core.App) { forgetGoneTabs(product, true) }

// A data folder made new as the server started — emptied, or none in its
// place — holds none of the pages the tabs kept beside it showed: those
// open home, the window's shown ones too, where the new data's first setup
// opens (the Windows VM, 2026-12-06: the app started on an emptied data
// folder stood on "페이지 찾지 못함", its last tab, with no way to the setup).
func forgetGoneTabs(product core.App, shown bool) {
	made := app.DataNewAtStart(product)
	if !made && !app.DataRestoredAtStart(product) {
		return
	}
	shown = shown || made
	type asked struct {
		tab  *appTab
		page string
	}
	var tabs []asked
	application.InvokeSync(func() {
		for _, tab := range desktopTabs.allTabs() {
			if page := pageOfPath(tab.path); page != "" && (shown || tab.window == nil) && ownServerTab(tab) {
				tabs = append(tabs, asked{tab: tab, page: page})
			}
		}
	})
	if len(tabs) == 0 {
		return
	}
	ids := make([]string, 0, len(tabs))
	for _, each := range tabs {
		ids = append(ids, each.page)
	}
	gone, err := app.PagesGone(product, ids)
	if err != nil || len(gone) == 0 {
		return
	}
	onMain(func() {
		t := desktopTabs
		for _, each := range tabs {
			if !gone[each.page] || pageOfPath(each.tab.path) != each.page || (!shown && each.tab.window != nil) {
				continue
			}
			each.tab.path, each.tab.title, each.tab.icon, each.tab.said = "/", "", "", tabSaid{}
			if frame := each.tab.host; each.tab.window != nil && frame != nil {
				t.dropTabWindow(each.tab)
				if frame.active == each.tab {
					t.selectTab(frame, each.tab)
				}
			}
		}
		for _, frame := range t.frames {
			t.drawStrip(frame)
		}
		t.keep()
	})
}

// forgetGoneTabPagesWhenUp looks once the app's own server first answers.
func forgetGoneTabPagesWhenUp(local *localServer) {
	ready, _, _, _ := local.current()
	<-ready
	local.mu.RLock()
	err, product := local.err, local.product
	local.mu.RUnlock()
	if err == nil && product != nil {
		forgetGoneTabPages(product)
	}
}

// ownServerTab is a tab on the app's own server: one that kept no sign-in,
// as a new tab's, or the own server's ("local", web/src/lib/profileRegistry.ts).
func ownServerTab(tab *appTab) bool {
	if tab.signIn == "" {
		return true
	}
	signIn := struct {
		Profile string `json:"profile"`
	}{}
	return json.Unmarshal([]byte(tab.signIn), &signIn) == nil && signIn.Profile == "local"
}
