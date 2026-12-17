package appframe

// EscapeOut is Leafen's own script that runs first in an app's page, after
// the others: the page around a frame hears none of the keys pressed in it,
// so an Escape the app's page leaves unused — no handler of the app's took
// it by preventDefault — is told to the frame's parent as { leafen: "escape" }.
// A box Leafen draws an app in, such as a property's editor, closes by it as
// it does with the focus outside the frame; anything else drawn there pays
// it no mind.
var EscapeOut = []byte(`// Leafen: an Escape this app's page leaves unused is told to the page around it.
(() => {
  addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || !event.isTrusted || event.defaultPrevented || event.isComposing || window.parent === window) return;
    try { window.parent.postMessage({ leafen: "escape" }, "*"); } catch {}
  });
})();
`)
