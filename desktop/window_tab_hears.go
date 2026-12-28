//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"net/url"
	"runtime"
	"strings"
	"time"
)

// What a tab's web view tells the app, by the tab's id: each system calls
// these, from any thread, and decides nothing of it itself.

// ownPageRuntime is what Wails puts in its own web view's pages, for one of
// the app's own pages in a tab or the row: post is how the system's script
// hands the app a message. It runs at each document's start, before the
// page's script, in the page's own world.
func ownPageRuntime(post string) string {
	about, err := json.Marshal(map[string]any{"OS": runtime.GOOS, "Arch": runtime.GOARCH, "Debug": false})
	if err != nil {
		about = []byte("{}")
	}
	return `(() => {
  const wails = (window._wails = window._wails || {});
  window.wails = window.wails || {};
  wails.flags = { ...wails.flags, enableFileDrop: false };
  wails.environment = ` + string(about) + `;
  wails.invoke = ` + post + `;
  Promise.resolve().then(() => window.dispatchEvent(new Event("wails:runtime-config-ready")));
})();`
}

// maxTabSaid is the most a page's say may be: what it says of itself and where
// it was read, never its work.
const maxTabSaid = 80 << 10

// tabWatchScript has a page tell the app its title, its icon, and the two
// marks it writes on its root element — its state (shared-web/src/tabState.ts)
// and its answer to whether its tab may rest (tabRest.ts) —, as it comes and
// each time one changes, and that the person pressed in it, or wrote in a field
// of it, not in a frame of it, each at most once a second; the login it has its person go through again
// in the computer's browser (window_tab_logins.go); and its account's language as it read it (window_tabs_language.go); and carry the window's
// marks, by which a service's screens know the window has tabs and takes such
// a login there (shared-web/src/appWindow.ts). `post` is
// how the system's script hands the app a text. It runs at each document's
// start in the tab's top frame alone, in a world of the app's own where the
// system has them, so the page's script can't reach `post`; where it has none
// (Windows), a page could say something else of its own tab, and of no other.
//
// Of a page's icons it tells the one that fits: one drawn at any size, else the
// smallest that fills the place the row gives it (TabStrip.module.css) on this
// screen — on one of twice the pixels at the least, as a resting tab's stays
// when the window goes to another —, else the largest; the first where none
// says its size. It is picked again as the screen's scale changes.
//
// And it tells the ground the page has along its top, which the tab shown goes
// on into it: that of the first thing drawn there with one of its own, else
// the page's, whatever its color, else the canvas it stands on (pageCanvas). A colored one over it — a notice's band
// across the top — is passed over for what it lies on. It is read again now and then while the page is seen, as
// no page says that its colors changed (a theme turned dark, a screen drawn
// late).
//
// A page gone back or on to that the web view kept as it was left has said it
// all before, and the tab another page's since: shown again, it says it anew.
func tabWatchScript(post string) string {
	return `(() => {
  if (window.top !== window) return;
  const post = ` + post + `;
  const said = {};
  const say = (what, value) => {
    if (typeof value !== "string" || said[what] === value) return;
    said[what] = value;
    post(JSON.stringify({ say: what, value }));
  };
  const groundOf = (element) => {
    const m = /(rgba?|color)\((?:srgb )?([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)(?:[, /]+([\d.]+))?/.exec(getComputedStyle(element).backgroundColor);
    if (!m || (m[5] !== undefined && Number(m[5]) < 0.5)) return "";
    const channels = [m[2], m[3], m[4]].map((channel) => Math.min(255, Math.round(Number(channel) * (m[1] === "color" ? 255 : 1))));
    const band = element !== document.body && element !== document.documentElement && Math.max(...channels) - Math.min(...channels) > 48;
    return band ? "" : channels.join(",");
  };
  const ground = () => {
    if (document.visibilityState !== "visible" || !document.body) return;
    let said = "";
    for (let e = document.elementFromPoint(innerWidth / 2, 1); e && !said; e = e.parentElement) said = groundOf(e);
    say("ground", said || groundOf(document.body) || groundOf(document.documentElement) || (` + pageCanvas + `)());
  };
  setInterval(ground, 1000);
  document.addEventListener("visibilitychange", ground);
  window.addEventListener("load", ground);
  const iconOf = () => {
    const links = [...document.querySelectorAll('link[rel~="icon"]')];
    const any = links.find((link) => /svg/i.test(link.type) || /^data:image\/svg|\.svg(?:[?#]|$)/i.test(link.href)) ??
      links.find((link) => link.sizes.contains("any"));
    if (any) return any;
    const wide = (link) => Math.max(0, ...[...link.sizes].map((size) => parseInt(size, 10) || 0));
    const sized = links.filter(wide).sort((a, b) => wide(a) - wide(b)), needs = 16 * Math.max(2, devicePixelRatio);
    return sized.find((link) => wide(link) >= needs) ?? sized.at(-1) ?? links[0];
  };
  // A text, a picture or a PDF opened by its address has no title: it is named by its file, as a browser's tab names it.
  const fileName = () => {
    const last = document.contentType === "text/html" ? "" : location.pathname.split("/").at(-1);
    try { return decodeURIComponent(last); } catch { return last; }
  };
  const look = () => {
    const root = document.documentElement;
    if (!root) return;
    if (root.getAttribute("data-leafen-app-window") !== "tabs") root.setAttribute("data-leafen-app-window", "tabs");
    if (!root.hasAttribute("data-leafen-app-window-logins")) root.setAttribute("data-leafen-app-window-logins", "apps");
    say("state", root.getAttribute("data-leafen-tab") ?? "");
    const rest = root.getAttribute("data-leafen-tab-rest");
    if (rest) say("rest", rest);
    const login = root.getAttribute("data-leafen-tab-login");
    if (login) say("login", login);
    const language = root.getAttribute("data-leafen-account-language");
    if (language) say("language", language);
    say("name", document.title || fileName());
    const icon = iconOf();
    if (icon) say("icon", icon.href);
  };
  window.addEventListener("pageshow", (event) => {
    if (!event.persisted) return;
    for (const what of ["name", "icon", "state", "ground"]) delete said[what];
    look();
    ground();
  });
  const rescaled = () => matchMedia("(resolution: " + devicePixelRatio + "dppx)")
    .addEventListener("change", () => { look(); rescaled(); }, { once: true });
  rescaled();
  let pressed = 0, wrote = 0;
  const writes = (event) => {
    const at = event.composedPath()[0];
    return event.type === "keydown" && (at?.isContentEditable || at?.matches?.("input, textarea"));
  };
  const press = (event) => {
    if (!event.isTrusted) return;
    if (writes(event) && !(performance.now() - wrote < 1000 && wrote)) {
      wrote = performance.now();
      post(JSON.stringify({ say: "writes", value: "" }));
    }
    if (performance.now() - pressed < 1000 && pressed) return;
    pressed = performance.now();
    post(JSON.stringify({ say: "press", value: "" }));
  };
  for (const type of ["pointerdown", "keydown"]) window.addEventListener(type, press, { capture: true, passive: true });
  new MutationObserver(look).observe(document, { childList: true, subtree: false });
  const follow = () => {
    const root = document.documentElement;
    if (!root) return false;
    look();
    new MutationObserver(look).observe(root, { attributes: true, childList: true });
    const head = () => {
      if (!document.head) return false;
      new MutationObserver(look).observe(document.head, { childList: true, subtree: true, characterData: true, attributes: true });
      look();
      return true;
    };
    if (!head()) {
      const waits = new MutationObserver(() => head() && waits.disconnect());
      waits.observe(root, { childList: true });
    }
    return true;
  };
  if (!follow()) {
    const waits = new MutationObserver(() => follow() && waits.disconnect());
    waits.observe(document, { childList: true });
  }
})();`
}

// pageCanvas is a script's function that says, as "r,g,b", the ground a page
// stands on where neither it nor its body paints one, nor a picture: none
// till the page is whole, as its web view has the window's ground under it
// till then (each system's tabs), and the canvas after — white, unless the
// page's colors are dark ones, as a plain file's are in a dark window. It
// reads the canvas as the page's colors have it, as two like frames of an
// animation of the page's ground, gone again before anything is drawn.
const pageCanvas = `() => {
  const root = document.documentElement, body = document.body;
  if (document.readyState !== "complete" || !root) return "";
  if ([root, body].some((part) => part && getComputedStyle(part).backgroundImage !== "none")) return "";
  if (typeof root.animate !== "function") return "255,255,255";
  const canvas = root.animate([{ backgroundColor: "Canvas" }, { backgroundColor: "Canvas" }], { duration: 1000 });
  const m = /(rgba?|color)\((?:srgb )?([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)/.exec(getComputedStyle(root).backgroundColor);
  canvas.cancel();
  return m ? [m[2], m[3], m[4]].map((channel) => Math.min(255, Math.round(Number(channel) * (m[1] === "color" ? 255 : 1)))).join(",") : "255,255,255";
}`

// tabHeard takes a text tabWatchScript handed over from a tab's top frame.
func tabHeard(id, text string) {
	if len(text) > maxTabSaid && (len(text) > maxCarried || !tabs.isUnseen(id)) {
		return
	}
	said := struct{ Say, Value string }{}
	if json.Unmarshal([]byte(text), &said) != nil {
		return
	}
	switch said.Say {
	case "rest":
		tabs.answered(id, said.Value)
		return
	case "press":
		tabs.pressed(id)
		return
	case "writes":
		tabs.wrote(id)
		return
	case "login":
		tabLogins.asked(id, said.Value)
		return
	case "language":
		tabs.spoke(id, said.Value)
		return
	case "name", "icon":
		// A page just begun has no name yet, and one passed through has another's: the tab keeps the one it has.
		if said.Value == "" || tabs.passes(id) {
			return
		}
	}
	if tabs.isUnseen(id) {
		return
	}
	whose := TabSays{}
	if said.Say == "state" {
		whose = tabs.ownPageShows(id, said.Value)
		tabs.unreadSaid(id, said.Value)
	}
	tabs.says(id, func(says *TabSays) {
		switch said.Say {
		case "state":
			says.State = &said.Value
			says.nowOf(whose)
		case "ground":
			says.Ground = &said.Value
		case "name":
			says.Name = &said.Value
		case "icon":
			if icon := tabIcon(said.Value); icon != "" {
				says.Icon = &icon
			}
		}
	})
}

// isUnseen says whether a view is no tab's, but a page never shown (signInsAt).
func (t *windowTabs) isUnseen(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.open[id]
	return tab != nil && tab.unseen
}

// passes says whether a tab's page is one it only passes through.
func (t *windowTabs) passes(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.open[id]
	return tab != nil && tab.through
}

// pressed notes a press in a tab's page (mayOpenLate).
func (t *windowTabs) pressed(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if tab := t.open[id]; tab != nil {
		tab.pressedAt = time.Now()
	}
}

// wrote notes that the person writes in a field of a tab's page (askAboutAgent).
func (t *windowTabs) wrote(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if tab := t.open[id]; tab != nil {
		tab.wroteAt = time.Now()
	}
}

// tabIcon is a page's icon's address where the row may draw it.
func tabIcon(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || len(address) > maxLinkLength {
		return ""
	}
	if parsed.Scheme == "http" || parsed.Scheme == "https" || strings.HasPrefix(address, ownPageOrigin) {
		return address
	}
	return ""
}

// says changes what a tab said and tells the row the change.
func (t *windowTabs) says(id string, change func(*TabSays)) {
	told := TabSays{ID: id}
	change(&told)
	t.mu.Lock()
	tab := t.open[id]
	// A tab on its way out says nothing more, nor does the page that says its server doesn't answer.
	says := tab != nil && tab.leaving == nil && !tab.failed
	if says {
		change(&tab.says)
	}
	t.mu.Unlock()
	if !says {
		return
	}
	tellRow(tabSaysEvent, told)
}

// tabWent hears that a tab's page went to an address: a page gone into, or
// one moved within itself.
func tabWent(id, address string) {
	tabs.mu.Lock()
	tab := tabs.open[id]
	place := ""
	if tab != nil {
		tab.at = address
		tab.arrivesNow()
	}
	if tab != nil && !tab.unseen {
		place = tabPlaceShown(tab, address)
		tab.away = tab.away && !tab.holds(address)
		tab.through = place == ""
	}
	tabs.mu.Unlock()
	if place == "" {
		return
	}
	tabs.says(id, func(says *TabSays) { says.Address = &place })
}

// tabPlaceShown is the place a tab shows at an address of its web view's, on
// its server; "" for one that is no place — a sign-in's page, a blank one —,
// the tab staying at the one before.
func tabPlaceShown(tab *openTab, address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	if tab.place.Own && windowOwnPage(parsed) {
		return tab.origin + strings.TrimPrefix(address, ownPageOrigin)
	}
	if originOf(parsed) != tab.origin || passesThroughTab(parsed.Path) {
		return ""
	}
	return address
}

// tabLoaded hears that a page has loaded whole in a tab.
func tabLoaded(id, address string) {
	tabs.mu.Lock()
	defer tabs.mu.Unlock()
	if tab := tabs.open[id]; tab != nil && tab.loaded != nil && address == "about:blank" {
		close(tab.loaded)
		tab.loaded = nil
	}
}

// tabDied hears that a tab's page's process ended by itself — out of memory,
// a fault: its web view goes, and the tab opens again as it is shown.
// The row's comes up again at once, with the tabs as they are.
func tabDied(id string) {
	window := links.appWindow()
	if id != tabRow || window == nil {
		tabs.lost(id, TabSays{ID: id, Gone: true})
		return
	}
	// What is asked to open meanwhile waits for the row made anew.
	tabs.mu.Lock()
	tabs.started = false
	tabs.mu.Unlock()
	onMain(func() {
		removeTabView(window, tabRow)
		_ = makeTabView(window, tabRowOpening())
	})
}

// tabOnlySaved hears that what a tab was opened for is a file, saved as a
// download: it has no page to show, and closes as a browser's does.
func tabOnlySaved(id string) { tellRow(tabSaysEvent, TabSays{ID: id, Saved: true}) }

// tabFailedPage is the app's own page that says a tab's server doesn't answer
// (web/src/components/windowTabs/FailedTab.tsx).
const tabFailedPage = tabRowPage + "?failed"

// tabFailed hears that a tab's page couldn't be reached — its server doesn't
// answer — and the tab has none to show: a page of the app's own says so in
// its place, and tries again as it is asked (Again).
func tabFailed(id string) {
	tabs.mu.Lock()
	tab := tabs.open[id]
	fails := tab != nil && tab.leaving == nil && !tab.failed && !tab.unseen
	if fails {
		tab.failed = true
	}
	tabs.mu.Unlock()
	window := links.appWindow()
	if !fails || window == nil {
		return
	}
	onMain(func() {
		removeTabView(window, id)
		_ = makeTabView(window, tabOpening{id: id, address: ownPageOrigin + tabFailedPage, own: true})
		if tabs.isShown(id) {
			showTabView(window, id)
		}
	})
}

// Again opens the tab shown once more, whose server didn't answer.
func (*Tabs) Again(ctx context.Context) error {
	window, err := tabsWindow(ctx)
	if err != nil {
		return err
	}
	tabs.mu.Lock()
	tab, turn := tabs.open[tabs.shown], tabs.turns[turnOfShown]
	failed := tab != nil && tab.failed
	var place TabPlace
	if failed {
		place = tab.place
	}
	tabs.mu.Unlock()
	if !failed {
		return nil
	}
	_, err = tabs.showAsked(ctx, window, place, turn)
	return err
}

// lost lets go of a tab's web view that shows nothing more and tells the row
// why.
func (t *windowTabs) lost(id string, why TabSays) {
	t.mu.Lock()
	tab := t.open[id]
	leaving := tab != nil && tab.leaving != nil
	if leaving && tab.loaded != nil {
		close(tab.loaded)
		tab.loaded = nil
	}
	t.mu.Unlock()
	window := links.appWindow()
	if tab == nil || leaving || window == nil {
		return
	}
	t.forget(id)
	onMain(func() { removeTabView(window, id) })
	tellRow(tabSaysEvent, why)
}

// forget lets go of a tab whose web view goes. The tab shown stays the one
// shown: it may be opened anew meanwhile.
func (t *windowTabs) forget(id string) {
	tabLogins.ends(id, "")
	t.mu.Lock()
	delete(t.open, id)
	delete(t.turns, turnOfPlace+id)
	t.mu.Unlock()
}

// tabKeyPressed hears a key of the tabs' (window_tab_keys.go), what it does.
func tabKeyPressed(does string) { tellRow(tabKeyEvent, does) }
