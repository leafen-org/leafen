/**
 * A tab or a tab group dragged out of the desktop app's tab strip carries its
 * own kinds (desktop/tab_strip_drag.js), and the page under the strip takes
 * none of them: let go over the page, nothing in it took the drag, and the
 * strip lets the tab leave its window for a new one there, as Notion's tab
 * dropped outside its tab bar does. Without this the editor, which takes
 * every drag over its lines, and the page's other drop places took the tab
 * and did nothing with it (seen 2026-12-06 in the Mac and Windows apps: no
 * new window).
 *
 * Seen first, at the window, before anything in the page: the drag goes no
 * further, and nothing cancels its moves, so the web view drops nothing
 * here.
 */
const STRIP_KINDS = ["application/x-leafen-tab", "application/x-leafen-pinned-tab", "application/x-leafen-tab-group"];

export function keepStripTabDragsOffPage() {
  if (typeof window === "undefined") return;
  const fromStrip = (event: DragEvent) => Array.from(event.dataTransfer?.types ?? []).some((type) => STRIP_KINDS.includes(type));
  for (const type of ["dragenter", "dragover", "drop"] as const) {
    window.addEventListener(type, (event) => {
      if (fromStrip(event)) event.stopImmediatePropagation();
    }, { capture: true });
  }
}
