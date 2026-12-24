// An iPhone and an iPad, whose browser zooms the page in when a field whose
// text is under 16px takes the focus — the chat's box, a search, an app's own
// field — and leaves it zoomed after, the page cut off on the right.

/** Whether the page runs on an iPhone or iPad, in Safari or an app's window. */
export function appleTouchDevice(): boolean {
  if (typeof navigator === "undefined") return false;
  const agent = navigator.userAgent;
  // An iPad's Safari says it is a Mac; its touch tells it apart.
  return /iPhone|iPad|iPod/u.test(agent) || (/Macintosh/u.test(agent) && navigator.maxTouchPoints > 1);
}

/**
 * Holds the page's scale at one there, and there alone: iPhone Safari still
 * lets a person pinch the page larger, and Android keeps its pinch as it was.
 * A frame's fields go by the page around it, so an app's do too.
 */
export function holdAppleScale(): void {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="viewport"]');
  if (meta && appleTouchDevice() && !meta.content.includes("maximum-scale")) meta.content += ", maximum-scale=1";
}
