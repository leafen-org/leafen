import { actedLastIn, shortcutLastIn } from "./lastPress";
import type { OverlayKind } from "./overlayKinds";

// A question is answered before anything else: a page's window that opens by itself after it — the page a button's
// step opened a moment before its next step asks, still being read as the question came up — goes under it. On top as
// what opened last, it had the question's presses and keys: "계속" pressed the table behind it and Enter began a
// row's name. One the person opens from the question itself is theirs: the search (⌘K) and the share window (⌘⇧O) come
// over it with the focus, and Escape closes them first, the question's button having it back.

type Asked = { kind(): OverlayKind | undefined; ref: { readonly current: HTMLElement | null }; above: boolean; zIndex: number; place(zIndex: number): void; over: boolean };

// The windows an address opens; a menu, a list or a card comes only from the person's own hand.
const OPENED_BY_ADDRESS: ReadonlySet<OverlayKind | undefined> = new Set(["dialog", "side-peek", "panel"]);

/** Whether a question open now stays over a window of this kind opening: any but one a press or a shortcut opened from it. */
export function asksOver(asked: Asked, opening: OverlayKind | undefined) {
  const root = asked.kind() === "alertdialog" && OPENED_BY_ADDRESS.has(opening) ? asked.ref.current : null;
  return Boolean(root?.isConnected) && !actedLastIn(root!) && !shortcutLastIn(root!);
}

/** Lifts what stays over a layer put in at `index` clear of it, each a step over the one under it. */
export function liftOver(layers: readonly Asked[], index: number, step: number) {
  for (let at = index + 1; at < layers.length; at += 1) {
    const layer = layers[at], under = layers[at - 1];
    layer.over = true;
    if (!layer.above && layer.zIndex <= under.zIndex) layer.place(under.zIndex + step);
  }
}
