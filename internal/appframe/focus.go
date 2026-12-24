package appframe

// FocusBeside is Leafen's own script that runs first in an app's page, after
// the others: beside what the person writes — an app's block in a page, the
// panel beside one, a cell that shows a value — the app's own code moves the
// focus only once the person is in the app's page, or just pressed in it, as
// Chrome has it for every sealed frame. Another browser lets a frame's code
// take the focus whenever it asks: what the person typed next went to the
// app, and a letter still being composed was cut short, which the page
// around can't put together again. So each way a page's code moves the focus
// does the rest of what it does there, without the focus: focus() itself,
// select(), a window or a popover opened or closed, a form told to check its
// fields, and a click the code made on a label or a button. Which place the
// page is in, its frame's name says as it opens, and then Leafen's context
// (place); one with a place of its own — the app's page, a cell's editor, a
// file's window — moves the focus as it likes.
//
// What takes the focus some other way is given back by the page around the
// frame (shared-web/src/typingKept.ts), which counts on nothing here.
var FocusBeside = []byte(`// Leafen: beside what the person writes, this app's page takes the focus only once they are in it.
(() => {
  if (window.parent === window) return;
  const places = ["block", "sidePanel", "panel", "propertyCell"], pressMs = 5000;
  const { apply } = Reflect, focused = document.hasFocus.bind(document), now = performance.now.bind(performance);
  let beside = window.name.split(" ").includes("leafen-beside"), pressedAt = -Infinity;
  const theirs = () => !beside || focused() || now() - pressedAt < pressMs;
  for (const kind of ["pointerdown", "click"]) addEventListener(kind, (event) => { if (event.isTrusted) pressedAt = now(); }, true);
  // Gone back to the page around, they are in this one no more.
  addEventListener("blur", (event) => { if (event.isTrusted && event.target === window) pressedAt = -Infinity; }, true);
  // Nothing in an inert part takes the focus; a window over the page is no part of what is around it.
  const inert = (parts) => {
    const still = parts.filter((part) => part && !part.inert);
    for (const part of still) part.inert = true;
    return () => { for (const part of still) part.inert = false; };
  };
  // Has a method of these move no focus where it isn't the person's to move: it does instead what is given, or the same with all of the page still.
  const keep = (names, kinds, instead) => {
    for (const kind of kinds) for (const name of names) {
      const own = window[kind]?.prototype, does = own && Object.hasOwn(own, name) ? own[name] : undefined;
      if (typeof does !== "function") continue;
      Object.defineProperty(own, name, { configurable: true, enumerable: true, writable: true, value: { [name](...given) {
        if (theirs()) return apply(does, this, given);
        if (instead) return instead(this);
        const end = inert([document.documentElement, this instanceof Element ? this : null]);
        try { return apply(does, this, given); } finally { end(); }
      } }[name] });
    }
  };
  keep(["focus"], ["HTMLElement", "SVGElement", "MathMLElement"], () => undefined);
  keep(["select"], ["HTMLInputElement", "HTMLTextAreaElement"], (field) => { try { field.setSelectionRange(0, field.value.length); } catch { /* a field that holds no selection */ } });
  keep(["show", "showModal", "close", "requestClose"], ["HTMLDialogElement"]);
  keep(["showPopover", "hidePopover", "togglePopover"], ["HTMLElement"]);
  keep(["reportValidity", "requestSubmit"], ["HTMLFormElement", "HTMLInputElement", "HTMLTextAreaElement", "HTMLSelectElement", "ElementInternals"]);
  const toWindow = window.focus.bind(window);
  window.focus = () => { if (theirs()) toWindow(); };
  // What a click the code made does comes right after it is heard, before anything that waits its turn.
  addEventListener("click", (event) => {
    if (event.isTrusted || theirs()) return;
    const button = event.target instanceof Element ? event.target.closest("button, input") : null;
    if (button || event.target instanceof Element && event.target.closest("label")) queueMicrotask(inert([document.documentElement, button?.commandForElement]));
  }, true);
  addEventListener("message", ({ isTrusted, source, data }) => {
    if (!isTrusted || source !== window.parent) return;
    const place = data?.leafen === "context" ? data.place : data?.type === "leafen:ready" ? data.context?.place : undefined;
    if (typeof place === "string") beside = places.includes(place);
  });
})();
`)
