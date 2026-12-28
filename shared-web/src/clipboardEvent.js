// A copy, a cut or a paste the page makes itself: one handed on to where it belongs, or made of what a menu read, for
// whatever hears the browser's own to do as it does with those. One place makes them all, as Firefox makes one without
// the data it is given: what heard it found nothing in it, and nothing was pasted.
//
// Plain JavaScript, as the office's packages take it as it is (their shared-ui.json).

/** A clipboard event of this kind ("copy", "cut" or "paste") with this data, as the browser's own; `more` is what else it is made with. */
export function clipboardEvent(kind, data, more = {}) {
  const event = new ClipboardEvent(kind, { bubbles: true, cancelable: true, ...more, clipboardData: data });
  if (event.clipboardData !== data) Object.defineProperty(event, "clipboardData", { value: data });
  return event;
}
