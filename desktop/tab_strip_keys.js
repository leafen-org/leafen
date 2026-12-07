// The strip's keys while it holds them and no menu of it is open
// (tab_strip.js), as Notion 7.44.1's tab bar takes them (its Windows app,
// measured 2026-12-03 by where UI Automation put the focus after each key,
// nothing run in the page beforehand):
// - A shortcut (a key with ⌘, Ctrl or Alt) is the shown page's, as if the
//   page held the keys: Ctrl+\ folded the page's sidebar with the strip's
//   button keeping the keys (twice), Ctrl+A chose the caret's line and the
//   page took them. The app does it as its menu would (window_tabs_strip
//   _shortcuts*.go), but a key of the Mac's menu bar, which reaches the menu
//   bar itself as the strip leaves it (state.menuKeys).
// - Tab and Shift+Tab go over the strip's buttons in order: the sidebar's,
//   the inbox and "신규"; back and forward where they can go; along the tabs
//   each group's head, one tab — the one with the keys, else the shown one —
//   with its "×", and each group's end; then "+". From a button that went
//   off holding the keys (forward pressed to the end) they go on from its
//   place, not back to the first. Past either end the keys
//   go to the page, on into its top bar's first control or back into its
//   sidebar's last, as Notion's. The app menu's mark takes none (Notion's
//   "메뉴").
// - ← and → go round the tabs alone, showing none.
// - Enter or Space presses what has the keys: a tab is shown and keeps them,
//   back and forward go and keep them (Space went back, Enter forward, each
//   button keeping the keys as it went off), the sidebar's button and a
//   group's head or end fold and keep them; the others do what a press does
//   and give the keys where it gives them.
(function () {
  "use strict";
  const ALONE = ["Shift", "Control", "Alt", "Meta", "CapsLock", "Fn", "AltGraph", "OS"];
  // A key's name as Wails names a menu item's (its accelerator's String on
  // the Mac: the modifiers in their order, then the key in capitals).
  const NAMED = { Backslash: "\\", BracketLeft: "[", BracketRight: "]", Minus: "-", Equal: "=", Comma: ",", Period: ".",
    Slash: "/", Semicolon: ";", Quote: "'", Backquote: "`", Space: "SPACE", Tab: "TAB", Enter: "RETURN", Escape: "ESCAPE",
    Backspace: "BACKSPACE", Delete: "DELETE", Home: "HOME", End: "END", PageUp: "PAGE UP", PageDown: "PAGE DOWN" };

  function keyName(code) {
    if (/^Key[A-Z]$/.test(code)) return code.slice(3);
    if (/^Digit[0-9]$/.test(code)) return code.slice(5);
    if (/^F[0-9]{1,2}$/.test(code)) return code;
    if (code.startsWith("Arrow")) return code.slice(5).toUpperCase();
    return NAMED[code] || "";
  }

  // The names the Mac's menu bar would give the key: ⌘= also as ⌘+, which
  // the menu's zoom names.
  function menuNames(event) {
    const held = [event.metaKey && "Cmd", event.ctrlKey && "Ctrl", event.altKey && "Option", event.shiftKey && "Shift"]
      .filter(Boolean).sort();
    const key = keyName(event.code);
    if (!key) return [];
    const names = [[...held, key].join("+")];
    if (event.code === "Equal") names.push([...held.filter((each) => each !== "Shift"), "+"].join("+"));
    return names;
  }

  // strip: send, state, ring (tab_strip_ring.js) and its parts (lead, nav, tabs, add).
  window.leafenStripKeys = function (strip) {
    const { lead, nav, tabs, add } = strip.parts;
    const shown = (node) => Boolean(node) && node.getClientRects().length > 0;
    const usable = (node) => shown(node) && !node.classList.contains("off");
    const faceOf = (node) => (node instanceof Element ? node.closest(".tab") : null);

    // The tab Tab stops at: the one with the keys, else the shown one.
    function stopTab() {
      const faces = [...tabs.querySelectorAll(".slot:not(.hidden) > .tab")];
      return faces.find((face) => face === faceOf(document.activeElement))
        || faces.find((face) => face.parentNode.classList.contains("active")) || null;
    }

    // What Tab goes over, in order; with "off", the buttons that are off
    // too, in their places (one may still hold the keys it had as it went off).
    function stops(off) {
      const keep = off ? shown : usable;
      const nodes = [...lead.querySelectorAll("[data-ring]"), ...nav.querySelectorAll("[data-ring]")].filter(keep);
      const tab = stopTab();
      for (const child of tabs.children) {
        if (child.classList.contains("ghead")) nodes.push(child.querySelector(".gtitle"));
        else if (child.classList.contains("gend")) nodes.push(child.querySelector(".chevron"));
        else if (tab && child.contains(tab)) {
          nodes.push(tab);
          const close = child.querySelector(".close");
          if (close) nodes.push(close);
        }
      }
      nodes.push(add.querySelector("[data-ring]"));
      return nodes.filter(keep);
    }

    // Where in the stops Tab (by 1) or Shift+Tab (by -1) goes from what has
    // the keys: the stop after or before it; from a button that went off
    // holding them, the stop after or before its place, as Notion's forward
    // button, pressed till it went off, passed Tab on to the tabs; from
    // anything else, the first or the last.
    function nextStop(nodes, by) {
      const at = nodes.indexOf(document.activeElement);
      if (at >= 0) return at + by;
      const all = stops(true);
      const from = all.indexOf(document.activeElement);
      if (from < 0) return by > 0 ? 0 : nodes.length - 1;
      const beyond = by > 0 ? all.slice(from + 1) : all.slice(0, from).reverse();
      const stop = beyond.find((node) => nodes.includes(node));
      return stop ? nodes.indexOf(stop) : by > 0 ? nodes.length : -1;
    }

    // What the strip's ring keeps on a part as the strip is drawn again (tab_strip_ring.js).
    function target(node) {
      const slot = node.closest(".slot");
      if (node.classList.contains("tab")) return { tab: slot.dataset.id };
      if (node.classList.contains("close")) return { close: slot.dataset.id };
      if (node.classList.contains("gtitle")) return { group: node.closest(".ghead").dataset.group };
      if (node.classList.contains("chevron")) return { end: node.closest(".gend").dataset.group };
      return { button: node.dataset.ring };
    }

    function move(by) {
      const nodes = stops(false);
      const next = nextStop(nodes, by);
      if (next < 0 || next >= nodes.length) {
        // On past the strip's ends, into the page: its top bar or its sidebar's end (web/src/lib/desktopStripTabIn.ts).
        strip.ring.set(null);
        strip.send({ do: "focus", way: by > 0 ? "next" : "previous" });
        return;
      }
      strip.ring.set(target(nodes[next]));
    }

    // ← or →: the tab beside the one with the keys, round the ends, shown or not.
    function along(face, right) {
      const faces = [...tabs.querySelectorAll(".slot:not(.hidden) > .tab")];
      const at = faces.indexOf(face);
      if (at < 0 || !faces.length) return;
      const by = right !== Boolean((strip.state() || {}).rtl) ? 1 : -1;
      strip.ring.set(target(faces[(at + by + faces.length) % faces.length]));
    }

    // Enter or Space on what has the keys.
    function press(node) {
      if (node.classList.contains("tab")) {
        const slot = node.parentNode;
        // Shown already or not, the app says (window_tabs_strip.go): the strip may not have drawn the choice before it yet.
        strip.send({ do: "select", id: slot.dataset.id, keys: true });
        strip.ring.set(target(node));
        return;
      }
      // What stays with the keys keeps them as the strip is drawn again.
      if (node.dataset.keeps === "true" || node.classList.contains("gtitle") || node.classList.contains("chevron")) {
        strip.ring.set(target(node));
      }
      node.click();
    }

    // A shortcut held on the strip goes to the page, but the Mac menu bar's
    // own, which it takes itself as the strip leaves it.
    function shortcut(event) {
      const state = strip.state();
      if (!state || ALONE.includes(event.key)) return false;
      if (state.platform !== "windows") {
        const own = state.menuKeys || [];
        if (menuNames(event).some((name) => own.includes(name))) return false;
      } else if (event.altKey && !event.ctrlKey && (event.key === " " || event.key === "F4")) return false;
      strip.send({ do: "key", press: { key: event.key, code: event.code, keyCode: event.keyCode,
        ctrl: event.ctrlKey, alt: event.altKey, shift: event.shiftKey, meta: event.metaKey } });
      return true;
    }

    // True when the strip took the key.
    function keydown(event) {
      if (event.isComposing || event.keyCode === 229) return false;
      if (event.metaKey || event.ctrlKey || event.altKey) return shortcut(event);
      const at = document.activeElement instanceof Element && document.activeElement.closest("#bar") ? document.activeElement : null;
      if (event.key === "Tab") move(event.shiftKey ? -1 : 1);
      else if ((event.key === "Enter" || event.key === " ") && at && at !== document.body) press(at);
      else if ((event.key === "ArrowLeft" || event.key === "ArrowRight") && faceOf(at)) along(faceOf(at), event.key === "ArrowRight");
      else return false;
      return true;
    }

    return { keydown };
  };
})();
