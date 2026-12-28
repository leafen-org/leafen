// A page of Leafen's opened in a frame out of sight, beside the one the person
// is on, for what only its own screens do: a file's small picture drawn or its
// pages made (drive-web officeOutOfSight.ts), a print of it, what waited here
// written in it (office-web printer.ts, leftOpened.ts), what this browser
// keeps sent (sendsFirst.ts). Such a frame is `inert`: nobody is ever in it.
// A browser has the code in it take the focus all the same — an editor's
// engine does as it starts —, and what the person typed went there, seen by no
// one, or into the file it had open. The engine takes what is written in the
// file only with the focus, though. So a page out of sight has one of its own:
// what asks for it there is told it has it, and the browser's stays with the
// person. What such a page gets hold of even so, a window it opens say, the
// page they are on takes back (typingKept.ts).

/**
 * A frame for such a page, for its opener to put in the document and take away. It is in the window, over a corner of it,
 * and only never seen: a frame beside the window is drawn once in ten seconds by Safari, and an engine answers as it draws.
 * Nothing under it is kept from a press, and as it is fixed there, the window scrolls no further for it.
 */
export function frameOutOfSight(address: string): HTMLIFrameElement {
  const frame = document.createElement("iframe");
  frame.src = address;
  frame.title = "";
  frame.tabIndex = -1;
  frame.inert = true;
  frame.setAttribute("aria-hidden", "true");
  // Unseen, not undisplayed: what isn't displayed isn't drawn, and an editor that isn't doesn't open.
  frame.style.cssText = "position:fixed;left:0;top:0;width:1000px;height:700px;border:0;visibility:hidden";
  return frame;
}

/** Whether what has the focus is a frame out of sight. */
export const outOfSight = (frame: Element | null): frame is HTMLIFrameElement => frame?.tagName === "IFRAME" && (frame as HTMLIFrameElement).inert;

/** Whether an element takes the focus at all. */
const takesFocus = (element: HTMLElement | SVGElement): boolean =>
  element.isConnected && (element.tabIndex >= 0 || element.hasAttribute("tabindex") || (element as HTMLElement).isContentEditable) && !element.matches(":disabled");

/** Has this page keep the focus it gives to itself, where it is out of sight. */
export function keepsOwnFocusOutOfSight(): void {
  if (!outOfSight(window.frameElement)) return;
  let has: HTMLElement | SVGElement | null = null;
  const goesTo = (to: HTMLElement | SVGElement | null) => {
    const from = has;
    if (from === to) return;
    has = to;
    const tell = (whom: Element | null, kind: string, other: Element | null, bubbles = false) => whom?.dispatchEvent(new FocusEvent(kind, { relatedTarget: other, bubbles, composed: true }));
    tell(from, "blur", to);
    tell(from, "focusout", to, true);
    // Told of its going, the one before may have given it to another.
    if (has !== to) return;
    tell(to, "focus", from);
    tell(to, "focusin", from, true);
  };
  for (const kind of [HTMLElement, SVGElement]) {
    kind.prototype.focus = function focus(this: HTMLElement | SVGElement) {
      if (takesFocus(this)) goesTo(this);
    };
    kind.prototype.blur = function blur(this: HTMLElement | SVGElement) {
      if (has === this) goesTo(null);
    };
  }
  Object.defineProperty(document, "activeElement", { configurable: true, get: () => (has?.isConnected ? has : document.body) });
  window.focus = () => undefined;
}
