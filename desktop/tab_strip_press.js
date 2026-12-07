// What a press on the strip does beside its own work (tab_strip.js), to the
// strip's menu and the shown page's menus, as Notion 7.44.1's tab bar (its
// Windows app, seen 2026-12-03).
//
// The strip's drag places — its empty places and a tab's top, which move
// the window, press once, twice or by its right button — leave a menu of
// the strip or of the page open, and its keys with it (Notion's tab's and
// group's menus stayed, a letter going on into a group's name, twice each).
// A press elsewhere on the strip's bar closes the strip's menu: a tab's to
// let the press do what it does there (another tab pressed is shown, back
// goes back), a group's taking it whole, what it opened from keeping the
// keys unringed (back, a tab or the sidebar button pressed did nothing
// more).
//
// It closes the page's menus as a press outside them, as Notion's page
// menus close at a press on its tab bar's buttons and tabs (seen twice: the
// history menu, "신규" and "⋯"). A button whose own work opens one of the
// page's menus says nothing — "신규", the inbox, back's or forward's right or
// middle press: the page closes the others as it opens that
// (web/src/lib/desktopTabPage.ts, SidebarTopActions.tsx), and two messages
// could reach it the other way round, as the app takes each on its own. The
// back or forward button whose history menu is open only closes it, as a
// press on any button a menu is open from: it neither goes back nor opens
// the menu again.
//
// Where no menu of the strip is open, a press on back or forward (off or
// not, ⌃ or ⌘ held or not), a group's head or its end takes the keys there,
// unringed, a key but a shortcut ringing it (Notion's: the pressed button
// took them with no ring, a letter rang it and went nowhere, 2026-12-03 in
// its Windows app, twice); a drag place leaves them where they are (Notion's
// button kept them; a caret in the page kept them, the letter going on
// there); any other press gives the shown page the keys back as it is let
// go — a tab shown, the sidebar's button, a tab's "×" (the page's body took
// them in Notion's).
(function () {
  "use strict";
  // strip: its state, its menu, its tabs' row and how it tells the app (tab_strip.js).
  window.leafenStripPress = function (strip) {
    // Whether the press on its way leaves the keys where they are at its release.
    let stays = false;

    // Tells the page of a press on a button or a tab; true when the press
    // is taken whole, its click and menu going nowhere.
    function tell(event, target) {
      const state = strip.state();
      if (!state || target.closest(".smenu")) return false;
      const button = target.closest(".button");
      const way = button ? button.dataset.nav : "";
      const off = Boolean(button && button.classList.contains("off"));
      const opens = button && !off && (button.dataset.press || (way && event.button !== 0));
      if (opens && !(way && way === state.history)) return false;
      const shown = (state.tabs || []).find((tab) => tab.active);
      const took = Boolean(way && way === state.history);
      state.history = "";
      strip.send({ do: "press", from: shown ? shown.id : "" });
      return took;
    }

    // A press: on a drag place of the strip's bar (place), on that bar
    // (inBar) or under it, where the strip is grown over the page for its
    // menu. True when it is taken whole: its click and menu go nowhere, nor
    // does the window move.
    function down(event, place, inBar) {
      const target = event.target instanceof Element ? event.target : null;
      stays = true;
      if (place) {
        // A menu of the strip keeps the keys, its name its caret; else they
        // stay on the strip's part that had them, or go to the page, as the
        // window's move may take the press's release.
        event.preventDefault();
        const held = strip.ring.heldAtPress();
        if (strip.menu.isOpen()) return false;
        if (held) strip.ring.set(held);
        else strip.send({ do: "focus" });
        return false;
      }
      if (strip.menu.pressedOutside(target) && strip.menu.pressOutside(inBar)) return true;
      stays = false;
      if (!target) return false;
      const took = tell(event, target);
      const keeps = !took && event.button === 0 ? keeper(target) : null;
      if (keeps) {
        stays = true;
        strip.ring.set({ ...keeps, quiet: true });
      }
      return took;
    }

    // What a press there gives the keys to, unringed: back or forward, a group's head or its end.
    function keeper(target) {
      const nav = target.closest("[data-nav]");
      if (nav) return { button: nav.dataset.nav };
      const head = target.closest(".gtitle");
      if (head) return { group: head.closest(".ghead").dataset.group };
      const end = target.closest(".chevron");
      return end ? { end: end.closest(".gend").dataset.group } : null;
    }

    // The release gives the shown page the keys back, but to a menu of the
    // strip open, or for a right press, which may ask for one (tab_strip.js).
    function up(event) {
      const left = stays;
      stays = false;
      if (event.button !== 2 && !left && !strip.menu.isOpen()) strip.send({ do: "focus" });
    }

    // A tab pressed keeps the strip as it stands till the press ends — let
    // go, or its drag over (tab_strip_drag.js) — what the app tells
    // meanwhile waiting but for the mark of the tab shown. Drawn anew at the
    // press, the strip moved its tabs aside when the tab chosen has its
    // page's sidebar another way (folded below 1024 wide), and the tab went
    // from under the pointer: its drag never started (seen 2026-12-06 on a
    // Mac). Notion's tab bar keeps the pressed tab as it draws the choice,
    // and the drag starts on it.
    let tabHeld = false;
    function tabDown() { tabHeld = true; }
    // The press ended: whether the strip held what the app told.
    function tabUp() {
      const was = tabHeld;
      tabHeld = false;
      return was;
    }
    // The tab the app says is shown, marked so on the strip as it stands.
    function markShown(next) {
      const shown = (next.tabs || []).find((tab) => tab.active);
      for (const slot of strip.tabs.querySelectorAll(".slot")) {
        const on = Boolean(shown) && slot.dataset.id === String(shown.id);
        slot.classList.toggle("active", on);
        const face = slot.querySelector(".tab");
        if (face) face.setAttribute("aria-selected", on ? "true" : "false");
      }
    }

    return { down, up, stays: () => stays, tabDown, tabUp, tabHeld: () => tabHeld, markShown };
  };
})();
