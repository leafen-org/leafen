package appframe

// Typed is Leafen's own script that runs first in a page plugin's page, after
// the others: the page around a frame hears nothing of what is typed in it, so
// it is told while a field there holds what the person typed and the app's
// code hasn't taken since — as { leafen: "typed", holds: true }, and with
// holds false once none does. A plugin that never says it has something
// unsaved (the SDK's setUnsaved) still has the person warned by it, on the
// line that opens a new version over the frame (AppNewerLine): what stands in
// the field goes with the frame. It asks nothing of the person itself.
//
// A field counts from what the browser says the person typed (isTrusted) for
// as long as it is there with those very words: one the app emptied as it
// sent them, wrote anew or took away holds nothing of theirs. The app's code
// tells of none of that, so the fields are looked at again a moment after each
// press and key, and once more later, as what is sent is answered.
var Typed = []byte(`// Leafen: the page around this app's is told whether a field in it holds what the person typed.
(() => {
  if (window.parent === window) return;
  const fields = new Map(), apart = new Set(["button", "checkbox", "color", "file", "hidden", "image", "radio", "range", "reset", "submit"]);
  const wordsOf = (field) => field.isContentEditable ? field.textContent : field.value;
  const writes = (field) => field instanceof Element && (field.isContentEditable || field.localName === "textarea" || field.localName === "input" && !apart.has(field.type));
  let told = false, soon = 0, late = 0;
  const look = () => {
    for (const [field, words] of fields) if (!field.isConnected || wordsOf(field) !== words) fields.delete(field);
    const holds = fields.size > 0;
    if (holds === told) return;
    told = holds;
    try { window.parent.postMessage({ leafen: "typed", holds }, "*"); } catch {}
  };
  addEventListener("input", (event) => {
    const field = event.composedPath()[0];
    if (!event.isTrusted || !writes(field)) return;
    const words = wordsOf(field);
    if (words.trim() === "") fields.delete(field);
    else fields.set(field, words);
    look();
  }, true);
  for (const kind of ["click", "keyup", "focusout"]) {
    addEventListener(kind, () => {
      if (!fields.size) return;
      clearTimeout(soon);
      clearTimeout(late);
      soon = setTimeout(look, 300);
      late = setTimeout(look, 2500);
    }, true);
  }
})();
`)
