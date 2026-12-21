//go:build windows

package main

// tabLeavesScript has a page the app closes go without asking the person to
// stay: WebView2 asked over the tab shown next, or with the window gone, of a
// tab closed already, and took the keys. What the page holds it has sent or
// written down by then, for it hears first that the app closes it
// (app_leave.go). Loaded again by the app it stays, and asks as ever.
const tabLeavesScript = `(() => {
  const left = Symbol.for("leafen.page-left");
  window.addEventListener("leafen:app-closes-page", (event) => {
    if (event.detail !== "reload") window[left] = true;
  }, true);
  window.addEventListener("beforeunload", (event) => {
    let goes = window[left];
    try {
      goes ||= window.top[left];
    } catch {
      // Another site's page around it.
    }
    if (goes) event.stopImmediatePropagation();
  }, true);
})()`
