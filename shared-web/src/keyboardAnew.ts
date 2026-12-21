// The on-screen keyboard of an iPhone or an iPad goes on putting a Korean
// syllable together from the one typed last: after 둘, the ㅅ of 셋 first goes
// under it (둜), and as ㅔ comes the two part (둘세). It takes away what stands
// before the caret and writes the two again. A plain field emptied by the page
// it hears of; an editable element whose words the page changed it doesn't:
// the next message then began with the last syllable of the one just sent
// (셋넷 went out as 둘셋넷), and a name or an emoji put in lost its end.
// Moving the caret, waiting, or letting go of the field and taking it back
// tells it nothing. Another field having the caret in between does, the
// keyboard staying where it is as it goes there and back at once.

// An iPad says it is a Mac, but for its touches.
const agent = typeof navigator === "undefined" ? "" : navigator.userAgent;
const APPLE_TOUCH = /iPhone|iPad|iPod/u.test(agent) || (/Macintosh/u.test(agent) && navigator.maxTouchPoints > 1);

// Safari may still say the caret is past the end of an element whose parts were just taken away.
const within = (node: Node, at: number) => Math.min(at, node.nodeType === Node.TEXT_NODE ? (node.textContent ?? "").length : node.childNodes.length);

const TRIP = ["blur", "focusout", "focus", "focusin"] as const;
const unheard = (event: Event) => event.stopImmediatePropagation();

/**
 * Tells the on-screen keyboard that the words before the caret in an editable element are new: the page put them there,
 * or took them away. To be called right after, while the element has the caret; nothing on any other device, and
 * nothing the page hears of. The caret, or what is chosen, stays as it is. It never throws: what calls it has the
 * person's words in its hands.
 */
export function keyboardAnew(field: HTMLElement | null): void {
  if (!APPLE_TOUCH || !field?.isContentEditable || document.activeElement !== field) return;
  const chosen = window.getSelection();
  const [from, at, to, end] = [chosen?.anchorNode, chosen?.anchorOffset ?? 0, chosen?.focusNode, chosen?.focusOffset ?? 0];
  const aside = document.createElement("textarea");
  aside.tabIndex = -1;
  aside.setAttribute("aria-hidden", "true");
  // In sight, where the field is, and of a size the screen isn't drawn closer for.
  const place = field.getBoundingClientRect();
  aside.style.cssText = `position:fixed;top:${Math.max(0, place.top)}px;left:${Math.max(0, place.left)}px;width:1px;height:1px;padding:0;border:0;opacity:0;font-size:16px;pointer-events:none`;
  for (const kind of TRIP) window.addEventListener(kind, unheard, true);
  try {
    document.body.append(aside);
    aside.focus({ preventScroll: true });
    field.focus({ preventScroll: true });
    if (from && to && field.contains(from) && field.contains(to)) chosen?.setBaseAndExtent(from, within(from, at), to, within(to, end));
  } catch {
    // The keyboard goes on from what it has.
  } finally {
    aside.remove();
    for (const kind of TRIP) window.removeEventListener(kind, unheard, true);
  }
}
