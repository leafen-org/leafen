package appframe

// FocusOpened is Leafen's own script that runs first in an app's page, after
// the others: an app its person just opened by a press opens with the caret
// where the app has it, as a page by itself does. No browser has autofocus take
// the focus in a frame of another origin, as each app's is, and Chrome does
// nothing of a focus() there before the frame has the focus. So the page around
// hears that this one is there ({ leafen: "opens" }), gives its frame the focus
// where the person is at it (platform-web/src/openedFocus.ts), and says so
// ({ leafen: "focus" }), which the app's code never hears. Then the field the
// app's code asked the focus for last has it, or else the first with autofocus
// that can: one drawn a while later too, as a page's own would, till something
// has the focus or the person pressed.
//
// The page around says by the frame's name that it may give it. A page the app
// goes on to by itself says that it is there as the first did, and has it as
// the page around gives it: only till the person used the app.
var FocusOpened = []byte(`// Leafen: its person just opened this app, which opens with the caret where the app has it.
(() => {
  if (window.parent === window || !window.name.split(" ").includes("leafen-opened")) return;
  const { apply } = Reflect, own = HTMLElement.prototype, focus = own.focus, focused = document.hasFocus.bind(document), waitMs = 10000;
  let asked = null, given = false, over = false;
  // What asks for it before the frame has it: the browser may do nothing of that.
  const noted = { focus(...with_) {
    if (!over && !focused()) asked = this;
    return apply(focus, this, with_);
  } }.focus;
  Object.defineProperty(own, "focus", { configurable: true, enumerable: true, writable: true, value: noted });
  const free = () => { const on = document.activeElement; return !on || on === document.body || on === document.documentElement; };
  const end = () => {
    if (over) return;
    over = true;
    drawn.disconnect();
    if (own.focus === noted) own.focus = focus;
    for (const [kind, heard] of hears) removeEventListener(kind, heard, true);
  };
  const place = () => {
    if (over || !given || !focused()) return;
    for (const field of free() ? [asked, ...document.querySelectorAll("[autofocus]")] : []) {
      if (field?.isConnected) apply(focus, field, []);
      if (!free()) break;
    }
    if (!free()) end();
  };
  const drawn = new MutationObserver(place);
  const hears = [
    ["message", (event) => {
      if (!event.isTrusted || event.source !== window.parent || event.data?.leafen !== "focus") return;
      event.stopImmediatePropagation();
      if (given) return;
      given = true;
      drawn.observe(document, { subtree: true, childList: true });
      setTimeout(end, waitMs);
      place();
    }],
    // The word that it has the focus may come before the focus does.
    ["focus", (event) => { if (event.target === window) place(); }],
    ["pointerdown", (event) => { if (event.isTrusted) end(); }],
  ];
  for (const [kind, heard] of hears) addEventListener(kind, heard, true);
  window.parent.postMessage({ leafen: "opens" }, "*");
})();
`)
