import { forgetAct } from "./actedSince";

/**
 * Drops a press on a page still opening that nothing took
 * (takePageFramePress, pageTitleFocus.ts) when it is a finger's or a pen's
 * tap: it puts no caret down and raises no soft keyboard, and the opening goes
 * on as if it had not come — a titled page's head scrolled away on a phone, an
 * untitled one's title taking the caret (emptyPageTitleCaret.ts, which leaves
 * an opening alone once the person acted) — so a tap on a page still
 * drawing its skeleton raises no keyboard. Held for the body,
 * the tap gave the field holding what is typed the focus at once, raising the
 * keyboard before the page showed, and where the body then put no caret it
 * dropped up to five seconds on. A mouse's press still waits for the body,
 * its caret going where it was pressed. Says whether it dropped it.
 */
export function dropTapWhileOpening(press: PointerEvent) {
  if (press.pointerType === "mouse") return false;
  forgetAct(press);
  return true;
}

// The page bodies still being read, as their editors say (EditorSurface).
const bodiesReading = new Set<Element>();

/** A page body being read from now until the call it gives back (EditorSurface, while it shows its lines' skeleton). */
export function noteBodyReading(body: Element): () => void {
  bodiesReading.add(body);
  return () => { bodiesReading.delete(body); };
}

/**
 * Whether a page body under `root` is still being read, so a press there
 * comes before the page can take it (pageTitleFocus.ts): asked of the bodies
 * that said so, not looked for through the page, which went through every
 * element of a page of 30,000 lines at each press on it — some 50 ms at CPU ×2.
 */
export function bodyBeingReadIn(root: Node): boolean {
  for (const body of bodiesReading) if (body.isConnected && root.contains(body)) return true;
  return false;
}
