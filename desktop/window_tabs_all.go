//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The small window of every open tab, which the row's button opens under
// itself: the row's page is only as tall as the row, so what reaches over
// the tabs' pages is a window of its own (web/src/components/windowTabs/
// AllTabsWindow.tsx). It is made the first time it is asked for, kept, and
// goes away as it loses the keys, as Esc is pressed or as a tab is chosen.
// How it comes up under the button and goes is the system's
// (showAllTabsWindow, hideAllTabsWindow).

const (
	allTabsName   = "all-tabs"
	allTabsWidth  = 320
	allTabsHeight = 480
	// allTabsEvent opens it anew with the tabs, as the row wrote them.
	allTabsEvent = "leafen:tabs-all"
)

// allTabsWindow is the window; the main thread's.
var allTabsWindow struct {
	window *application.WebviewWindow
	// ready: its page hears; tabs is what it opens with once it does.
	ready bool
	tabs  string
	shown bool
}

func allTabsOptions() application.WebviewWindowOptions {
	options := appWindowOptions(tabRowPage + "?all")
	options.Name, options.Title = allTabsName, "Leafen"
	options.Width, options.Height = allTabsWidth, allTabsHeight
	options.MinWidth, options.MaxWidth, options.MinHeight = allTabsWidth, allTabsWidth, 0
	options.Frameless, options.Hidden, options.AlwaysOnTop, options.DisableResize = true, true, true, true
	options.Mac.WindowClass = application.MacWindowClassPanel
	options.Mac.PanelPreferences = application.MacPanelPreferences{FloatingPanel: true}
	options.Mac.CollectionBehavior = application.MacWindowCollectionBehaviorMoveToActiveSpace |
		application.MacWindowCollectionBehaviorFullScreenAuxiliary |
		application.MacWindowCollectionBehaviorIgnoresCycle |
		application.MacWindowCollectionBehaviorTransient
	options.Windows.HiddenOnTaskbar = true
	return options
}

// All opens the window of every tab under the row's button, or closes it.
func (*Tabs) All(ctx context.Context, all TabsAll) error {
	caller, _ := ctx.Value(application.WindowKey).(application.Window)
	window, err := tabsWindow(ctx)
	if err != nil && (caller == nil || caller.Name() != allTabsName) {
		return err
	}
	onMain(func() {
		if !all.Open || allTabsWindow.shown {
			hideAllTabs()
			return
		}
		if window != nil && len(all.Tabs) <= maxKeptTabs {
			showAllTabs(window, all)
		}
	})
	return nil
}

// AllReady says the window's page hears what it is told, each time it loads:
// the tabs it was opened with while it loaded come to it then.
func (*Tabs) AllReady(ctx context.Context) error {
	caller, _ := ctx.Value(application.WindowKey).(application.Window)
	if caller == nil || caller.Name() != allTabsName {
		return errors.New("only the window of every tab says it is ready")
	}
	onMain(func() {
		allTabsWindow.ready = true
		tellAllTabs()
	})
	return nil
}

// Picked has the row show the tab chosen in the window of every tab.
func (*Tabs) Picked(ctx context.Context, id string) error {
	caller, _ := ctx.Value(application.WindowKey).(application.Window)
	if caller == nil || caller.Name() != allTabsName {
		return errors.New("only the window of every tab chooses one")
	}
	onMain(hideAllTabs)
	tellRow(tabPickedEvent, id)
	return nil
}

func showAllTabs(window *application.WebviewWindow, all TabsAll) {
	if allTabsWindow.window == nil {
		made := application.Get().Window.NewWithOptions(allTabsOptions())
		allTabsWindow.window = made
		made.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
			onMain(func() {
				if !made.IsFocused() {
					hideAllTabs()
				}
			})
		})
	}
	allTabsWindow.tabs, allTabsWindow.shown = all.Tabs, true
	tellAllTabs()
	showAllTabsWindow(window, allTabsWindow.window, all.End, all.Foot)
}

// tellAllTabs gives the window's page the tabs it opens with.
func tellAllTabs() {
	if !allTabsWindow.ready || !allTabsWindow.shown || allTabsWindow.tabs == "" {
		return
	}
	said, err := json.Marshal(allTabsWindow.tabs)
	if err != nil {
		return
	}
	allTabsWindow.tabs = ""
	allTabsWindow.window.ExecJS(`window.dispatchEvent(new CustomEvent("` + allTabsEvent + `",{detail:` + string(said) + `}))`)
}

// hideAllTabs takes the window away: a tab chosen, Esc, its button pressed
// again, or the system closing it by itself; on the main thread.
func hideAllTabs() {
	if allTabsWindow.window == nil || !allTabsWindow.shown {
		return
	}
	allTabsWindow.shown = false
	hideAllTabsWindow(allTabsWindow.window)
}
