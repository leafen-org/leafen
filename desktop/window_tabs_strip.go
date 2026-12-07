//go:build (darwin && !ios) || windows

package main

import (
	"encoding/json"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// stripSidebar is the sidebar of the page shown: whether it has one, open or
// folded and how wide, for the strip's part over it (Notion's tab bar takes
// the sidebar's width and has no sidebar button where there is no sidebar).
type stripSidebar struct {
	Shown    bool `json:"shown"`
	Expanded bool `json:"expanded"`
	Width    int  `json:"width"`
	// Inbox and New are the sidebar head's buttons the strip draws over it,
	// as Notion's tab bar with the switcher at the sidebar's foot: "" when the
	// page has none, else "on", "open" or "off" (and New "ask", a guest's).
	Inbox string `json:"inbox"`
	New   string `json:"new"`
}

// stripLook is the pages' colors for the strip — their sidebar, page, border,
// text and icon colors, and their menus' look (web/src/lib/desktopTabs.ts) —
// their direction and the tab menu's words in their language.
type stripLook struct {
	Colors map[string]string `json:"colors"`
	Words  map[string]string `json:"words,omitempty"`
	Dark   bool              `json:"dark"`
	RTL    bool              `json:"rtl"`
	// Groups are each group color's colors in the strip
	// (web/src/lib/tabGroupColors.ts).
	Groups map[string]map[string]string `json:"groups,omitempty"`
}

type stripTab struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Icon   string `json:"icon"`
	Pinned bool   `json:"pinned"`
	Active bool   `json:"active"`
	// Group is the id of its group, if one.
	Group string `json:"group,omitempty"`
}

// stripGroup is a group as the strip draws it (window_tabs_groups.go): its
// menu open draws its head pressed.
type stripGroup struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Icon      string `json:"icon"`
	Collapsed bool   `json:"collapsed"`
	Menu      bool   `json:"menu"`
}

// tabWords are the strip's own words in the window's language
// (shell_words.go; its menus' words are the page's, stripLook.Words), as
// the strip writes them: a value as {name}, a
// group head's line in each plural form the language has ("groupHead_one",
// "groupHead_few", …), which the strip picks by its count, and the language
// it picks by.
func tabWords() map[string]string {
	words := currentWords()
	said := map[string]string{"language": words.language}
	for key, text := range words.all() {
		name, ok := strings.CutPrefix(key, "tabs.")
		if !ok {
			continue
		}
		said[name] = strings.NewReplacer("{{title}}", "{title}", "{{name}}", "{name}", "{{count}}", "{count}").Replace(text)
	}
	// The keys of the app's menus its buttons' tips name (app_menu_keys.go).
	said["sidebarKey"], said["backKey"] = keysText(sidebarKeys), keysText(backKeys)
	said["forwardKey"], said["newTabKey"] = keysText(forwardKeys), keysText(newTabKeys)
	return said
}

// shownSidebar is the sidebar a frame's strip draws: its shown tab's, as its
// page last told, wherever it was told — a tab dragged into a new window
// keeps its sidebar's head on the strip — or, till that page tells, the
// window's.
func shownSidebar(frame *tabFrame) stripSidebar {
	if tab := frame.active; tab != nil && tab.sidebar != nil {
		return *tab.sidebar
	}
	return frame.sidebar
}

// drawStrip tells the frame's strip what to show.
func (t *windowTabs) drawStrip(frame *tabFrame) {
	if !frame.adopted || frame.window == nil {
		return
	}
	sidebar := shownSidebar(frame)
	state := map[string]any{
		"window": frame.window.Name(), "dark": t.look.Dark, "rtl": t.look.RTL, "colors": t.look.Colors, "groupLooks": t.look.Groups,
		"sidebar": sidebar, "lights": frame.lights, "fullscreen": frame.fullscreen,
		"unread": t.unread, "labels": tabWords(), "platform": stripPlatform, "maximized": frameMaximized(frame.window),
		"edge":  stripEdge(frame.window),
		"strip": stripCSSHeight(), "words": t.look.Words, "menuKeys": stripMenuKeys(),
	}
	tabs := make([]stripTab, 0, len(frame.section.tabs))
	for _, tab := range frame.section.tabs {
		shown := stripTab{ID: tab.id, Title: tab.title, Icon: tab.icon, Pinned: tab.pinned, Active: tab == frame.active}
		if tab.group != nil {
			shown.Group = tab.group.id
		}
		tabs = append(tabs, shown)
	}
	state["tabs"] = tabs
	groups := make([]stripGroup, 0, len(frame.groups))
	for _, group := range frame.groups {
		menu := frame.menu != nil && frame.menu.group == group
		groups = append(groups, stripGroup{ID: group.id, Name: group.name, Color: group.color, Icon: group.icon,
			Collapsed: group.collapsed, Menu: menu})
	}
	state["groups"] = groups
	if tab := frame.active; tab != nil && tab.window != nil {
		state["back"], state["forward"] = tabCanGo(tab)
		state["shade"] = tab.shade
		state["history"] = tab.history
	}
	data, err := json.Marshal(state)
	if err != nil {
		return
	}
	frame.window.ExecJS("window.leafenStrip&&leafenStrip.set(" + string(data) + ")")
	typeStrip(frame)
	// The window's own buttons beside the strip take its colors (Windows).
	paintFrameChrome(frame.window)
}

// stripMessage is what the strip says the person did (tab_strip.js).
type stripMessage struct {
	Do    string `json:"do"`
	ID    string `json:"id"`
	From  string `json:"from"`
	Index int    `json:"index"`
	// Group is the group a tab dropped goes into, if one.
	Group string `json:"group"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	// Right is a hovered tab's or a pressed button's right edge; Bottom a
	// pressed button's foot.
	Right  int  `json:"right"`
	Bottom int  `json:"bottom"`
	Meta   bool `json:"meta"`
	// Keys says a menu's line was picked by a key (Enter), not a press.
	Keys bool `json:"keys"`
	// Way is how the keys left the strip for the page: by Tab past its last
	// part (next) or Shift+Tab past its first (previous).
	Way string `json:"way"`
	// Rects are the places a menu the strip draws takes over the window
	// (tab_strip_menu.js), Holes those it leaves to the page's icon picker
	// over a group's menu; a group's menu's first rect is its icon's.
	Rects []stripRect `json:"rects"`
	Holes []stripRect `json:"holes"`
	// Shadows are the menus' boxes as drawn, whose shadow the page draws
	// under them on Windows (window_tabs_strip_shadows_windows.go).
	Shadows []stripBox `json:"shadows"`
	// Name and Color are what a group's menu says of its group as it changes.
	Name  string `json:"name"`
	Color string `json:"color"`
	// Press is a shortcut pressed while the strip held the keys (tab_strip_keys.js).
	Press stripKeyPress `json:"press"`
	// Tip is a button's tip, which the shown page draws under it (tab_strip_tips.js).
	Tip stripTip `json:"tip"`
	// Early says a drag the system dropped nowhere ended as it started, not
	// let go (tab_strip_drag.js, window_tabs_drag_end_windows.go).
	Early bool `json:"early"`
}

// windowMessage takes a frame's strip's messages, in the order the strip
// sent them (window_tabs_strip_order.go); other pages say nothing this way.
func windowMessage(window application.Window, message string, _ *application.OriginInfo) {
	text, ok := strings.CutPrefix(message, "leafen-tabs:")
	if !ok {
		return
	}
	var place struct {
		Page string `json:"page"`
		N    int    `json:"n"`
	}
	_ = json.Unmarshal([]byte(text), &place)
	var said stripMessage
	understood := json.Unmarshal([]byte(text), &said) == nil
	inStripOrder(window.ID(), place.Page, place.N, func() {
		if understood {
			onMain(func() { desktopTabs.stripSaid(window, said) })
		}
	})
}

func (t *windowTabs) stripSaid(window application.Window, said stripMessage) {
	var frame *tabFrame
	for _, each := range t.frames {
		if each.window != nil && each.window.ID() == window.ID() {
			frame = each
		}
	}
	if frame == nil {
		return
	}
	tab := frame.tabByID(said.ID)
	// A tab pressed, by the pointer or the keys, that is shown already does
	// nothing. The strip asks on every press, as the tab it drew last may not
	// be the one shown by then (A, B and A again before B is drawn: the third
	// shows A), and the app, taking its messages in order, says.
	if said.Do == "select" && tab != nil && tab == frame.active {
		return
	}
	// Anything else done on the strip closes its menu, the keys staying, but
	// what a press on its drag places asks for — the window's move, size,
	// zoom or its own menu (Windows) — as Notion's tab's and group's menus
	// stay open over them (its Windows app 2026-12-03).
	switch said.Do {
	case "ready", "drawn", "focus", "hover", "unhover", "tip", "untip", "pointed", "menu", "group-menu", "menu-room", "group-say", "group-icon", "group-show",
		"picker-close", "menu-pick", "menu-closed", "press", "maximize", "resize", "systemmenu", "grip":
	default:
		t.closeStripMenu(frame, keysStay)
	}
	switch said.Do {
	case "ready":
		t.drawStrip(frame)
	case "drawn":
		t.stripDrawn(frame)
	case "press":
		t.stripPressed(frame, said.From)
	case "focus":
		if tab := frame.active; tab != nil {
			focusTabView(frame, tab)
			// The page takes them at its top bar's first control or its
			// sidebar's last (web/src/lib/desktopStripTabIn.ts).
			if said.Way != "" && tab.window != nil {
				tab.window.EmitEvent(stripTabInEvent, map[string]any{"window": tab.window.Name(), "way": said.Way})
			}
		}
	case "select":
		// By Enter or Space on the tab (keys), its tab keeping the keys.
		if tab != nil && said.Keys {
			t.selectTabByKey(frame, tab)
		} else if tab != nil {
			t.selectTab(frame, tab)
		}
	case "key":
		t.stripShortcut(frame, said.Press)
	case "close":
		if tab != nil {
			t.closeTabs(frame, []*appTab{tab})
		}
	case "new":
		t.newTabSearch(frame)
	case "drop":
		if tab != nil {
			t.dropTab(frame, tab, said.Index, frame.groupByID(said.Group))
		}
	case "drop-group":
		if group := frame.groupByID(said.ID); group != nil {
			t.moveGroup(frame, group, said.Index)
		}
	case "fold":
		if group := frame.groupByID(said.ID); group != nil {
			t.foldGroup(frame, group, !group.collapsed)
		}
	case "group-menu":
		if group := frame.groupByID(said.ID); group != nil {
			t.openGroupMenu(frame, group, stripRect{Left: said.X, Right: said.Right, Top: said.Y, Bottom: said.Bottom}, frame.tabByID(said.From))
		}
	case "sidebar":
		if tab := frame.active; tab != nil && (tab.window != nil || tabViewTyped(tab)) {
			forPage(tab, func() {
				if tab.window != nil {
					tab.window.EmitEvent(toggleSidebarEvent, tab.window.Name())
				}
			})
		}
	case "head":
		// The shown page opens its inbox, or its "새로" menu under the
		// strip's button, whose place the page takes as its own, and takes
		// the keys with it: Escape closes what opened, as Notion's app's
		// inbox, rather than going to the strip pressed (2026-11-15, a
		// press the strip's mouseup did not hand back).
		if tab := frame.active; tab != nil && (tab.window != nil || tabViewTyped(tab)) {
			forPage(tab, func() {
				if tab.host != frame || frame.active != tab || tab.window == nil {
					return
				}
				focusTabView(frame, tab)
				tab.window.EmitEvent(sidebarHeadEvent, map[string]any{
					"window": tab.window.Name(), "action": said.ID,
					"x": said.X, "right": said.Right, "y": said.Y, "bottom": said.Bottom,
				})
			})
		}
	case "back", "forward":
		if said.Meta {
			t.openHistoryInNewTab(frame, said.Do == "forward")
		} else if tab := frame.active; tab != nil && tab.window != nil {
			goTab(tab, said.Do == "forward")
		}
	case "history":
		t.showHistoryMenu(frame, said.ID == "forward")
	case "hover":
		t.previewTab(frame, tab, said.X, said.Right)
	case "unhover":
		t.previewTab(frame, nil, 0, 0)
	case "tip":
		tipStrip(frame, &said.Tip, stripRect{Left: said.X, Right: said.Right, Top: said.Y, Bottom: said.Bottom})
	case "untip":
		tipStrip(frame, nil, stripRect{})
	case "pointed":
		pointStrip(frame, said.X, said.Y)
	case "menu":
		if tab != nil {
			t.openTabMenu(frame, tab, said.X, said.Y)
		}
	case "menu-room":
		if frame.menu != nil {
			frame.menu.room = stripRoom{rects: said.Rects, holes: said.Holes, shadows: said.Shadows, through: frame.menu.kind == "tab"}
			growStrip(frame, true, frame.menu.room)
		}
	case "group-say":
		// A group's menu changed its name or color as it goes, still open.
		if frame.menu != nil && frame.menu.kind == "group" {
			t.stripMenuSaid(frame, stripMenuMessage{Do: said.ID, Group: said.Group, Name: said.Name, Color: said.Color})
		}
	case "group-show":
		// A tab its group's menu lists, pressed there.
		t.showFromGroupMenu(frame, tab)
	case "group-icon":
		if len(said.Rects) > 0 {
			t.openGroupPicker(frame, said.Rects[0])
		}
	case "picker-close":
		t.closeGroupPicker(frame)
	case "menu-pick":
		// The tab's menu chose (its "id" what, "from" the tab; keys, by Enter), and closed.
		t.stripMenuSaid(frame, stripMenuMessage{Do: said.ID, Tab: said.From, Group: said.Group, Keys: said.Keys})
	case "menu-closed":
		// Escape, Enter in a group's name, a press outside it or its window
		// going behind (closedKeys).
		t.closeStripMenu(frame, closedKeys(said.ID))
	case "insert":
		t.insertFrom(frame, said)
	case "insert-group":
		t.insertGroupFrom(frame, said)
	case "out":
		if tab != nil {
			t.whenLetGo(frame, said.X, said.Y, said.Early, func(x, y int) {
				if tab := frame.tabByID(said.ID); tab != nil {
					t.dropOutside(frame, tab, x, y)
				}
			})
		}
	case "group-out":
		if group := frame.groupByID(said.ID); group != nil {
			t.whenLetGo(frame, said.X, said.Y, said.Early, func(x, y int) {
				if group := frame.groupByID(said.ID); group != nil {
					t.dropGroupOutside(frame, group, x, y)
				}
			})
		}
	default:
		t.stripSaidHere(frame, said)
	}
}

// insertFrom takes a tab dragged from another window's strip into this
// one, at the place it was dropped, into the group there if one.
func (t *windowTabs) insertFrom(to *tabFrame, said stripMessage) {
	for _, from := range t.frames {
		if from.window != nil && from.window.Name() == said.From {
			if tab := from.tabByID(said.ID); tab != nil {
				t.moveTab(from, tab, to, said.Index, nil)
				if group := to.groupByID(said.Group); group != nil && to.index(tab) >= 0 {
					t.setTabsGroup(to, []*appTab{tab}, group)
					t.changed(to)
				}
			}
			return
		}
	}
}

// insertGroupFrom takes a group dragged from another window's strip into
// this one, at the place it was dropped.
func (t *windowTabs) insertGroupFrom(to *tabFrame, said stripMessage) {
	for _, from := range t.frames {
		if from.window != nil && from.window.Name() == said.From {
			if group := from.groupByID(said.ID); group != nil {
				t.moveGroupTo(from, group, to, said.Index, nil)
			}
			return
		}
	}
}

// newTabSearch opens search for a new tab in the shown page, as Notion's app
// does for ⌘T and "+": the page found opens in a new tab at the end. A page
// without search (signing in, the first run) gets a new tab on the start
// page. The page takes the keys with its search, as with the strip's head's
// buttons: given ⌘T while a tab of the strip held them, its search showed a
// caret and the letters typed went to the tab (the Windows VM 2026-11-24).
// A chosen tab's page still starting or yet to be made — the page a search
// just opened, not yet drawn — can't say yet whether it searches: its
// search opens as soon as it can (Report), as Notion's ⌘T always opens its
// search. Taken for a page without search, ⌘T pressed a moment after
// picking a page opened that page again in another tab (seen 2026-12-06 on
// a Mac, within 1–3 s).
func (t *windowTabs) newTabSearch(frame *tabFrame) {
	frame.searchAsked = nil
	tab := frame.active
	if tab != nil && tab.window != nil && tab.searchReady {
		focusTabView(frame, tab)
		tab.window.EmitEvent(newTabSearchEvent, tab.window.Name())
		return
	}
	if tab != nil && (tab.window != nil && tab.starting == tab.window && !tab.startDrawn || tabViewTyped(tab)) {
		frame.searchAsked = tab
		return
	}
	t.openTab(frame, "/", frame.active, true, true)
}

// searchAskedOf asks a tab's page again for the search for a new tab asked
// while it started, once it says it searches or has drawn without (Report);
// another tab chosen meanwhile drops it.
func (t *windowTabs) searchAskedOf(frame *tabFrame, tab *appTab) {
	if frame.searchAsked != tab || !(tab.searchReady || tab.startDrawn) {
		return
	}
	if frame.active != tab {
		frame.searchAsked = nil
		return
	}
	t.newTabSearch(frame)
}

// newTabSearchEvent asks a page to open search for a new tab.
const newTabSearchEvent = "leafen:new-tab-search"

// sidebarHeadEvent asks a page for what its sidebar head's button on the
// strip opens (SidebarTopActions.tsx).
const sidebarHeadEvent = "leafen:sidebar-head"

// copyTabLinkEvent asks the shown page to copy the link of another tab's
// page, one not opened yet since the app started.
const copyTabLinkEvent = "leafen:copy-tab-link"
